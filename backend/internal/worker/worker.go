package worker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"inktype-backend/internal/ai"
	"inktype-backend/internal/config"
	"inktype-backend/internal/ocr"
	"inktype-backend/internal/pdf"
	"inktype-backend/internal/repository"
	"inktype-backend/internal/storage"
)

type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

func asPermanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

func isPermanent(err error) bool {
	var pe *permanentError
	return errors.As(err, &pe)
}

type Worker struct {
	cfg        *config.Config
	db         *pgxpool.Pool
	repo       *repository.Queries
	storage    *storage.Client
	pdfRender  pdf.Renderer
	vision     ai.VisionProvider
	ocr        ocr.OCRProvider
	logger     zerolog.Logger
	cancelFunc context.CancelFunc
	wg         sync.WaitGroup
}

func NewWorker(cfg *config.Config, db *pgxpool.Pool, repo *repository.Queries, storageClient *storage.Client, pdfRender pdf.Renderer, vision ai.VisionProvider, ocrProvider ocr.OCRProvider, logger zerolog.Logger) *Worker {
	return &Worker{
		cfg:       cfg,
		db:        db,
		repo:      repo,
		storage:   storageClient,
		pdfRender: pdfRender,
		vision:    vision,
		ocr:       ocrProvider,
		logger:    logger,
	}
}

func (w *Worker) concurrency() int {
	if w.cfg != nil && w.cfg.Worker.Concurrency > 0 {
		return w.cfg.Worker.Concurrency
	}
	return 5
}

func (w *Worker) pollInterval() time.Duration {
	if w.cfg != nil && w.cfg.Worker.PollIntervalSeconds > 0 {
		return time.Duration(w.cfg.Worker.PollIntervalSeconds) * time.Second
	}
	return 2 * time.Second
}

func (w *Worker) leaseSeconds() int32 {
	if w.cfg != nil && w.cfg.Worker.LeaseSeconds > 0 {
		return int32(w.cfg.Worker.LeaseSeconds)
	}
	return 180
}

func (w *Worker) maxAttempts() int32 {
	if w.cfg != nil && w.cfg.Worker.MaxAttempts > 0 {
		return int32(w.cfg.Worker.MaxAttempts)
	}
	return 3
}

func (w *Worker) maxPages() int {
	if w.cfg != nil && w.cfg.Worker.MaxPages > 0 {
		return w.cfg.Worker.MaxPages
	}
	return 50
}

func (w *Worker) Start(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	w.cancelFunc = cancel

	concurrency := w.concurrency()
	w.logger.Info().
		Int("concurrency", concurrency).
		Int32("lease_seconds", w.leaseSeconds()).
		Int32("max_attempts", w.maxAttempts()).
		Int("max_pages", w.maxPages()).
		Msg("starting worker pool")

	for i := 0; i < concurrency; i++ {
		w.wg.Add(1)
		go w.workerLoop(ctx, i)
	}

	return nil
}

func (w *Worker) Stop() {
	if w.cancelFunc != nil {
		w.logger.Info().Msg("stopping workers...")
		w.cancelFunc()
		w.wg.Wait()
		w.logger.Info().Msg("all workers stopped")
	}
}

func (w *Worker) workerLoop(ctx context.Context, id int) {
	defer w.wg.Done()
	log := w.logger.With().Int("worker_id", id).Logger()
	baseInterval := w.pollInterval()
	maxIdleInterval := baseInterval * 4
	if maxIdleInterval < 8*time.Second {
		maxIdleInterval = 8 * time.Second
	}
	currentInterval := baseInterval

	// Stagger worker polling slightly so workers don't hit the DB in lockstep.
	if id > 0 {
		stagger := time.NewTimer(time.Duration(id) * 300 * time.Millisecond)
		select {
		case <-ctx.Done():
			stagger.Stop()
			return
		case <-stagger.C:
		}
	}

	for {
		if ctx.Err() != nil {
			return
		}

		// Drain jobs immediately while available; adaptively back off when queue is idle.
		didWork := w.processNextJob(ctx, log)
		if didWork {
			currentInterval = baseInterval
			continue
		}

		timer := time.NewTimer(currentInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		if currentInterval < maxIdleInterval {
			currentInterval += baseInterval
			if currentInterval > maxIdleInterval {
				currentInterval = maxIdleInterval
			}
		}
	}
}

func (w *Worker) processNextJob(ctx context.Context, log zerolog.Logger) bool {
	leaseSecs := w.leaseSeconds()
	job, err := w.repo.ClaimJob(ctx, leaseSecs)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || err.Error() == "no rows in result set" {
			return false
		}
		if ctx.Err() == nil {
			log.Error().Err(err).Msg("failed to claim job")
		}
		return false
	}

	jobLog := log.With().
		Str("job_id", job.ID.String()).
		Str("document_id", job.DocumentID.String()).
		Str("type", job.Type).
		Int32("attempt", job.Attempts).
		Logger()

	jobLog.Info().Msg("claimed job")
	start := time.Now()

	// Heartbeat goroutine extends the job lease while work is in progress.
	hbCtx, hbCancel := context.WithCancel(ctx)
	go w.runLeaseHeartbeat(hbCtx, job.ID, leaseSecs, jobLog)

	err = w.safeHandleJob(ctx, job, jobLog)
	hbCancel()

	duration := time.Since(start)

	if err != nil {
		jobLog.Error().Err(err).Dur("duration", duration).Msg("job execution failed")
		w.handleJobFailure(ctx, job, err, jobLog)
	} else {
		jobLog.Info().Dur("duration", duration).Msg("job completed successfully")
		if completeErr := w.repo.CompleteJob(ctx, job.ID); completeErr != nil {
			jobLog.Error().Err(completeErr).Msg("failed to mark job as completed")
		}
	}

	return true
}

