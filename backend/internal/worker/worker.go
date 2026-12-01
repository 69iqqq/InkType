package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"

	"inktype-backend/internal/ai"
	"inktype-backend/internal/config"
	"inktype-backend/internal/documentir"
	"inktype-backend/internal/ocr"
	"inktype-backend/internal/pdf"
	"inktype-backend/internal/render"
	"inktype-backend/internal/repository"
	"inktype-backend/internal/storage"
)

// permanentError marks errors that should not be retried (e.g., corrupt PDF, exceeded page limit).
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

func (w *Worker) handleJobFailure(ctx context.Context, job repository.Job, jobErr error, log zerolog.Logger) {
	// Use a fresh context with timeout in case the main context was just cancelled.
	dbCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	terminal := isPermanent(jobErr) || job.Attempts >= w.maxAttempts()
	errText := pgtype.Text{String: jobErr.Error(), Valid: true}

	if !terminal {
		// Exponential backoff: 5s, 15s, 45s...
		delay := int32(5)
		for i := int32(1); i < job.Attempts; i++ {
			delay *= 3
		}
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

	// Permanent failure: mark job failed AND propagate failure to page/document.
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

func (w *Worker) processPage(ctx context.Context, job repository.Job, log zerolog.Logger) error {
	p, err := w.repo.GetDocumentPage(ctx, job.DocumentPageID)
	if err != nil {
		return asPermanent(fmt.Errorf("failed to get page: %w", err))
	}

	log.Info().Int32("page_number", p.PageNumber).Msg("analyzing page")

	// Use pre-extracted embedded text from processDocument when available.
	embeddedText := ""
	if p.EmbeddedText.Valid {
		embeddedText = p.EmbeddedText.String
	}

	imgReader, err := w.storage.GetFile(ctx, p.ImageObjectKey)
	if err != nil {
		return fmt.Errorf("failed to get page image from storage: %w", err)
	}
	defer imgReader.Close()

	imageBytes, err := io.ReadAll(imgReader)
	if err != nil {
		return fmt.Errorf("failed to read page image: %w", err)
	}

	var ocrResult *ocr.OCRResult
	if embeddedText == "" && w.ocr != nil {
		ocrRes, ocrErr := w.ocr.ExtractText(ctx, imageBytes)
		if ocrErr != nil {
			log.Warn().Err(ocrErr).Int32("page", p.PageNumber).Msg("OCR failed, continuing with vision-only analysis")
		} else if ocrRes.ExtractedText != "" {
			ocrResult = &ocrRes
		}
	}

	res, err := w.vision.AnalyzePage(ctx, ai.PageAnalysisRequest{
		ImageObjectKey: p.ImageObjectKey,
		ImageBytes:     imageBytes,
		OCRResult:      ocrResult,
		EmbeddedText:   embeddedText,
		PageNumber:     int(p.PageNumber),
	})
	if err != nil {
		return fmt.Errorf("page analysis failed for page %d: %w", p.PageNumber, err)
	}

	pageJson, err := json.Marshal(res.Page)
	if err != nil {
		return fmt.Errorf("failed to marshal page IR: %w", err)
	}

	ocrJsonStr := "{}"
	if ocrResult != nil {
		if ocrJsonBytes, marshalErr := json.Marshal(ocrResult); marshalErr == nil {
			ocrJsonStr = string(ocrJsonBytes)
		}
	}

	// Pass JSONB as text string with ::jsonb cast for Neon PgBouncer Simple Protocol compatibility.
	_, err = w.db.Exec(ctx, `
		UPDATE document_pages
		SET status = 'completed',
		    extracted_json = $2::jsonb,
		    ocr_result = $3::jsonb,
		    embedded_text = COALESCE($4, embedded_text),
		    error = NULL,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, p.ID, string(pageJson), ocrJsonStr, pgtype.Text{String: embeddedText, Valid: embeddedText != ""})
	if err != nil {
		return fmt.Errorf("failed to save page results: %w", err)
	}

	count, err := w.repo.CountUnfinishedPages(ctx, job.DocumentID)
	if err != nil {
		return fmt.Errorf("failed to count unfinished pages: %w", err)
	}
	if count == 0 {
		// Deduplicated enqueue via partial unique index prevents concurrent duplicate reconciliations.
		if err := w.repo.EnqueueUniqueDocumentJob(ctx, repository.EnqueueUniqueDocumentJobParams{
			DocumentID: job.DocumentID,
			Type:       "DOCUMENT_RECONCILE",
		}); err != nil {
			return fmt.Errorf("failed to enqueue reconcile job: %w", err)
		}
	}

	return nil
}

func (w *Worker) reconcileDocument(ctx context.Context, job repository.Job, log zerolog.Logger) error {
	doc, err := w.repo.GetDocumentByID(ctx, job.DocumentID)
	if err != nil {
		return asPermanent(fmt.Errorf("failed to get document: %w", err))
	}

	pages, err := w.repo.GetDocumentPages(ctx, job.DocumentID)
	if err != nil {
		return fmt.Errorf("failed to get document pages: %w", err)
	}

	if len(pages) == 0 {
		return asPermanent(errors.New("document has no pages to compile"))
	}

	docIR := &documentir.Document{}
	completedPages := 0
	var firstPageErr string

	for _, p := range pages {
		if p.Status == "failed" {
			if firstPageErr == "" && p.Error.Valid {
				firstPageErr = p.Error.String
			}
			continue
		}
		var pageIR documentir.Page
		if len(p.ExtractedJson) > 0 {
			if err := json.Unmarshal(p.ExtractedJson, &pageIR); err != nil {
				log.Warn().Err(err).Int32("page", p.PageNumber).Msg("failed to parse page json")
				continue
			}
			if pageIR.PageNumber == 0 {
				pageIR.PageNumber = int(p.PageNumber)
			}
			docIR.Pages = append(docIR.Pages, pageIR)
			completedPages++
		}
	}

	if completedPages == 0 {
		if firstPageErr != "" {
			return asPermanent(fmt.Errorf("all pages failed analysis: %s", firstPageErr))
		}
		return asPermanent(errors.New("all pages failed analysis"))
	}

	templateName := render.NormalizeTemplate(doc.Template)
	compileDoc := docIR

	// In Book mode, run a document-level AI editorial pass to unify chapters, smooth broken
	// page-boundary sentences, expand shorthand into textbook prose, and add callout boxes.
	if templateName == render.TemplateBook && w.vision != nil {
		log.Info().Msg("running book-structure editorial pass")
		structured, bookErr := w.vision.StructureAsBook(ctx, docIR, doc.OriginalFilename)
		if bookErr != nil {
			log.Warn().Err(bookErr).Msg("book editorial pass failed, falling back to raw page IR")
		} else if structured != nil && len(structured.Pages) > 0 {
			compileDoc = structured
		}
	}

	typstRenderer := render.NewTypstRenderer()
	var repairFn render.TypstRepairFunc
	if w.vision != nil {
		repairFn = w.vision.FixTypstSource
	}
	pdfBytes, err := typstRenderer.CompileDocumentWithRepair(ctx, compileDoc, templateName, repairFn)
	if err != nil {
		return fmt.Errorf("failed to compile Typst PDF (template=%s): %w", templateName, err)
	}

	outputKey := "output/" + job.DocumentID.String() + "/result.pdf"
	if err := w.storage.Upload(ctx, outputKey, pdfBytes); err != nil {
		return fmt.Errorf("failed to upload compiled PDF: %w", err)
	}

	mdRenderer := render.NewMarkdownRenderer()
	mdBytes, err := mdRenderer.CompileDocument(ctx, compileDoc)
	if err != nil {
		return fmt.Errorf("failed to compile markdown: %w", err)
	}

	mdOutputKey := "output/" + job.DocumentID.String() + "/result.md"
	if err := w.storage.Upload(ctx, mdOutputKey, mdBytes); err != nil {
		return fmt.Errorf("failed to upload markdown document: %w", err)
	}

	log.Info().
		Int("completed_pages", completedPages).
		Int("total_pages", len(pages)).
		Str("template", templateName).
		Msg("reconciliation complete")

	return w.repo.CompleteDocument(ctx, repository.CompleteDocumentParams{
		ID:              job.DocumentID,
		OutputObjectKey: pgtype.Text{String: outputKey, Valid: true},
	})
}

func (w *Worker) processDocument(ctx context.Context, job repository.Job, log zerolog.Logger) error {
	doc, err := w.repo.GetDocumentByID(ctx, job.DocumentID)
	if err != nil {
		return asPermanent(fmt.Errorf("failed to get document: %w", err))
	}

	if err := w.repo.UpdateDocumentStatus(ctx, repository.UpdateDocumentStatusParams{
		ID:     doc.ID,
		Status: "processing",
	}); err != nil {
		return fmt.Errorf("failed to update document status: %w", err)
	}

	// Open PDF once to validate, count pages, render PNGs, and extract embedded text.
	session, err := w.pdfRender.Open(ctx, doc.InputObjectKey)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return asPermanent(fmt.Errorf("pdf validation failed: %w", err))
	}
	defer session.Close()

	pageCount := session.NumPages()
	if pageCount <= 0 {
		return asPermanent(errors.New("PDF contains no pages"))
	}
	if pageCount > w.maxPages() {
		return asPermanent(fmt.Errorf("PDF has %d pages, which exceeds the maximum limit of %d pages", pageCount, w.maxPages()))
	}

	if err := w.repo.UpdateDocumentStatus(ctx, repository.UpdateDocumentStatusParams{
		ID:      doc.ID,
		Status:  "processing",
		Column3: int32(pageCount),
	}); err != nil {
		return fmt.Errorf("failed to update document page count: %w", err)
	}

	existingPages, err := w.repo.GetDocumentPages(ctx, doc.ID)
	if err != nil {
		return fmt.Errorf("failed to check existing pages: %w", err)
	}
	existingPageMap := make(map[int32]bool, len(existingPages))
	for _, p := range existingPages {
		existingPageMap[p.PageNumber] = true
	}

	for i := 1; i <= pageCount; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if existingPageMap[int32(i)] {
			log.Info().Int("page", i).Msg("page already exists, skipping creation")
			continue
		}

		imgData, err := session.RenderPage(i)
		if err != nil {
			return fmt.Errorf("failed to render page %d: %w", i, err)
		}

		embeddedText, textErr := session.ExtractText(i)
		if textErr != nil {
			log.Warn().Err(textErr).Int("page", i).Msg("failed to extract embedded text, continuing")
			embeddedText = ""
		}

		imageObjectKey := fmt.Sprintf("users/%s/documents/%s/pages/%d.png", doc.ClerkUserID, doc.ID.String(), i)
		if err := w.storage.Upload(ctx, imageObjectKey, imgData); err != nil {
			return fmt.Errorf("failed to upload page %d: %w", i, err)
		}

		page, err := w.repo.CreateDocumentPage(ctx, repository.CreateDocumentPageParams{
			DocumentID:     doc.ID,
			PageNumber:     int32(i),
			ImageObjectKey: imageObjectKey,
			EmbeddedText:   pgtype.Text{String: embeddedText, Valid: embeddedText != ""},
		})
		if err != nil {
			return fmt.Errorf("failed to create document_page record: %w", err)
		}

		if _, err := w.repo.EnqueueJob(ctx, repository.EnqueueJobParams{
			DocumentID:     doc.ID,
			DocumentPageID: page.ID,
			Type:           "PAGE_ANALYZE",
		}); err != nil {
			return fmt.Errorf("failed to enqueue PAGE_ANALYZE job: %w", err)
		}
	}

	return nil
}
