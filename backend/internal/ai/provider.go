package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"inktype-backend/internal/documentir"

	"google.golang.org/genai"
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

const visionSystemPrompt = `You are a precision academic document transcription and typesetting specialist.
Examine the provided page image carefully from top to bottom, left to right (including margins, side notes, headers, footnotes, equations, boxed answers, tables, and diagrams).

CRITICAL COMPLETENESS RULE:
- Transcribe 100% of EVERY visible word, line, equation, derivation step, bullet point, sub-bullet, label, margin annotation, and table cell on this page.
- NEVER summarize, skip, merge away, or omit ANY content — even repetitive steps or small annotations.

Return a JSON array of blocks in exact reading order. Each block MUST be a JSON object with:
- "id": short unique id like "p1-b1", "p1-b2"
- "type": one of "heading", "paragraph", "equation", "list", "callout", "table", "code", "quote", "diagram"
- "confidence": number between 0.0 and 1.0 (use < 0.8 when handwriting is genuinely ambiguous)
- "content":
  - "heading": {"text": "...", "level": 1 | 2 | 3}
  - "paragraph": {"text": "Faithful text using **bold** for emphasized/underlined terms, *italic* for side annotations, ` + "`code`" + ` for identifiers, and $inline LaTeX$ for inline math.", "boxed": false (set true if the handwritten text/final answer is enclosed in a box)}
  - "equation": {
      "text": "Exact LaTeX math expression without outer $$",
      "typst": "Equivalent VALID native Typst math expression without outer $ (e.g., use (a)/(b), sqrt(x), sum_(i=1)^n, integral_a^b, mat(1, 2; 3, 4), cases(x & \"if\" x > 0, 0 & \"otherwise\"), and &= with \\ for aligned multi-line derivations)",
      "boxed": false (set true if the equation or final answer is boxed/highlighted on the page)
    }
  - "list": {
      "ordered": false (true for numbered/lettered steps like 1., 2., 3.),
      "items": ["Top-level item with **bold** and $math$", "  Nested sub-item (indent with 2 leading spaces per nesting level)"],
      "text": "newline-separated items"
    }
  - "callout": {"kind": "definition|theorem|example|note|summary", "title": "Short label", "text": "Complete body text with **bold** and $inline math$"}
  - "table": {"headers": ["Col A", "Col B"], "rows": [["r1c1", "r1c2"]], "text": "fallback"}
  - "code": {"text": "exact code", "language": "python|go|c|java|sql|text|..."}
  - "quote": {"text": "..."}
  - "diagram": {"title": "Diagram / Flowchart title", "steps": ["Node 1", "Node 2", "Node 3"], "text": "Faithful structured description of the diagram, labels, and relationships"}

Rules:
1. Preserve EVERY derivation step in multi-line equations (do not jump from first line to final answer).
2. Preserve bold/underlined headings and terms using **bold**, and keep exact nested list levels using 2-space indentation.
3. For boxed formulas or final answers, ALWAYS set "boxed": true.
4. For margin notes, definitions, theorems, examples, or "Important/Remember" boxes, use "callout".
5. Fix obvious OCR glitches using the page image as ground truth. If the page is blank, return [].
6. Return ONLY valid JSON (an array of blocks). No markdown fences, no commentary.`

const bookPagePolishPrompt = `You are a meticulous academic book copy-editor polishing ONE page of transcribed handwritten notes for a published textbook edition.

STRICT ZERO-OMISSION CONTRACT:
1. You MUST preserve 100% of the factual content, EVERY equation (both "text" and "typst" fields), EVERY derivation step, EVERY example, EVERY list item, EVERY table row, and EVERY technical detail from the input blocks.
2. NEVER delete, summarize, or skip blocks. Output length should be EQUAL TO OR SLIGHTLY LONGER than the input (never shorter!).
3. What you SHOULD improve:
   - Expand rough handwritten shorthand (e.g., "w/" -> "with", "b/c" -> "because", "eg." -> "for example", "defn" -> "Definition", fragmented arrow notes -> clear grammatical textbook sentences).
   - Emphasize key terms with **bold** and preserve all $inline math$ and native "typst" math expressions cleanly.
   - Elevate formal definitions, theorems, laws, worked examples, or important notes into "callout" blocks (kind: "definition"|"theorem"|"example"|"note").
   - Clean up heading levels (1 = Chapter/Major Topic, 2 = Section, 3 = Subsection) so the hierarchy reads like a real book.
   - Preserve "boxed": true on boxed answers/equations and preserve low "confidence" (< 0.8) where handwriting was uncertain.

Return ONLY a valid JSON array of the polished DocumentIR blocks (same schema as input).`

