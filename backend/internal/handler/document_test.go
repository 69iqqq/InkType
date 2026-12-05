package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog"

	"inktype-backend/internal/config"
	"inktype-backend/internal/errs"
	"inktype-backend/internal/middleware"
	"inktype-backend/internal/repository"
	"inktype-backend/internal/server"
	"inktype-backend/internal/service"
	"inktype-backend/internal/storage"
)

type mockQuerier struct {
	docs        map[uuid.UUID]repository.Document
	pages       map[uuid.UUID][]repository.DocumentPage
	enqueuedJob []string
}

func newMockQuerier() *mockQuerier {
	return &mockQuerier{
		docs:  make(map[uuid.UUID]repository.Document),
		pages: make(map[uuid.UUID][]repository.DocumentPage),
	}
}

func (m *mockQuerier) AppendDocumentLog(ctx context.Context, arg repository.AppendDocumentLogParams) error {
	return nil
}
func (m *mockQuerier) GetDocumentLogs(ctx context.Context, arg repository.GetDocumentLogsParams) ([]repository.DocumentLog, error) {
	return []repository.DocumentLog{}, nil
}
func (m *mockQuerier) ClaimJob(ctx context.Context, leaseSeconds int32) (repository.Job, error) {
	return repository.Job{}, pgx.ErrNoRows
}
func (m *mockQuerier) CompleteDocument(ctx context.Context, arg repository.CompleteDocumentParams) error {
	return nil
}
func (m *mockQuerier) CompleteJob(ctx context.Context, id pgtype.UUID) error { return nil }
func (m *mockQuerier) CountUnfinishedPages(ctx context.Context, documentID pgtype.UUID) (int32, error) {
	return 0, nil
}
func (m *mockQuerier) CreateDocument(ctx context.Context, arg repository.CreateDocumentParams) (repository.Document, error) {
	id := uuid.New()
	doc := repository.Document{
		ID:               pgtype.UUID{Bytes: id, Valid: true},
		ClerkUserID:      arg.ClerkUserID,
		OriginalFilename: arg.OriginalFilename,
		InputObjectKey:   arg.InputObjectKey,
		Status:           "uploaded",
		Template:         arg.Template,
		FileSize:         arg.FileSize,
	}
	m.docs[id] = doc
	return doc, nil
}
func (m *mockQuerier) CreateDocumentPage(ctx context.Context, arg repository.CreateDocumentPageParams) (repository.DocumentPage, error) {
	return repository.DocumentPage{}, nil
}
func (m *mockQuerier) DeleteDocument(ctx context.Context, arg repository.DeleteDocumentParams) error {
	id := uuid.UUID(arg.ID.Bytes)
	delete(m.docs, id)
	return nil
}
func (m *mockQuerier) DeleteDocumentPages(ctx context.Context, documentID pgtype.UUID) error {
	delete(m.pages, uuid.UUID(documentID.Bytes))
	return nil
}
func (m *mockQuerier) EnqueueJob(ctx context.Context, arg repository.EnqueueJobParams) (repository.EnqueueJobRow, error) {
	m.enqueuedJob = append(m.enqueuedJob, arg.Type)
	return repository.EnqueueJobRow{Type: arg.Type, Status: "pending"}, nil
}
func (m *mockQuerier) EnqueueUniqueDocumentJob(ctx context.Context, arg repository.EnqueueUniqueDocumentJobParams) error {
	m.enqueuedJob = append(m.enqueuedJob, arg.Type)
	return nil
}
func (m *mockQuerier) ExtendJobLease(ctx context.Context, arg repository.ExtendJobLeaseParams) error {
	return nil
}
func (m *mockQuerier) FailDocument(ctx context.Context, arg repository.FailDocumentParams) error {
	return nil
}
func (m *mockQuerier) FailJob(ctx context.Context, arg repository.FailJobParams) error { return nil }
func (m *mockQuerier) GetDocument(ctx context.Context, arg repository.GetDocumentParams) (repository.Document, error) {
	id := uuid.UUID(arg.ID.Bytes)
	doc, ok := m.docs[id]
	if !ok || doc.ClerkUserID != arg.ClerkUserID {
		return repository.Document{}, pgx.ErrNoRows
	}
	return doc, nil
}
func (m *mockQuerier) GetDocumentByID(ctx context.Context, id pgtype.UUID) (repository.Document, error) {
	doc, ok := m.docs[uuid.UUID(id.Bytes)]
	if !ok {
		return repository.Document{}, pgx.ErrNoRows
	}
	return doc, nil
}
func (m *mockQuerier) GetDocumentPage(ctx context.Context, id pgtype.UUID) (repository.DocumentPage, error) {
	return repository.DocumentPage{}, pgx.ErrNoRows
}
func (m *mockQuerier) GetDocumentPageByNumber(ctx context.Context, arg repository.GetDocumentPageByNumberParams) (repository.DocumentPage, error) {
	for _, p := range m.pages[uuid.UUID(arg.DocumentID.Bytes)] {
		if p.PageNumber == arg.PageNumber {
			return p, nil
		}
	}
	return repository.DocumentPage{}, pgx.ErrNoRows
}
func (m *mockQuerier) GetDocumentPages(ctx context.Context, documentID pgtype.UUID) ([]repository.DocumentPage, error) {
	return m.pages[uuid.UUID(documentID.Bytes)], nil
}
func (m *mockQuerier) GetPendingDocumentPages(ctx context.Context, documentID pgtype.UUID) ([]repository.DocumentPage, error) {
	return nil, nil
}
func (m *mockQuerier) ListDocuments(ctx context.Context, arg repository.ListDocumentsParams) ([]repository.Document, error) {
	out := make([]repository.Document, 0)
	for _, d := range m.docs {
		if d.ClerkUserID == arg.ClerkUserID {
			out = append(out, d)
		}
	}
	return out, nil
}
func (m *mockQuerier) ResetDocumentForRetry(ctx context.Context, arg repository.ResetDocumentForRetryParams) error {
	id := uuid.UUID(arg.ID.Bytes)
	if doc, ok := m.docs[id]; ok {
		doc.Status = "processing"
		m.docs[id] = doc
	}
	return nil
}
func (m *mockQuerier) ResetJobForRetry(ctx context.Context, arg repository.ResetJobForRetryParams) error {
	return nil
}
func (m *mockQuerier) UpdateDocumentPageExtractedJSON(ctx context.Context, arg repository.UpdateDocumentPageExtractedJSONParams) error {
	return nil
}
func (m *mockQuerier) UpdateDocumentPageStatus(ctx context.Context, arg repository.UpdateDocumentPageStatusParams) error {
	return nil
}
func (m *mockQuerier) UpdateDocumentStatus(ctx context.Context, arg repository.UpdateDocumentStatusParams) error {
	return nil
}
func (m *mockQuerier) UpdateDocumentTemplate(ctx context.Context, arg repository.UpdateDocumentTemplateParams) error {
	id := uuid.UUID(arg.ID.Bytes)
	if doc, ok := m.docs[id]; ok {
		doc.Template = arg.Template
		m.docs[id] = doc
	}
	return nil
}

