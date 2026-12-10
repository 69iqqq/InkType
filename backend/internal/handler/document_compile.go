package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v4"
	"inktype-backend/internal/documentir"
	"inktype-backend/internal/errs"
	"inktype-backend/internal/middleware"
	"inktype-backend/internal/render"
	"inktype-backend/internal/repository"
	"net/http"
	"strconv"
)

func (h *DocumentHandler) UpdatePageBlocks(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return errs.NewBadRequestError("invalid document id", false, nil, nil, nil)
	}

	pageNum, err := strconv.Atoi(c.Param("page"))
	if err != nil || pageNum < 1 {
		return errs.NewBadRequestError("invalid page number", false, nil, nil, nil)
	}

	var req UpdatePageBlocksRequest
	if err := c.Bind(&req); err != nil {
		return errs.NewBadRequestError("invalid request body", false, nil, nil, nil)
	}

	pgDocID := pgtype.UUID{Bytes: docID, Valid: true}
	doc, err := h.services.DocumentRepo.GetDocument(c.Request().Context(), repository.GetDocumentParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	})
	if err != nil {
		return errs.NewNotFoundError("document not found", false, nil)
	}

	if _, err := h.services.DocumentRepo.GetDocumentPageByNumber(c.Request().Context(), repository.GetDocumentPageByNumberParams{
		DocumentID: pgDocID,
		PageNumber: int32(pageNum),
	}); err != nil {
		return errs.NewNotFoundError("page not found", false, nil)
	}

	pageIR := documentir.Page{
		PageNumber: pageNum,
		Blocks:     req.Blocks,
	}
	jsonBytes, err := json.Marshal(pageIR)
	if err != nil {
		return errs.NewBadRequestError("invalid blocks payload", false, nil, nil, nil)
	}

	if err := h.services.DocumentRepo.UpdateDocumentPageExtractedJSON(c.Request().Context(), repository.UpdateDocumentPageExtractedJSONParams{
		DocumentID:    pgDocID,
		ExtractedJson: string(jsonBytes),
		PageNumber:    int32(pageNum),
	}); err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to update page blocks")
		return errs.NewInternalServerError()
	}

	if req.Recompile {
		if err := h.compileDocumentLocally(c.Request().Context(), pgDocID, docID, doc.Template); err != nil {
			h.server.Logger.Error().Err(err).Msg("local Typst recompile failed after manual edit")
			return errs.NewBadRequestError(fmt.Sprintf("Typst compilation failed: %v", err), true, nil, nil, nil)
		}
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"page_number": pageNum,
		"blocks":      req.Blocks,
		"status":      "completed",
		"recompiled":  req.Recompile,
	})
}

// compileDocumentLocally compiles all document pages synchronously with local Typst.
func (h *DocumentHandler) compileDocumentLocally(ctx context.Context, pgDocID pgtype.UUID, docID uuid.UUID, template string) error {
	if h.services.Storage == nil {
		return errors.New("storage service is not initialized")
	}

	pages, err := h.services.DocumentRepo.GetDocumentPages(ctx, pgDocID)
	if err != nil {
		return fmt.Errorf("failed to load document pages: %w", err)
	}

	docIR := &documentir.Document{}
	for _, p := range pages {
		if p.Status == "failed" {
			continue
		}
		var pageIR documentir.Page
		if len(p.ExtractedJson) > 0 {
			if err := json.Unmarshal(p.ExtractedJson, &pageIR); err != nil {
				continue
			}
			if pageIR.PageNumber == 0 {
				pageIR.PageNumber = int(p.PageNumber)
			}
			docIR.Pages = append(docIR.Pages, pageIR)
		}
	}
	if len(docIR.Pages) == 0 {
		docIR.Pages = []documentir.Page{{PageNumber: 1, Blocks: []documentir.Block{}}}
	}

	templateName := render.NormalizeTemplate(template)
	typstRenderer := render.NewTypstRenderer()

	pdfBytes, err := typstRenderer.CompileDocumentWithHooks(ctx, docIR, templateName, nil, func(level, msg string) {
		_ = h.services.DocumentRepo.AppendDocumentLog(ctx, repository.AppendDocumentLogParams{
			DocumentID: pgDocID,
			Level:      level,
			Stage:      "typst",
			Message:    msg,
		})
	})
	if err != nil {
		_ = h.services.DocumentRepo.AppendDocumentLog(ctx, repository.AppendDocumentLogParams{
			DocumentID: pgDocID,
			Level:      "error",
			Stage:      "typst",
			Message:    err.Error(),
		})
		return err
	}

	outputKey := "output/" + docID.String() + "/result.pdf"
	if err := h.services.Storage.Upload(ctx, outputKey, pdfBytes); err != nil {
		return fmt.Errorf("failed to store compiled PDF: %w", err)
	}

	mdRenderer := render.NewMarkdownRenderer()
	mdBytes, err := mdRenderer.CompileDocument(ctx, docIR)
	if err != nil {
		return fmt.Errorf("failed to generate markdown: %w", err)
	}
	mdOutputKey := "output/" + docID.String() + "/result.md"
	if err := h.services.Storage.Upload(ctx, mdOutputKey, mdBytes); err != nil {
		return fmt.Errorf("failed to store markdown: %w", err)
	}

	if err := h.services.DocumentRepo.CompleteDocument(ctx, repository.CompleteDocumentParams{
		ID:              pgDocID,
		OutputObjectKey: pgtype.Text{String: outputKey, Valid: true},
	}); err != nil {
		return fmt.Errorf("failed to finalize document record: %w", err)
	}

	_ = h.services.DocumentRepo.AppendDocumentLog(ctx, repository.AppendDocumentLogParams{
		DocumentID: pgDocID,
		Level:      "info",
		Stage:      "done",
		Message:    fmt.Sprintf("recompiled result.pdf (%d KB) locally with %s template", len(pdfBytes)/1024, templateName),
	})

	return nil
}

