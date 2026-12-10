package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v4"
	"inktype-backend/internal/documentir"
	"inktype-backend/internal/errs"
	"inktype-backend/internal/middleware"
	"inktype-backend/internal/render"
	"inktype-backend/internal/repository"
	"inktype-backend/internal/server"
	"inktype-backend/internal/service"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type DocumentHandler struct {
	Handler
	services *service.Services
}

func NewDocumentHandler(s *server.Server, services *service.Services) *DocumentHandler {
	return &DocumentHandler{
		Handler:  NewHandler(s),
		services: services,
	}
}

type CreateDocumentRequest struct {
	Filename string `json:"filename"`
	Template string `json:"template,omitempty"`
	FileSize int64  `json:"file_size,omitempty"`
}

type RecompileDocumentRequest struct {
	Template string `json:"template"`
}

type UpdatePageBlocksRequest struct {
	Blocks    []documentir.Block `json:"blocks"`
	Recompile bool               `json:"recompile"`
}

type PageResponse struct {
	PageNumber int                `json:"page_number"`
	Status     string             `json:"status"`
	Error      string             `json:"error,omitempty"`
	ImageURL   string             `json:"image_url,omitempty"`
	Blocks     []documentir.Block `json:"blocks"`
}

type DocumentResponse struct {
	repository.Document
	Pages       []PageResponse           `json:"pages"`
	Logs        []repository.DocumentLog `json:"logs"`
	PDFUrl      string                   `json:"pdf_url,omitempty"`
	MDUrl       string                   `json:"markdown_url,omitempty"`
	OriginalURL string                   `json:"original_url,omitempty"`
}

var unsafeFilenameChars = regexp.MustCompile(`[^a-zA-Z0-9._\- ()]`)

// SanitizePDFFilename cleans a user-supplied filename, preventing path traversal
// and verifying it has a .pdf extension.
func SanitizePDFFilename(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("filename is required")
	}
	// Strip any path segments (both Unix and Windows separators)
	trimmed = strings.ReplaceAll(trimmed, "\\", "/")
	base := filepath.Base(trimmed)
	if base == "." || base == ".." || base == "/" || base == "" {
		return "", errors.New("invalid filename")
	}
	cleaned := strings.TrimSpace(unsafeFilenameChars.ReplaceAllString(base, "_"))
	if len(cleaned) > 200 {
		ext := filepath.Ext(cleaned)
		cleaned = cleaned[:200-len(ext)] + ext
	}
	if !strings.EqualFold(filepath.Ext(cleaned), ".pdf") {
		return "", errors.New("only .pdf files are supported")
	}
	return cleaned, nil
}

func (h *DocumentHandler) maxUploadBytes() int64 {
	if h.server != nil && h.server.Config != nil && h.server.Config.Server.MaxUploadSizeMB > 0 {
		return h.server.Config.Server.MaxUploadSizeMB * 1024 * 1024
	}
	return 50 * 1024 * 1024
}

func (h *DocumentHandler) Create(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	if h.services.Storage == nil {
		h.server.Logger.Error().Msg("storage service is not initialized")
		return errs.NewInternalServerError()
	}

	var req CreateDocumentRequest
	if err := c.Bind(&req); err != nil {
		return errs.NewBadRequestError("invalid request body", false, nil, nil, nil)
	}

	filename, err := SanitizePDFFilename(req.Filename)
	if err != nil {
		return errs.NewBadRequestError(err.Error(), false, nil, nil, nil)
	}

	maxBytes := h.maxUploadBytes()
	if req.FileSize > maxBytes {
		return errs.NewBadRequestError(
			fmt.Sprintf("file size exceeds maximum limit of %d MB", maxBytes/(1024*1024)),
			false, nil, nil, nil,
		)
	}

	template := render.TemplateBook
	if req.Template != "" {
		if !render.ValidTemplate(req.Template) {
			return errs.NewBadRequestError("template must be one of: book, minimal, academic, modern", false, nil, nil, nil)
		}
		template = render.NormalizeTemplate(req.Template)
	}

	docKeyID := uuid.New()
	objectKey := fmt.Sprintf("uploads/%s/%s/%s", userID, docKeyID.String(), filename)

	presignedURL, err := h.services.Storage.GeneratePresignedUploadURL(c.Request().Context(), objectKey, 15*time.Minute)
	if err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to generate presigned url")
		return errs.NewInternalServerError()
	}

	fileSize := pgtype.Int8{Int64: req.FileSize, Valid: req.FileSize > 0}
	doc, err := h.services.DocumentRepo.CreateDocument(c.Request().Context(), repository.CreateDocumentParams{
		ClerkUserID:      userID,
		OriginalFilename: filename,
		InputObjectKey:   objectKey,
		Template:         template,
		FileSize:         fileSize,
	})
	if err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to create document in db")
		return errs.NewInternalServerError()
	}

	return c.JSON(http.StatusCreated, map[string]interface{}{
		"document":   doc,
		"upload_url": presignedURL,
	})
}

