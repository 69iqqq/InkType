package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v4"

	"inktype-backend/internal/errs"
	"inktype-backend/internal/middleware"
	"inktype-backend/internal/repository"
)

func (h *DocumentHandler) checkWSOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	if h.server == nil || h.server.Config == nil {
		return false
	}
	for _, allowed := range h.server.Config.Server.CORSAllowedOrigins {
		if allowed == "*" || strings.EqualFold(strings.TrimRight(allowed, "/"), strings.TrimRight(origin, "/")) {
			return true
		}
	}
	return false
}

func (h *DocumentHandler) WS(c echo.Context) error {
	userID, ok := c.Get(middleware.UserIDKey).(string)
	if !ok || userID == "" {
		return errs.NewUnauthorizedError("Unauthorized", false)
	}

	docID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return errs.NewBadRequestError("invalid document id", false, nil, nil, nil)
	}

	pgDocID := pgtype.UUID{Bytes: docID, Valid: true}

	// Verify ownership BEFORE upgrading the connection
	if _, err := h.services.DocumentRepo.GetDocument(c.Request().Context(), repository.GetDocumentParams{
		ID:          pgDocID,
		ClerkUserID: userID,
	}); err != nil {
		return errs.NewNotFoundError("document not found", false, nil)
	}

	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     h.checkWSOrigin,
	}

	ws, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}
	defer ws.Close()

	// Track client disconnects via a read pump goroutine
	clientDone := make(chan struct{})
	ws.SetReadLimit(512)
	_ = ws.SetReadDeadline(time.Now().Add(60 * time.Second))
	ws.SetPongHandler(func(string) error {
		_ = ws.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	go func() {
		defer close(clientDone)
		for {
			if _, _, readErr := ws.ReadMessage(); readErr != nil {
				return
			}
		}
	}()

	ctx := c.Request().Context()
	var lastLogID int64
	sendSnapshot := func() (done bool, writeErr error) {
		doc, err := h.services.DocumentRepo.GetDocument(ctx, repository.GetDocumentParams{
			ID:          pgDocID,
			ClerkUserID: userID,
		})
		if err != nil {
			_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_ = ws.WriteJSON(map[string]interface{}{"error": "document not found"})
			return true, nil
		}

		pages, pageErr := h.services.DocumentRepo.GetDocumentPages(ctx, pgDocID)
		completed := 0
		failedPages := 0
		if pageErr == nil {
			for _, p := range pages {
				if p.Status == "completed" {
					completed++
				} else if p.Status == "failed" {
					failedPages++
				}
			}
		}

		pagesTotal := 0
		if doc.PageCount.Valid {
			pagesTotal = int(doc.PageCount.Int32)
		} else {
			pagesTotal = len(pages)
		}

		newLogs, logErr := h.services.DocumentRepo.GetDocumentLogs(ctx, repository.GetDocumentLogsParams{
			DocumentID: pgDocID,
			AfterID:    lastLogID,
		})
		if logErr == nil && len(newLogs) > 0 {
			lastLogID = newLogs[len(newLogs)-1].ID
		} else {
			newLogs = nil
		}

		msg := map[string]interface{}{
			"status":          doc.Status,
			"pages_total":     pagesTotal,
			"pages_completed": completed,
			"pages_failed":    failedPages,
			"template":        doc.Template,
		}
		if len(newLogs) > 0 {
			msg["logs"] = newLogs
		}
		if doc.Error.Valid && doc.Error.String != "" {
			msg["error"] = doc.Error.String
		}

		_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if err := ws.WriteJSON(msg); err != nil {
			return true, err
		}

		if doc.Status == "completed" || doc.Status == "failed" {
			return true, nil
		}
		return false, nil
	}

	// Send immediate snapshot on connect
	if done, _ := sendSnapshot(); done {
		return nil
	}

	pollTicker := time.NewTicker(1 * time.Second)
	defer pollTicker.Stop()

	pingTicker := time.NewTicker(25 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-clientDone:
			return nil
		case <-pingTicker.C:
			_ = ws.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				return nil
			}
		case <-pollTicker.C:
			if done, _ := sendSnapshot(); done {
				return nil
			}
		}
	}
}

func (h *DocumentHandler) LocalUpload(c echo.Context) error {
	if h.services.Storage == nil || !h.services.Storage.IsLocal() {
		return errs.NewForbiddenError("local upload endpoint is disabled", false)
	}

	objectKey := c.QueryParam("key")
	expiresStr := c.QueryParam("expires")
	sig := c.QueryParam("sig")

	expiresUnix, err := strconv.ParseInt(expiresStr, 10, 64)
	if err != nil || objectKey == "" || sig == "" {
		return errs.NewForbiddenError("missing or invalid upload signature parameters", false)
	}

	if err := h.services.Storage.VerifyLocalUploadSignature(objectKey, expiresUnix, sig); err != nil {
		return errs.NewForbiddenError(err.Error(), false)
	}

	maxBytes := h.maxUploadBytes()
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxBytes)

	bodyBytes, err := io.ReadAll(c.Request().Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errs.NewHTTPError(http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE",
				fmt.Sprintf("uploaded file exceeds maximum size of %d MB", maxBytes/(1024*1024)))
		}
		return errs.NewBadRequestError("failed to read upload payload", false, nil, nil, nil)
	}

	if len(bodyBytes) == 0 {
		return errs.NewBadRequestError("uploaded file is empty", false, nil, nil, nil)
	}

	if err := h.services.Storage.Upload(c.Request().Context(), objectKey, bodyBytes); err != nil {
		h.server.Logger.Error().Err(err).Msg("failed to upload local file")
		return errs.NewInternalServerError()
	}

	return c.NoContent(http.StatusOK)
}
