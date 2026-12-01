# InkType Backend

Go API server and background worker for PDF page extraction, Vision OCR, and Typst typesetting.

## Binaries

- `cmd/api` — Echo v4 REST + WebSocket API (auto-runs SQL migrations on startup)
- `cmd/worker` — PostgreSQL `FOR UPDATE SKIP LOCKED` worker pool (MuPDF, Tesseract, Gemini Vision, Typst)
- `cmd/migrate` — standalone migration runner

## Structure

- `internal/handler` — HTTP & WebSocket handlers
- `internal/worker` — job consumer, lease heartbeat, retry & reconciliation pipeline
- `internal/pdf` — MuPDF (`go-fitz`) page rendering & embedded text extraction
- `internal/ocr` — optional Tesseract CLI wrapper
- `internal/ai` — Gemini Vision extraction, page-by-page book polish & Typst repair
- `internal/render` — Typst (`book`, `academic`, `minimal`, `modern`) and Markdown renderers
- `internal/storage` — Cloudflare R2 / S3 client + HMAC-signed local disk fallback
- `internal/repository` — `sqlc` queries & models
- `internal/database` — `pgxpool` setup (PgBouncer-safe) & embedded `tern` migrations

## Commands

```bash
cp .env.sample .env
go run ./cmd/api
go run ./cmd/worker
go test ./...
```