func (h *DocumentHandler) List(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	limit := int32(50)
	if rawLimit := c.QueryParam("limit"); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			if parsed > 100 {
				parsed = 100
			}
			limit = int32(parsed)
		}
	}

	offset := int32(0)
	if rawOffset := c.QueryParam("offset"); rawOffset != "" {
		if parsed, err := strconv.Atoi(rawOffset); err == nil && parsed >= 0 {
			offset = int32(parsed)
		}
	}

	query := strings.TrimSpace(c.QueryParam("q"))

	docs, err := h.services.DocumentRepo.ListDocuments(c.Request().Context(), repository.ListDocumentsParams{
		ClerkUserID: userID,
		Query:       query,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to list documents")
		return errs.NewInternalServerError()
	}

	if docs == nil {
		docs = make([]repository.Document, 0)
	}

	return c.JSON(http.StatusOK, docs)
}

func (h *DocumentHandler) Get(c echo.Context) error {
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
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.NewNotFoundError("document not found", false, nil)
		}
		h.server.Logger.Error().Err(err).Msg("failed to get document")
		return errs.NewNotFoundError("document not found", false, nil)
	}

	pages, err := h.services.DocumentRepo.GetDocumentPages(c.Request().Context(), pgDocID)
	if err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to get document pages")
		return errs.NewInternalServerError()
	}

	pageResponses := make([]PageResponse, 0, len(pages))
	for _, p := range pages {
		var pageIR documentir.Page
		if len(p.ExtractedJson) > 0 {
			_ = json.Unmarshal(p.ExtractedJson, &pageIR)
		}
		blocks := pageIR.Blocks
		if blocks == nil {
			blocks = make([]documentir.Block, 0)
		}

		pr := PageResponse{
			PageNumber: int(p.PageNumber),
			Status:     p.Status,
			Blocks:     blocks,
		}
		if p.Error.Valid {
			pr.Error = p.Error.String
		}
		if p.ImageObjectKey != "" {
			pr.ImageURL = fmt.Sprintf("/api/v1/documents/%s/pages/%d/image", docID.String(), p.PageNumber)
		}
		pageResponses = append(pageResponses, pr)
	}

	logs, _ := h.services.DocumentRepo.GetDocumentLogs(c.Request().Context(), repository.GetDocumentLogsParams{
		DocumentID: pgDocID,
		AfterID:    0,
	})
	if logs == nil {
		logs = make([]repository.DocumentLog, 0)
	}

	resp := DocumentResponse{
		Document:    doc,
		Pages:       pageResponses,
		Logs:        logs,
		OriginalURL: fmt.Sprintf("/api/v1/documents/%s/download?format=original&inline=true", docID.String()),
	}

	if doc.OutputObjectKey.Valid && doc.OutputObjectKey.String != "" {
		resp.PDFUrl = fmt.Sprintf("/api/v1/documents/%s/download?format=pdf", docID.String())
		resp.MDUrl = fmt.Sprintf("/api/v1/documents/%s/download?format=md", docID.String())
	}

	return c.JSON(http.StatusOK, resp)
}