const bookMetaPrompt = `You are a book editor creating ONLY the front-matter metadata and a concise closing "Key Takeaways" summary for a textbook edition compiled from a user's notes.

Given the document's filename and an outline of its content, return a JSON object:
{
  "title": "Clean, publication-grade book/chapter title derived strictly from the notes",
  "subtitle": "Concise academic subtitle (e.g., Comprehensive Notes & Derivations)",
  "takeaways": ["3 to 5 concise, high-value key takeaways grounded strictly in the provided content"]
}
Return ONLY valid JSON.`

const typstRepairPrompt = `You are a Typst typesetting compiler expert.
The following Typst (.typ) source file failed to compile with the compiler error shown below.
Fix ONLY the syntax error(s) so the document compiles cleanly with Typst 0.12+, while preserving 100% of the document content, structure, and styling.
Return ONLY the complete fixed Typst source code — no markdown fences, no explanations.`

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

// StructureAsBook polishes the document into a book structure PAGE-BY-PAGE with a strict
// completeness guard so NO content or equations are ever dropped, plus adds book metadata
// (title, subtitle, key takeaways).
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

		// Polish each page individually so output token limits are never hit and nothing is truncated.
		pageJSON, err := json.Marshal(page.Blocks)
		if err == nil {
			parts := []*genai.Part{
				genai.NewPartFromText(bookPagePolishPrompt),
				genai.NewPartFromText(fmt.Sprintf("Document: %s | Page %d of %d\n\nInput Blocks JSON:\n%s", sourceTitle, page.PageNumber, len(doc.Pages), string(pageJSON))),
			}
			if respText, genErr := p.generateWithFallback(ctx, parts, 0.15, "application/json"); genErr == nil {
				if candidateBlocks, parseErr := ParseVisionBlocks(respText, page.PageNumber); parseErr == nil {
					// Zero-loss completeness check: accept polished blocks ONLY if they preserve
					// all equations and >= 85% of the original text volume.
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

		// Collect compact outline for book front-matter metadata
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

// FixTypstSource asks Gemini to repair a Typst compilation error cleanly.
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

// IsSufficientlyComplete verifies that an AI polish pass did not silently drop content or equations.
func IsSufficientlyComplete(original, polished []documentir.Block) bool {
	if len(original) == 0 {
		return true
	}
	if len(polished) == 0 {
		return false
	}

	origChars, origEqs := measureBlocks(original)
	polChars, polEqs := measureBlocks(polished)

	// Never allow dropping equations
	if polEqs < origEqs {
		return false
	}
	// Preserve at least 85% of original character content (ignoring tiny whitespace differences)
	if origChars >= 40 && polChars < int(float64(origChars)*0.85) {
		return false
	}
	return true
}

func measureBlocks(blocks []documentir.Block) (chars int, equations int) {
	for _, b := range blocks {
		if b.Type == documentir.TypeEquation {
			equations++
		}
		chars += utf8.RuneCountInString(strings.TrimSpace(blockPlainText(b)))
	}
	return chars, equations
}

func blockPlainText(b documentir.Block) string {
	if b.Content == nil {
		return ""
	}
	var sb strings.Builder
	if title, ok := b.Content["title"].(string); ok && title != "" {
		sb.WriteString(title)
		sb.WriteByte(' ')
	}
	if text, ok := b.Content["text"].(string); ok && text != "" {
		sb.WriteString(text)
	}
	if items, ok := b.Content["items"].([]interface{}); ok {
		for _, it := range items {
			sb.WriteByte(' ')
			sb.WriteString(fmt.Sprint(it))
		}
	}
	if steps, ok := b.Content["steps"].([]interface{}); ok {
		for _, st := range steps {
			sb.WriteByte(' ')
			sb.WriteString(fmt.Sprint(st))
		}
	}
	if headers, ok := b.Content["headers"].([]interface{}); ok {
		for _, h := range headers {
			sb.WriteByte(' ')
			sb.WriteString(fmt.Sprint(h))
		}
	}
	if rows, ok := b.Content["rows"].([]interface{}); ok {
		for _, r := range rows {
			if rowSlice, ok := r.([]interface{}); ok {
				for _, cell := range rowSlice {
					sb.WriteByte(' ')
					sb.WriteString(fmt.Sprint(cell))
				}
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "..."
}

func cleanFallbackTitle(filename string) string {
	name := strings.TrimSpace(filename)
	name = strings.TrimSuffix(name, ".pdf")
	name = strings.TrimSuffix(name, ".PDF")
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")
	if name == "" {
		return "Structured Notes"
	}
	return name
}

func isRetryableAIError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "429") ||
		strings.Contains(msg, "503") ||
		strings.Contains(msg, "500") ||
		strings.Contains(msg, "resource_exhausted") ||
		strings.Contains(msg, "unavailable") ||
		strings.Contains(msg, "deadline")
}

// ParseBookDocument parses a structured book JSON payload (kept for compatibility and testing).
func ParseBookDocument(raw string, fallbackTitle string) (*documentir.Document, error) {
	cleaned := extractJSONPayload(raw)
	if cleaned == "" {
		return nil, errors.New("empty book editor response")
	}

	var payload struct {
		Title    string             `json:"title"`
		Subtitle string             `json:"subtitle"`
		Blocks   []documentir.Block `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(cleaned), &payload); err != nil {
		return nil, fmt.Errorf("failed to parse book JSON: %w", err)
	}
	if len(payload.Blocks) == 0 {
		return nil, errors.New("book editor returned empty blocks")
	}

	title := strings.TrimSpace(payload.Title)
	if title == "" {
		title = cleanFallbackTitle(fallbackTitle)
	}

	return &documentir.Document{
		Title:    title,
		Subtitle: strings.TrimSpace(payload.Subtitle),
		Pages: []documentir.Page{
			{
				PageNumber: 1,
				Blocks:     normalizeBlocks(payload.Blocks, 1),
			},
		},
	}, nil
}

// ParseVisionBlocks extracts and normalizes DocumentIR blocks from raw LLM JSON output.
func ParseVisionBlocks(raw string, pageNumber int) ([]documentir.Block, error) {
	cleaned := extractJSONPayload(raw)
	if cleaned == "" {
		return nil, errors.New("empty model response")
	}

	var blocks []documentir.Block
	if err := json.Unmarshal([]byte(cleaned), &blocks); err != nil {
		var wrapped struct {
			Blocks []documentir.Block `json:"blocks"`
		}
		if wrapErr := json.Unmarshal([]byte(cleaned), &wrapped); wrapErr != nil {
			return nil, fmt.Errorf("invalid JSON array: %w", err)
		}
		blocks = wrapped.Blocks
	}

	if blocks == nil {
		blocks = []documentir.Block{}
	}

	return normalizeBlocks(blocks, pageNumber), nil
}

func extractJSONPayload(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if newlineIdx := strings.Index(s, "\n"); newlineIdx != -1 {
			s = s[newlineIdx+1:]
		} else {
			s = strings.TrimPrefix(s, "```json")
			s = strings.TrimPrefix(s, "```")
		}
		if endIdx := strings.LastIndex(s, "```"); endIdx != -1 {
			s = s[:endIdx]
		}
		s = strings.TrimSpace(s)
	}

	if !strings.HasPrefix(s, "[") && !strings.HasPrefix(s, "{") {
		arrStart := strings.Index(s, "[")
		objStart := strings.Index(s, "{")
		if arrStart != -1 && (objStart == -1 || arrStart < objStart) {
			if arrEnd := strings.LastIndex(s, "]"); arrEnd > arrStart {
				s = s[arrStart : arrEnd+1]
			}
		} else if objStart != -1 {
			if objEnd := strings.LastIndex(s, "}"); objEnd > objStart {
				s = s[objStart : objEnd+1]
			}
		}
	}

	return strings.TrimSpace(s)
}

func normalizeBlocks(blocks []documentir.Block, pageNumber int) []documentir.Block {
	validTypes := map[documentir.BlockType]bool{
		documentir.TypeHeading:   true,
		documentir.TypeParagraph: true,
		documentir.TypeEquation:  true,
		documentir.TypeList:      true,
		documentir.TypeTable:     true,
		documentir.TypeImage:     true,
		documentir.TypeDiagram:   true,
		documentir.TypeGraph:     true,
		documentir.TypeCode:      true,
		documentir.TypeQuote:     true,
		documentir.TypeCallout:   true,
		documentir.TypePageBreak: true,
	}

	normalized := make([]documentir.Block, 0, len(blocks))
	for i, b := range blocks {
		if b.ID == "" {
			b.ID = fmt.Sprintf("p%d-b%d", pageNumber, i+1)
		}

		lowerType := strings.ToLower(strings.TrimSpace(string(b.Type)))
		if b.Content == nil {
			b.Content = map[string]interface{}{}
		}
		switch lowerType {
		case "h1":
			b.Type = documentir.TypeHeading
			b.Content["level"] = float64(1)
		case "h2":
			b.Type = documentir.TypeHeading
			b.Content["level"] = float64(2)
		case "h3":
			b.Type = documentir.TypeHeading
			b.Content["level"] = float64(3)
		case "definition", "theorem", "example", "note", "summary":
			b.Type = documentir.TypeCallout
			if _, hasKind := b.Content["kind"]; !hasKind {
				b.Content["kind"] = lowerType
			}
		default:
			bt := documentir.BlockType(lowerType)
			if !validTypes[bt] {
				bt = documentir.TypeParagraph
			}
			b.Type = bt
		}

		if b.Confidence <= 0 {
			b.Confidence = 0.9
		} else if b.Confidence > 1.0 {
			b.Confidence = 1.0
		}

		normalized = append(normalized, b)
	}
	return normalized
}
