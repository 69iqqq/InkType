package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"inktype-backend/internal/documentir"
)

// IsSufficientlyComplete verifies that an AI polish pass did not silently drop content,
// equations, or graph/diagram figures.
func IsSufficientlyComplete(original, polished []documentir.Block) bool {
	if len(original) == 0 {
		return true
	}
	if len(polished) == 0 {
		return false
	}

	origChars, origEqs, origVisuals := measureBlocks(original)
	polChars, polEqs, polVisuals := measureBlocks(polished)

	if polEqs < origEqs || polVisuals < origVisuals {
		return false
	}
	if origChars >= 40 && polChars < int(float64(origChars)*0.85) {
		return false
	}
	return true
}

func measureBlocks(blocks []documentir.Block) (chars int, equations int, visuals int) {
	for _, b := range blocks {
		if b.Type == documentir.TypeEquation {
			equations++
		}
		if b.Type == documentir.TypeGraph || b.Type == documentir.TypeDiagram {
			visuals++
		}
		chars += utf8.RuneCountInString(strings.TrimSpace(blockPlainText(b)))
	}
	return chars, equations, visuals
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