func (h *DocumentHandler) Download(c echo.Context) error {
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

	format := strings.ToLower(strings.TrimSpace(c.QueryParam("format")))
	if format == "" {
		format = "pdf"
	}

	stem := strings.TrimSuffix(doc.OriginalFilename, filepath.Ext(doc.OriginalFilename))
	if stem == "" {
		stem = "document"
	}

	var objectKey, contentType, downloadName string
	switch format {
	case "md", "markdown":
		if !doc.OutputObjectKey.Valid || doc.OutputObjectKey.String == "" {
			return errs.NewNotFoundError("markdown output not available yet", false, nil)
		}
		objectKey = "output/" + docID.String() + "/result.md"
		contentType = "text/markdown; charset=utf-8"
		downloadName = stem + ".md"
	case "original":
		objectKey = doc.InputObjectKey
		contentType = "application/pdf"
		downloadName = doc.OriginalFilename
	case "pdf":
		if !doc.OutputObjectKey.Valid || doc.OutputObjectKey.String == "" {
			return errs.NewNotFoundError("typeset PDF output not available yet", false, nil)
		}
		objectKey = doc.OutputObjectKey.String
		contentType = "application/pdf"
		downloadName = stem + "-typeset.pdf"
	default:
		return errs.NewBadRequestError("invalid format: must be pdf, md, or original", false, nil, nil, nil)
	}

	reader, err := h.services.Storage.GetFile(c.Request().Context(), objectKey)
	if err != nil {
		return errs.NewNotFoundError("file not found", false, nil)
	}
	defer reader.Close()

	disposition := "attachment"
	if c.QueryParam("inline") == "true" || c.QueryParam("inline") == "1" {
		disposition = "inline"
	}
	safeDownloadName := strings.ReplaceAll(downloadName, `"`, "")

	c.Response().Header().Set("Content-Type", contentType)
	c.Response().Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="%s"`, disposition, safeDownloadName))
	if format == "original" {
		c.Response().Header().Set("Cache-Control", "private, max-age=300")
	} else {
		c.Response().Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	}
	c.Response().WriteHeader(http.StatusOK)
	_, err = io.Copy(c.Response().Writer, reader)
	return err
}

func (h *DocumentHandler) PageImage(c echo.Context) error {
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

	pgDocID := pgtype.UUID{Bytes: docID, Valid: true}

	// Verify ownership
	if _, err := h.services.DocumentRepo.GetDocument(c.Request().Context(), repository.GetDocumentParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	}); err != nil {
		return errs.NewNotFoundError("document not found", false, nil)
	}

	page, err := h.services.DocumentRepo.GetDocumentPageByNumber(c.Request().Context(), repository.GetDocumentPageByNumberParams{
		DocumentID: pgDocID,
		PageNumber: int32(pageNum),
	})
	if err != nil {
		return errs.NewNotFoundError("page not found", false, nil)
	}

	reader, err := h.services.Storage.GetFile(c.Request().Context(), page.ImageObjectKey)
	if err != nil {
		return errs.NewNotFoundError("page image not found", false, nil)
	}
	defer reader.Close()

	c.Response().Header().Set("Content-Type", "image/png")
	c.Response().Header().Set("Cache-Control", "private, max-age=3600")
	c.Response().WriteHeader(http.StatusOK)
	_, err = io.Copy(c.Response().Writer, reader)
	return err
}

func (h *DocumentHandler) Delete(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return errs.NewBadRequestError("invalid document id", false, nil, nil, nil)
	}

	pgDocID := pgtype.UUID{Bytes: docID, Valid: true}

	// Verify ownership and collect storage keys for cleanup
	doc, err := h.services.DocumentRepo.GetDocument(c.Request().Context(), repository.GetDocumentParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	})
	if err != nil {
		return errs.NewNotFoundError("document not found", false, nil)
	}

	pages, _ := h.services.DocumentRepo.GetDocumentPages(c.Request().Context(), pgDocID)

	if err := h.services.DocumentRepo.DeleteDocument(c.Request().Context(), repository.DeleteDocumentParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	}); err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to delete document")
		return errs.NewInternalServerError()
	}

	// Best-effort cleanup of storage objects asynchronously
	if h.services.Storage != nil {
		keysToDelete := make([]string, 0, len(pages)+3)
		if doc.InputObjectKey != "" {
			keysToDelete = append(keysToDelete, doc.InputObjectKey)
		}
		if doc.OutputObjectKey.Valid && doc.OutputObjectKey.String != "" {
			keysToDelete = append(keysToDelete, doc.OutputObjectKey.String)
		}
		keysToDelete = append(keysToDelete, "output/"+docID.String()+"/result.md")
		for _, p := range pages {
			if p.ImageObjectKey != "" {
				keysToDelete = append(keysToDelete, p.ImageObjectKey)
			}
		}

		go func(keys []string) {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			for _, key := range keys {
				if delErr := h.services.Storage.DeleteFile(cleanupCtx, key); delErr != nil {
					h.server.Logger.Warn().Err(delErr).Str("key", key).Msg("failed to delete orphaned storage object")
				}
			}
		}(keysToDelete)
	}

	return c.NoContent(http.StatusNoContent)
}

func (h *DocumentHandler) Me(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	return c.JSON(http.StatusOK, map[string]string{
		"user_id": userID,
	})
}
