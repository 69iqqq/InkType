package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"strings"

	"inktype-backend/internal/storage"

	"github.com/gen2brain/go-fitz"
)

const defaultRenderDPI = 200.0

// Session represents an opened local copy of a PDF so multiple operations
// (validation, page count, rendering, text extraction) avoid re-downloading from storage.
type Session interface {
	NumPages() int
	RenderPage(pageNumber int) ([]byte, error)
	ExtractText(pageNumber int) (string, error)
	Close() error
}

type Renderer interface {
	Open(ctx context.Context, documentPath string) (Session, error)
	GetPageCount(ctx context.Context, documentPath string) (int, error)
	RenderPage(ctx context.Context, documentPath string, pageNumber int) ([]byte, error)
	ValidatePDF(ctx context.Context, documentPath string) error
	ExtractText(ctx context.Context, documentPath string, pageNumber int) (string, error)
}

type SystemRenderer struct {
	storageClient *storage.Client
	renderDPI     float64
}

func NewSystemRenderer(storageClient *storage.Client) *SystemRenderer {
	return &SystemRenderer{
		storageClient: storageClient,
		renderDPI:     defaultRenderDPI,
	}
}

type fitzSession struct {
	doc       *fitz.Document
	tempPath  string
	renderDPI float64
}

func (s *fitzSession) NumPages() int {
	if s.doc == nil {
		return 0
	}
	return s.doc.NumPage()
}

func (s *fitzSession) RenderPage(pageNumber int) ([]byte, error) {
	if pageNumber < 1 || pageNumber > s.doc.NumPage() {
		return nil, fmt.Errorf("page number %d out of range (1..%d)", pageNumber, s.doc.NumPage())
	}

	dpi := s.renderDPI
	if dpi <= 0 {
		dpi = defaultRenderDPI
	}

	img, err := s.doc.ImageDPI(pageNumber-1, dpi)
	if err != nil {
		return nil, fmt.Errorf("failed to render page %d: %w", pageNumber, err)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("failed to encode PNG for page %d: %w", pageNumber, err)
	}

	return buf.Bytes(), nil
}

func (s *fitzSession) ExtractText(pageNumber int) (string, error) {
	if pageNumber < 1 || pageNumber > s.doc.NumPage() {
		return "", fmt.Errorf("page number %d out of range (1..%d)", pageNumber, s.doc.NumPage())
	}

	text, err := s.doc.Text(pageNumber - 1)
	if err != nil {
		return "", fmt.Errorf("failed to extract text for page %d: %w", pageNumber, err)
	}
	return strings.TrimSpace(text), nil
}

func (s *fitzSession) Close() error {
	var closeErr error
	if s.doc != nil {
		closeErr = s.doc.Close()
		s.doc = nil
	}
	if s.tempPath != "" {
		_ = os.Remove(s.tempPath)
		s.tempPath = ""
	}
	return closeErr
}

func (r *SystemRenderer) downloadToTemp(ctx context.Context, documentPath string) (string, error) {
	reader, err := r.storageClient.GetFile(ctx, documentPath)
	if err != nil {
		return "", fmt.Errorf("failed to get file from storage: %w", err)
	}
	defer reader.Close()

	tempFile, err := os.CreateTemp("", "inktype-pdf-*.pdf")
	if err != nil {
		return "", fmt.Errorf("failed to create temp file: %w", err)
	}
	tempPath := tempFile.Name()

	written, err := io.Copy(tempFile, reader)
	closeErr := tempFile.Close()
	if err != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("failed to download file: %w", err)
	}
	if closeErr != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("failed to close temp file: %w", closeErr)
	}
	if written < 5 {
		_ = os.Remove(tempPath)
		return "", errors.New("invalid PDF: file is empty or truncated")
	}

	// Verify PDF magic bytes (%PDF-)
	f, err := os.Open(tempPath)
	if err != nil {
		_ = os.Remove(tempPath)
		return "", fmt.Errorf("failed to inspect PDF header: %w", err)
	}
	header := make([]byte, 5)
	_, readErr := io.ReadFull(f, header)
	_ = f.Close()
	if readErr != nil || string(header) != "%PDF-" {
		_ = os.Remove(tempPath)
		return "", errors.New("invalid PDF: file does not have a valid %PDF- header")
	}

	return tempPath, nil
}

func (r *SystemRenderer) Open(ctx context.Context, documentPath string) (Session, error) {
	tempPath, err := r.downloadToTemp(ctx, documentPath)
	if err != nil {
		return nil, err
	}

	doc, err := fitz.New(tempPath)
	if err != nil {
		_ = os.Remove(tempPath)
		return nil, fmt.Errorf("invalid or corrupt PDF: %w", err)
	}

	if doc.NumPage() <= 0 {
		_ = doc.Close()
		_ = os.Remove(tempPath)
		return nil, errors.New("invalid PDF: document contains 0 pages")
	}

	return &fitzSession{
		doc:       doc,
		tempPath:  tempPath,
		renderDPI: r.renderDPI,
	}, nil
}

func (r *SystemRenderer) ValidatePDF(ctx context.Context, documentPath string) error {
	sess, err := r.Open(ctx, documentPath)
	if err != nil {
		return err
	}
	return sess.Close()
}

func (r *SystemRenderer) GetPageCount(ctx context.Context, documentPath string) (int, error) {
	sess, err := r.Open(ctx, documentPath)
	if err != nil {
		return 0, err
	}
	defer sess.Close()
	return sess.NumPages(), nil
}

func (r *SystemRenderer) RenderPage(ctx context.Context, documentPath string, pageNumber int) ([]byte, error) {
	sess, err := r.Open(ctx, documentPath)
	if err != nil {
		return nil, err
	}
	defer sess.Close()
	return sess.RenderPage(pageNumber)
}

func (r *SystemRenderer) ExtractText(ctx context.Context, documentPath string, pageNumber int) (string, error) {
	sess, err := r.Open(ctx, documentPath)
	if err != nil {
		return "", err
	}
	defer sess.Close()
	return sess.ExtractText(pageNumber)
}
