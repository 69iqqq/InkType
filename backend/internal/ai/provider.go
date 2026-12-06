package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genai"

	"inktype-backend/internal/documentir"
)

type GenAIConfig struct {
	APIKey  string
	Models  []string
	Timeout time.Duration
}

type GenAIVisionProvider struct {
	client  *genai.Client
	models  []string
	timeout time.Duration
}

func NewGenAIVisionProvider(ctx context.Context) (*GenAIVisionProvider, error) {
	return NewGenAIVisionProviderWithConfig(ctx, GenAIConfig{})
}

func NewGenAIVisionProviderWithConfig(ctx context.Context, cfg GenAIConfig) (*GenAIVisionProvider, error) {
	clientCfg := &genai.ClientConfig{}
	if cfg.APIKey != "" {
		clientCfg.APIKey = cfg.APIKey
		clientCfg.Backend = genai.BackendGeminiAPI
	}

	client, err := genai.NewClient(ctx, clientCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Gemini client: %w", err)
	}

	models := cfg.Models
	if len(models) == 0 {
		models = []string{
			"gemini-2.5-flash",
			"gemini-3.5-flash-lite",
			"gemini-flash-lite-latest",
			"gemini-3.5-flash",
		}
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 90 * time.Second
	}

	return &GenAIVisionProvider{
		client:  client,
		models:  models,
		timeout: timeout,
	}, nil
}

func (p *GenAIVisionProvider) generateWithFallback(ctx context.Context, parts []*genai.Part, temp float32, mimeType string) (string, error) {
	genCfg := &genai.GenerateContentConfig{
		Temperature:     &temp,
		MaxOutputTokens: 16384,
	}
	if mimeType != "" {
		genCfg.ResponseMIMEType = mimeType
	}

	var resp *genai.GenerateContentResponse
	var lastErr error

	for _, modelName := range p.models {
		for attempt := 0; attempt < 2; attempt++ {
			callCtx, cancel := context.WithTimeout(ctx, p.timeout)
			resp, lastErr = p.client.Models.GenerateContent(callCtx, modelName, []*genai.Content{
				{Role: "user", Parts: parts},
			}, genCfg)
			cancel()

			if lastErr == nil && resp != nil && len(resp.Candidates) > 0 {
				break
			}

			if ctx.Err() != nil {
				return "", ctx.Err()
			}

			if attempt == 0 && isRetryableAIError(lastErr) {
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(1500 * time.Millisecond):
				}
				continue
			}
			break
		}

		if lastErr == nil && resp != nil && len(resp.Candidates) > 0 {
			break
		}
	}

	if lastErr != nil {
		return "", fmt.Errorf("gemini API error: %w", lastErr)
	}
	if resp == nil || len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
		return "", errors.New("gemini returned no candidates")
	}

	var respBuilder strings.Builder
	for _, part := range resp.Candidates[0].Content.Parts {
		if part.Text != "" {
			respBuilder.WriteString(part.Text)
		}
	}
	return respBuilder.String(), nil
}

func (p *GenAIVisionProvider) AnalyzePage(ctx context.Context, req PageAnalysisRequest) (PageAnalysisResult, error) {
	ocrText := ""
	if req.OCRResult != nil {
		ocrText = strings.TrimSpace(req.OCRResult.ExtractedText)
	}
	embeddedText := strings.TrimSpace(req.EmbeddedText)

	var parts []*genai.Part
	parts = append(parts, genai.NewPartFromText(fmt.Sprintf("%s\n\nPage Number: %d", visionSystemPrompt, req.PageNumber)))

	if embeddedText != "" {
		parts = append(parts, genai.NewPartFromText("Embedded PDF Text Hint (verify visually against the image):\n"+embeddedText))
	}
	if ocrText != "" {
		parts = append(parts, genai.NewPartFromText("Tesseract OCR Hint (may contain handwriting errors; trust the image):\n"+ocrText))
	}
	if len(req.ImageBytes) > 0 {
		parts = append(parts, genai.NewPartFromBytes(req.ImageBytes, "image/png"))
	}

	respText, err := p.generateWithFallback(ctx, parts, 0.1, "application/json")
	if err != nil {
		return PageAnalysisResult{}, err
	}

	blocks, err := ParseVisionBlocks(respText, req.PageNumber)
	if err != nil {
		return PageAnalysisResult{}, fmt.Errorf("failed to parse vision blocks: %w", err)
	}

	return PageAnalysisResult{
		Page: documentir.Page{
			PageNumber: req.PageNumber,
			Blocks:     blocks,
		},
		Raw: respText,
	}, nil
}