func (h *DocumentHandler) Recompile(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return errs.NewBadRequestError("invalid document id", false, nil, nil, nil)
	}

	var req RecompileDocumentRequest
	if err := c.Bind(&req); err != nil {
		return errs.NewBadRequestError("invalid request body", false, nil, nil, nil)
	}

	if req.Template != "" && !render.ValidTemplate(req.Template) {
		return errs.NewBadRequestError("template must be one of: book, minimal, academic, modern", false, nil, nil, nil)
	}

	pgDocID := pgtype.UUID{Bytes: docID, Valid: true}
	doc, err := h.services.DocumentRepo.GetDocument(c.Request().Context(), repository.GetDocumentParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	})
	if err != nil {
		return errs.NewNotFoundError("document not found", false, nil)
	}

	if doc.Status == "processing" {
		return errs.NewBadRequestError("document is already processing", false, nil, nil, nil)
	}

	template := doc.Template
	if req.Template != "" {
		template = render.NormalizeTemplate(req.Template)
		if err := h.services.DocumentRepo.UpdateDocumentTemplate(c.Request().Context(), repository.UpdateDocumentTemplateParams{
			ID:          pgDocID,
			Template:    template,
			ClerkUserID: userID,
		}); err != nil {
			h.server.Logger.Error().Err(err).Msg("failed to update template")
			return errs.NewInternalServerError()
		}
	}

	pages, err := h.services.DocumentRepo.GetDocumentPages(c.Request().Context(), pgDocID)
	if err != nil || len(pages) == 0 {
		return errs.NewBadRequestError("document has no analyzed pages to recompile", false, nil, nil, nil)
	}

	if err := h.compileDocumentLocally(c.Request().Context(), pgDocID, docID, template); err != nil {
		h.server.Logger.Error().Err(err).Msg("local Typst template recompile failed")
		return errs.NewBadRequestError(fmt.Sprintf("Typst compilation failed: %v", err), true, nil, nil, nil)
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"status":   "completed",
		"template": template,
	})
}

func (h *DocumentHandler) Convert(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return errs.NewBadRequestError("invalid document id", false, nil, nil, nil)
	}

	pgDocID := pgtype.UUID{Bytes: docID, Valid: true}

	doc, err := h.services.DocumentRepo.GetDocument(c.Request().Context(), repository.GetDocumentParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	})
	if err != nil {
		return errs.NewNotFoundError("document not found", false, nil)
	}

	// Idempotency guard: reject duplicate conversion while active
	if doc.Status == "processing" {
		return errs.NewConflictError("document is already being processed", false, nil)
	}

	force := c.QueryParam("force") == "true"
	if doc.Status == "completed" && !force {
		return c.JSON(http.StatusOK, map[string]interface{}{
			"status":      "completed",
			"document_id": docID.String(),
		})
	}

	// Verify the uploaded PDF actually exists in storage before queuing worker work
	if h.services.Storage != nil {
		exists, existErr := h.services.Storage.Exists(c.Request().Context(), doc.InputObjectKey)
		if existErr != nil {
			h.server.Logger.Error().Err(existErr).Msg("failed to verify uploaded file existence")
			return errs.NewInternalServerError()
		}
		if !exists {
			return errs.NewBadRequestError("uploaded PDF file not found in storage; please upload the file first", false, nil, nil, nil)
		}
	}

	// If retrying a failed or forced document, clear old pages so we start fresh
	if doc.Status == "failed" || force {
		if err := h.services.DocumentRepo.DeleteDocumentPages(c.Request().Context(), pgDocID); err != nil {
			h.server.Logger.Error().Err(err).Msg("failed to clear previous pages for retry")
			return errs.NewInternalServerError()
		}
	}

	if err := h.services.DocumentRepo.ResetDocumentForRetry(c.Request().Context(), repository.ResetDocumentForRetryParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	}); err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to update document status before enqueue")
		return errs.NewInternalServerError()
	}

	if err := h.services.DocumentRepo.EnqueueUniqueDocumentJob(c.Request().Context(), repository.EnqueueUniqueDocumentJobParams{
		DocumentID: pgDocID,
		Type:       "DOCUMENT_PROCESS",
	}); err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to enqueue DOCUMENT_PROCESS job")
		return errs.NewInternalServerError()
	}

	_ = h.services.DocumentRepo.AppendDocumentLog(c.Request().Context(), repository.AppendDocumentLogParams{
		DocumentID: pgDocID,
		Level:      "info",
		Stage:      "queue",
		Message:    fmt.Sprintf("queued conversion job (%s template)", doc.Template),
	})

	return c.JSON(http.StatusAccepted, map[string]interface{}{
		"document_id": docID.String(),
		"type":        "DOCUMENT_PROCESS",
		"status":      "pending",
	})
}
