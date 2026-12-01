package ai

import (
	"context"

	"inktype-backend/internal/documentir"
	"inktype-backend/internal/ocr"
)

type PageAnalysisRequest struct {
	ImageObjectKey string
	ImageBytes     []byte
	OCRResult      *ocr.OCRResult
	EmbeddedText   string
	PageNumber     int
}

type PageAnalysisResult struct {
	Page documentir.Page
	Raw  string
}

type VisionProvider interface {
	AnalyzePage(ctx context.Context, req PageAnalysisRequest) (PageAnalysisResult, error)
	StructureAsBook(ctx context.Context, doc *documentir.Document, sourceTitle string) (*documentir.Document, error)
	FixTypstSource(ctx context.Context, brokenSource string, compilerOutput string) (string, error)
}
