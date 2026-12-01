package ocr

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
)

type TesseractOCRProvider struct {
	binaryPath string
	once       sync.Once
	available  bool
}

func NewTesseractOCRProvider() *TesseractOCRProvider {
	return &TesseractOCRProvider{}
}

// NewStubOCRProvider is kept as a backwards-compatible alias for NewTesseractOCRProvider.
func NewStubOCRProvider() *TesseractOCRProvider {
	return NewTesseractOCRProvider()
}

func (p *TesseractOCRProvider) checkAvailable() bool {
	p.once.Do(func() {
		path, err := exec.LookPath("tesseract")
		if err == nil && path != "" {
			p.binaryPath = path
			p.available = true
		}
	})
	return p.available
}

func (p *TesseractOCRProvider) ExtractText(ctx context.Context, image []byte) (OCRResult, error) {
	if len(image) == 0 {
		return OCRResult{}, nil
	}

	if !p.checkAvailable() {
		// Tesseract is optional when Gemini Vision is the primary multimodal extractor.
		return OCRResult{ExtractedText: ""}, nil
	}

	tempFile, err := os.CreateTemp("", "inktype-ocr-*.png")
	if err != nil {
		return OCRResult{}, fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tempFile.Name())

	if _, err := tempFile.Write(image); err != nil {
		_ = tempFile.Close()
		return OCRResult{}, fmt.Errorf("failed to write image to temp file: %w", err)
	}
	if err := tempFile.Close(); err != nil {
		return OCRResult{}, fmt.Errorf("failed to close temp file: %w", err)
	}

	cmd := exec.CommandContext(ctx, p.binaryPath, tempFile.Name(), "stdout", "-l", "eng", "--psm", "3")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return OCRResult{}, fmt.Errorf("tesseract failed: %w (stderr: %s)", err, strings.TrimSpace(stderr.String()))
	}

	return OCRResult{
		ExtractedText: strings.TrimSpace(stdout.String()),
	}, nil
}