func (w *Worker) runLeaseHeartbeat(ctx context.Context, jobID pgtype.UUID, leaseSecs int32, log zerolog.Logger) {
	intervalSecs := leaseSecs / 3
	if intervalSecs < 10 {
		intervalSecs = 10
	}
	ticker := time.NewTicker(time.Duration(intervalSecs) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			extendCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := w.repo.ExtendJobLease(extendCtx, repository.ExtendJobLeaseParams{
				ID:           jobID,
				LeaseSeconds: leaseSecs,
			}); err != nil {
				log.Warn().Err(err).Msg("failed to extend job lease")
			}
			cancel()
		}
	}
}

func (w *Worker) safeHandleJob(ctx context.Context, job repository.Job, log zerolog.Logger) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic while handling job %s: %v", job.Type, r)
			log.Error().Interface("panic", r).Msg("recovered from panic in worker")
		}
	}()
	return w.handleJob(ctx, job, log)
}

func (w *Worker) emitDocLog(docID pgtype.UUID, level, stage, message string) {
	if !docID.Valid || w.repo == nil {
		return
	}
	logCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = w.repo.AppendDocumentLog(logCtx, repository.AppendDocumentLogParams{
		DocumentID: docID,
		Level:      level,
		Stage:      stage,
		Message:    message,
	})
}

func (w *Worker) handleJobFailure(ctx context.Context, job repository.Job, jobErr error, log zerolog.Logger) {
	dbCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	terminal := isPermanent(jobErr) || job.Attempts >= w.maxAttempts()
	errText := pgtype.Text{String: jobErr.Error(), Valid: true}

	if !terminal {
		delay := int32(5)
		for i := int32(1); i < job.Attempts; i++ {
			delay *= 3
		}
		w.emitDocLog(job.DocumentID, "warn", "retry", fmt.Sprintf("%s attempt %d failed: %s (retrying in %ds)", job.Type, job.Attempts, jobErr.Error(), delay))
		if retryErr := w.repo.ResetJobForRetry(dbCtx, repository.ResetJobForRetryParams{
			ID:           job.ID,
			DelaySeconds: delay,
			Error:        errText,
		}); retryErr != nil {
			log.Error().Err(retryErr).Msg("failed to reschedule job for retry")
		} else {
			log.Warn().Int32("retry_in_seconds", delay).Msg("scheduled job for retry")
		}
		return
	}

	w.emitDocLog(job.DocumentID, "error", "worker", fmt.Sprintf("%s failed permanently: %s", job.Type, jobErr.Error()))

	if failErr := w.repo.FailJob(dbCtx, repository.FailJobParams{
		ID:    job.ID,
		Error: errText,
	}); failErr != nil {
		log.Error().Err(failErr).Msg("failed to mark job as failed")
	}

	switch job.Type {
	case "DOCUMENT_PROCESS", "DOCUMENT_RECONCILE":
		if docErr := w.repo.FailDocument(dbCtx, repository.FailDocumentParams{
			ID:    job.DocumentID,
			Error: errText,
		}); docErr != nil {
			log.Error().Err(docErr).Msg("failed to mark document as failed")
		}
	case "PAGE_ANALYZE":
		if job.DocumentPageID.Valid {
			_, pageErr := w.db.Exec(dbCtx, `
				UPDATE document_pages
				SET status = 'failed',
				    error = $2,
				    extracted_json = COALESCE(extracted_json, '{}'::jsonb),
				    ocr_result = COALESCE(ocr_result, '{}'::jsonb),
				    updated_at = CURRENT_TIMESTAMP
				WHERE id = $1
			`, job.DocumentPageID, jobErr.Error())
			if pageErr != nil {
				log.Error().Err(pageErr).Msg("failed to mark document page as failed")
			}
		}

		// Even if this page permanently failed, check if all pages are now finished so
		// reconciliation can either compile remaining pages or fail the document cleanly.
		count, countErr := w.repo.CountUnfinishedPages(dbCtx, job.DocumentID)
		if countErr == nil && count == 0 {
			_ = w.repo.EnqueueUniqueDocumentJob(dbCtx, repository.EnqueueUniqueDocumentJobParams{
				DocumentID: job.DocumentID,
				Type:       "DOCUMENT_RECONCILE",
			})
		}
	}
}

func (w *Worker) handleJob(ctx context.Context, job repository.Job, log zerolog.Logger) error {
	switch job.Type {
	case "DOCUMENT_PROCESS":
		return w.processDocument(ctx, job, log)
	case "PAGE_ANALYZE":
		return w.processPage(ctx, job, log)
	case "DOCUMENT_RECONCILE":
		return w.reconcileDocument(ctx, job, log)
	default:
		return asPermanent(fmt.Errorf("unknown job type: %s", job.Type))
	}
}