func (p *GenAIVisionProvider) StructureAsBook(ctx context.Context, doc *documentir.Document, sourceTitle string) (*documentir.Document, error) {
	if doc == nil || len(doc.Pages) == 0 {
		return doc, nil
	}

	polishedPages := make([]documentir.Page, 0, len(doc.Pages))
	var outlineSummary strings.Builder

	for _, page := range doc.Pages {
		if len(page.Blocks) == 0 {
			continue
		}

		finalBlocks := page.Blocks
		pageJSON, err := json.Marshal(page.Blocks)
		if err == nil {
			parts := []*genai.Part{
				genai.NewPartFromText(bookPagePolishPrompt),
				genai.NewPartFromText(fmt.Sprintf("Document: %s | Page %d of %d\n\nInput Blocks JSON:\n%s", sourceTitle, page.PageNumber, len(doc.Pages), string(pageJSON))),
			}
			if respText, genErr := p.generateWithFallback(ctx, parts, 0.15, "application/json"); genErr == nil {
				if candidateBlocks, parseErr := ParseVisionBlocks(respText, page.PageNumber); parseErr == nil {
					if IsSufficientlyComplete(page.Blocks, candidateBlocks) {
						finalBlocks = candidateBlocks
					}
				}
			}
		}

		polishedPages = append(polishedPages, documentir.Page{
			PageNumber: page.PageNumber,
			Blocks:     finalBlocks,
		})

		fmt.Fprintf(&outlineSummary, "Page %d:\n", page.PageNumber)
		for _, b := range finalBlocks {
			txt := blockPlainText(b)
			if b.Type == documentir.TypeHeading || b.Type == documentir.TypeCallout {
				fmt.Fprintf(&outlineSummary, "- [%s] %s\n", b.Type, truncateRunes(txt, 140))
			} else if len(txt) > 0 && outlineSummary.Len() < 6000 {
				fmt.Fprintf(&outlineSummary, "  %s\n", truncateRunes(txt, 100))
			}
		}
	}

	if len(polishedPages) == 0 {
		return doc, nil
	}

	// Generate Book Title, Subtitle & optional closing Key Takeaways without touching body blocks.
	result := &documentir.Document{
		Title:    cleanFallbackTitle(sourceTitle),
		Subtitle: "Structured & Typeset Edition",
		Pages:    polishedPages,
	}

	metaParts := []*genai.Part{
		genai.NewPartFromText(bookMetaPrompt),
		genai.NewPartFromText(fmt.Sprintf("Filename: %s\n\nDocument Outline:\n%s", sourceTitle, outlineSummary.String())),
	}
	if metaResp, err := p.generateWithFallback(ctx, metaParts, 0.2, "application/json"); err == nil {
		var meta struct {
			Title     string   `json:"title"`
			Subtitle  string   `json:"subtitle"`
			Takeaways []string `json:"takeaways"`
		}
		if json.Unmarshal([]byte(extractJSONPayload(metaResp)), &meta) == nil {
			if t := strings.TrimSpace(meta.Title); t != "" {
				result.Title = t
			}
			if s := strings.TrimSpace(meta.Subtitle); s != "" {
				result.Subtitle = s
			}
			if len(meta.Takeaways) > 0 {
				lines := make([]string, 0, len(meta.Takeaways))
				for _, item := range meta.Takeaways {
					if trimmed := strings.TrimSpace(item); trimmed != "" {
						lines = append(lines, "• "+trimmed)
					}
				}
				if len(lines) > 0 {
					lastIdx := len(result.Pages) - 1
					result.Pages[lastIdx].Blocks = append(result.Pages[lastIdx].Blocks, documentir.Block{
						ID:         fmt.Sprintf("book-summary-%d", len(result.Pages)),
						Type:       documentir.TypeCallout,
						Confidence: 1.0,
						Content: map[string]interface{}{
							"kind":  "summary",
							"title": "Key Takeaways",
							"text":  strings.Join(lines, "\n"),
						},
					})
				}
			}
		}
	}

	return result, nil
}

func (p *GenAIVisionProvider) FixTypstSource(ctx context.Context, brokenSource string, compilerOutput string) (string, error) {
	parts := []*genai.Part{
		genai.NewPartFromText(typstRepairPrompt),
		genai.NewPartFromText("Compiler Error:\n" + compilerOutput),
		genai.NewPartFromText("Broken Typst Source:\n" + brokenSource),
	}

	respText, err := p.generateWithFallback(ctx, parts, 0.0, "text/plain")
	if err != nil {
		return "", err
	}

	fixed := strings.TrimSpace(respText)
	if strings.HasPrefix(fixed, "```") {
		if nl := strings.Index(fixed, "\n"); nl != -1 {
			fixed = fixed[nl+1:]
		}
		if end := strings.LastIndex(fixed, "```"); end != -1 {
			fixed = fixed[:end]
		}
		fixed = strings.TrimSpace(fixed)
	}
	if fixed == "" {
		return "", errors.New("empty Typst repair response")
	}
	return fixed, nil
}
