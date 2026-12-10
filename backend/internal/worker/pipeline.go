package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/rs/zerolog"

	"inktype-backend/internal/ai"
	"inktype-backend/internal/documentir"
	"inktype-backend/internal/ocr"
	"inktype-backend/internal/render"
	"inktype-backend/internal/repository"
)

func (w *Worker) processPage(ctx context.Context, job repository.Job, log zerolog.Logger) error {
	p, err := w.repo.GetDocumentPage(ctx, job.DocumentPageID)
	if err != nil {
		return asPermanent(fmt.Errorf("failed to get page: %w", err))
	}

	log.Info().Int32("page_number", p.PageNumber).Msg("analyzing page")
	w.emitDocLog(job.DocumentID, "info", "vision", fmt.Sprintf("page %d: analyzing handwriting, math & diagrams with Gemini Vision...", p.PageNumber))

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
			w.emitDocLog(job.DocumentID, "warn", "ocr", fmt.Sprintf("page %d: OCR skipped (%v), continuing with Vision AI", p.PageNumber, ocrErr))
		} else if ocrRes.ExtractedText != "" {
			ocrResult = &ocrRes
			w.emitDocLog(job.DocumentID, "info", "ocr", fmt.Sprintf("page %d: extracted %d chars via Tesseract OCR", p.PageNumber, len(ocrRes.ExtractedText)))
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

	eqCount, visCount := 0, 0
	for _, b := range res.Page.Blocks {
		if b.Type == documentir.TypeEquation {
			eqCount++
		} else if b.Type == documentir.TypeGraph || b.Type == documentir.TypeDiagram {
			visCount++
		}
	}
	w.emitDocLog(job.DocumentID, "info", "vision", fmt.Sprintf("page %d: extracted %d blocks (%d eq, %d figure)", p.PageNumber, len(res.Page.Blocks), eqCount, visCount))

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

	if templateName == render.TemplateBook && w.vision != nil {
		log.Info().Msg("running book-structure editorial pass")
		w.emitDocLog(job.DocumentID, "info", "book", fmt.Sprintf("running zero-loss Book editorial polish across %d page(s)...", completedPages))
		structured, bookErr := w.vision.StructureAsBook(ctx, docIR, doc.OriginalFilename)
		if bookErr != nil {
			log.Warn().Err(bookErr).Msg("book editorial pass failed, falling back to raw page IR")
			w.emitDocLog(job.DocumentID, "warn", "book", fmt.Sprintf("book editorial pass failed (%v); keeping verbatim page IR", bookErr))
		} else if structured != nil && len(structured.Pages) > 0 {
			compileDoc = structured
			w.emitDocLog(job.DocumentID, "info", "book", fmt.Sprintf("book structure ready: %q", structured.Title))
		}
	}

	typstRenderer := render.NewTypstRenderer()
	var repairFn render.TypstRepairFunc
	if w.vision != nil {
		repairFn = w.vision.FixTypstSource
	}
	pdfBytes, err := typstRenderer.CompileDocumentWithHooks(ctx, compileDoc, templateName, repairFn, func(level, msg string) {
		w.emitDocLog(job.DocumentID, level, "typst", msg)
	})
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

	w.emitDocLog(job.DocumentID, "info", "done", fmt.Sprintf("compiled result.pdf (%d KB) and result.md (%d KB)", len(pdfBytes)/1024, len(mdBytes)/1024))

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

	w.emitDocLog(doc.ID, "info", "pdf", fmt.Sprintf("opening %s and validating PDF structure...", doc.OriginalFilename))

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

	w.emitDocLog(doc.ID, "info", "pdf", fmt.Sprintf("validated %d page(s), rendering at 200 DPI...", pageCount))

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
		w.emitDocLog(doc.ID, "info", "pdf", fmt.Sprintf("rendered page %d/%d (%d KB PNG) and queued analysis", i, pageCount, len(imgData)/1024))
	}

	return nil
}
