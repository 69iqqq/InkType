# InkType

Turn handwritten PDFs into cleanly typeset PDFs and Markdown.

InkType splits uploaded PDFs into high-resolution page scans, extracts text, equations, tables, and structure with Gemini Vision + optional Tesseract OCR, and compiles the result into a finished document using **Typst** (`Book`, `Academic`, `Minimal`, and `Modern` templates).

## Demo

[Watch Demo (`demo/INK_TYPE!.mp4`)](./demo/INK_TYPE!.mp4)

> **Deployment Note:** InkType was previously deployed, though the hosted instance expires over time. The **Typst compiler**, **MuPDF renderer**, and **Tesseract OCR** all run locally on the worker process  running the stack locally is the fastest and recommended way to try it.

## Stack

- **Backend (`backend/`)** — Go, Echo v4, PostgreSQL (`pgx` + `sqlc` + `FOR UPDATE SKIP LOCKED` job queue), MuPDF (`go-fitz`), Gemini Vision SDK, Typst CLI, Cloudflare R2 / signed local storage, WebSockets
- **Client (`client/`)** — Next.js 16, React 19, Tailwind CSS v4, Clerk Auth, Framer Motion

## Quick Start

### Prerequisites
- Go 1.24+, Node.js 20+, PostgreSQL (or Neon)
- [Typst CLI](https://github.com/typst/typst) installed on `PATH` (Tesseract OCR is optional)

### 1. Configure Environment
```bash
cp backend/.env.sample backend/.env
cp client/.env.example client/.env.local
```
Fill in your PostgreSQL/Neon credentials, Clerk keys, and `GEMINI_API_KEY`. Storage defaults to signed local disk (`INKTYPE_STORAGE__R2_ACCOUNT_ID="local"`), or point it to Cloudflare R2.

### 2. Run
```bash
# Terminal 1 — API server (runs DB migrations automatically on startup)
cd backend && go run ./cmd/api

# Terminal 2 — Background worker (MuPDF + OCR + Gemini Vision + Typst)
cd backend && go run ./cmd/worker

# Terminal 3 — Frontend (http://localhost:3000)
cd client && npm install && npm run dev
```
