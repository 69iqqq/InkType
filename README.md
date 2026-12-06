# InkType

Convert handwritten PDFs into typeset PDFs and Markdown.

InkType renders uploaded PDFs into page images, extracts text, equations, tables, and diagrams with Gemini Vision + optional Tesseract OCR, and compiles the output locally with **Typst** (`book`, `academic`, `minimal`, and `modern` templates).

## Demo

[Watch Demo (`demo/INK_TYPE!.mp4`)](./demo/INK_TYPE!.mp4)

> Note: InkType was deployed earlier, though the hosted instance expires over time. The Typst compiler, MuPDF renderer, and Tesseract OCR all run locally on the worker, so running locally is the easiest way to try it.

## Stack

- **Backend (`backend/`)**: Go, Echo v4, PostgreSQL (`pgx` + `sqlc` + `FOR UPDATE SKIP LOCKED` job queue), MuPDF (`go-fitz`), Gemini Vision SDK, Typst CLI, Cloudflare R2 / local disk storage, WebSockets
- **Client (`client/`)**: Next.js 16, React 19, Tailwind CSS v4, Clerk Auth, Framer Motion

## Quick Start

### Prerequisites
- Go 1.24+, Node.js 20+, PostgreSQL (or Neon)
- [Typst CLI](https://github.com/typst/typst) on `PATH` (Tesseract OCR is optional)

### 1. Environment
```bash
cp backend/.env.sample backend/.env
cp client/.env.example client/.env.local
```
Fill in your PostgreSQL/Neon credentials, Clerk keys, and `GEMINI_API_KEY`. Storage defaults to signed local disk (`INKTYPE_STORAGE__R2_ACCOUNT_ID="local"`), or can point to Cloudflare R2.

### 2. Run

Start the API, worker, and Next.js frontend together with one command:
```bash
node dev.mjs
# or on Windows: .\dev.cmd
```

Or run each service separately:
```bash
# Terminal 1: API server (runs DB migrations on startup)
cd backend && go run ./cmd/api

# Terminal 2: Background worker
cd backend && go run ./cmd/worker

# Terminal 3: Frontend (http://localhost:3000)
cd client && npm install && npm run dev
```