func TestSanitizePDFFilename(t *testing.T) {
	got, err := SanitizePDFFilename(`../../evil/my notes (1).pdf`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "my notes (1).pdf" {
		t.Fatalf("got %q, want %q", got, "my notes (1).pdf")
	}

	if _, err := SanitizePDFFilename("script.exe"); err == nil {
		t.Fatal("expected non-pdf file to be rejected")
	}
	if _, err := SanitizePDFFilename(""); err == nil {
		t.Fatal("expected empty filename to be rejected")
	}
}

func TestDocumentHandlerFlow(t *testing.T) {
	e := echo.New()
	nopLogger := zerolog.Nop()
	store, err := storage.NewClientWithOptions(context.Background(), storage.Options{
		AccountID:     "local",
		LocalBaseDir:  t.TempDir(),
		PublicBaseURL: "http://localhost:8080",
		SigningSecret: "unit-test-secret",
	})
	if err != nil {
		t.Fatalf("failed to create local storage: %v", err)
	}

	repo := newMockQuerier()
	srv := &server.Server{
		Logger: &nopLogger,
		Config: &config.Config{
			Server: config.ServerConfig{
				MaxUploadSizeMB:    10,
				CORSAllowedOrigins: []string{"http://localhost:3000"},
			},
		},
	}
	h := NewDocumentHandler(srv, &service.Services{
		DocumentRepo: repo,
		Storage:      store,
	})

	// 1. Create document
	body := `{"filename":"lecture-01.pdf","template":"academic","file_size":1024}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/documents", bytes.NewBufferString(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.Set(middleware.UserIDKey, "user_abc")

	if err := h.Create(c); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}

	var createResp struct {
		Document  repository.Document `json:"document"`
		UploadURL string              `json:"upload_url"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("failed to decode create response: %v", err)
	}
	if createResp.Document.Template != "academic" {
		t.Fatalf("expected academic template, got %q", createResp.Document.Template)
	}

	// 2. LocalUpload with unsigned request should be forbidden
	badUploadReq := httptest.NewRequest(http.MethodPut, "/api/v1/local-upload?key=uploads/test.pdf", bytes.NewBufferString("%PDF-1.7"))
	badUploadRec := httptest.NewRecorder()
	if err := h.LocalUpload(e.NewContext(badUploadReq, badUploadRec)); err == nil {
		t.Fatal("expected unsigned local upload to fail")
	}

	// 3. LocalUpload with signed presigned URL should succeed
	u, _ := url.Parse(createResp.UploadURL)
	goodUploadReq := httptest.NewRequest(http.MethodPut, u.RequestURI(), bytes.NewBufferString("%PDF-1.7 test data"))
	goodUploadRec := httptest.NewRecorder()
	if err := h.LocalUpload(e.NewContext(goodUploadReq, goodUploadRec)); err != nil {
		t.Fatalf("signed LocalUpload failed: %v", err)
	}
	if goodUploadRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", goodUploadRec.Code)
	}

	// 4. Convert should succeed first time and conflict second time (idempotency)
	docIDStr := uuid.UUID(createResp.Document.ID.Bytes).String()
	convReq := httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+docIDStr+"/convert", nil)
	convRec := httptest.NewRecorder()
	convCtx := e.NewContext(convReq, convRec)
	convCtx.SetParamNames("id")
	convCtx.SetParamValues(docIDStr)
	convCtx.Set(middleware.UserIDKey, "user_abc")

	if err := h.Convert(convCtx); err != nil {
		t.Fatalf("Convert failed: %v", err)
	}
	if convRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", convRec.Code)
	}

	// Second Convert while processing must return 409 Conflict
	convCtx2 := e.NewContext(httptest.NewRequest(http.MethodPost, "/api/v1/documents/"+docIDStr+"/convert", nil), httptest.NewRecorder())
	convCtx2.SetParamNames("id")
	convCtx2.SetParamValues(docIDStr)
	convCtx2.Set(middleware.UserIDKey, "user_abc")
	err = h.Convert(convCtx2)
	httpErr, ok := err.(*errs.HTTPError)
	if !ok || httpErr.Status != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on duplicate convert, got %v", err)
	}

	// 5. Check WS Origin validation
	okReq := httptest.NewRequest(http.MethodGet, "/api/v1/documents/"+docIDStr+"/ws", nil)
	okReq.Header.Set("Origin", "http://localhost:3000")
	if !h.checkWSOrigin(okReq) {
		t.Fatal("expected localhost:3000 origin to be allowed")
	}
	evilReq := httptest.NewRequest(http.MethodGet, "/api/v1/documents/"+docIDStr+"/ws", nil)
	evilReq.Header.Set("Origin", "https://evil.example.com")
	if h.checkWSOrigin(evilReq) {
		t.Fatal("expected evil origin to be rejected")
	}

	// 6. Delete document & wait briefly for async cleanup
	delRec := httptest.NewRecorder()
	delCtx := e.NewContext(httptest.NewRequest(http.MethodDelete, "/api/v1/documents/"+docIDStr, nil), delRec)
	delCtx.SetParamNames("id")
	delCtx.SetParamValues(docIDStr)
	delCtx.Set(middleware.UserIDKey, "user_abc")
	if err := h.Delete(delCtx); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", delRec.Code)
	}
	time.Sleep(50 * time.Millisecond)
	exists, _ := store.Exists(context.Background(), createResp.Document.InputObjectKey)
	if exists {
		t.Fatal("expected uploaded storage object to be deleted asynchronously")
	}
}
