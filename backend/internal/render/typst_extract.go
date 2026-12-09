package render

import (
	"fmt"
	"strings"

	"inktype-backend/internal/documentir"
)

func extractTypstEquation(block documentir.Block) string {
	if block.Content != nil {
		if nativeTypst, ok := block.Content["typst"].(string); ok {
			trimmed := strings.TrimSpace(nativeTypst)
			trimmed = strings.TrimPrefix(trimmed, "$$")
			trimmed = strings.TrimSuffix(trimmed, "$$")
			trimmed = strings.TrimPrefix(trimmed, "$")
			trimmed = strings.TrimSuffix(trimmed, "$")
			trimmed = strings.ReplaceAll(trimmed, "\r\n", "\n")
			trimmed = strings.ReplaceAll(trimmed, "\n", " ")
			trimmed = strings.TrimSpace(trimmed)
			// Only use native typst directly if it doesn't contain raw LaTeX commands like \frac, \mathbb, \sum, etc.
			if trimmed != "" && !reStrayLatex.MatchString(trimmed) {
				return sanitizeTypstMathIdentifiers(escapeBareBracesInMath(trimmed))
			}
		}
	}
	return ConvertLatexToTypstMath(extractBlockText(block))
}

func isBoxedBlock(block documentir.Block) bool {
	if block.Content == nil {
		return false
	}
	if b, ok := block.Content["boxed"].(bool); ok {
		return b
	}
	return false
}

func isOrderedList(block documentir.Block) bool {
	if block.Content == nil {
		return false
	}
	if b, ok := block.Content["ordered"].(bool); ok {
		return b
	}
	return false
}

func extractBlockText(block documentir.Block) string {
	if block.Content == nil {
		return ""
	}
	if t, ok := block.Content["text"].(string); ok {
		return strings.TrimSpace(t)
	}
	return ""
}

func extractCalloutKind(block documentir.Block) string {
	if block.Content == nil {
		return "note"
	}
	if k, ok := block.Content["kind"].(string); ok && strings.TrimSpace(k) != "" {
		return strings.ToLower(strings.TrimSpace(k))
	}
	return "note"
}

func extractCalloutData(block documentir.Block) (label string, body string) {
	kind := extractCalloutKind(block)
	kindLabel := strings.ToUpper(kind[:1]) + kind[1:]
	if kind == "summary" {
		kindLabel = "Key Takeaways"
	}

	title := ""
	if block.Content != nil {
		if t, ok := block.Content["title"].(string); ok {
			title = strings.TrimSpace(t)
		}
	}

	if title != "" && !strings.EqualFold(title, kindLabel) {
		label = fmt.Sprintf("%s — %s", kindLabel, title)
	} else {
		label = kindLabel
	}
	body = extractBlockText(block)
	return label, body
}

func extractDiagramData(block documentir.Block) (title string, steps []string, desc string) {
	title = "Diagram"
	if block.Content != nil {
		if t, ok := block.Content["title"].(string); ok && strings.TrimSpace(t) != "" {
			title = strings.TrimSpace(t)
		}
		if rawSteps, ok := block.Content["steps"].([]interface{}); ok {
			for _, st := range rawSteps {
				if s := strings.TrimSpace(fmt.Sprint(st)); s != "" {
					steps = append(steps, s)
				}
			}
		}
	}
	desc = extractBlockText(block)
	return title, steps, desc
}

func extractHeadingLevel(block documentir.Block) int {
	if block.Content == nil {
		return 1
	}
	switch v := block.Content["level"].(type) {
	case float64:
		lvl := int(v)
		if lvl >= 1 && lvl <= 6 {
			return lvl
		}
	case int:
		if v >= 1 && v <= 6 {
			return v
		}
	}
	return 1
}

func extractCodeLanguage(block documentir.Block) string {
	if block.Content == nil {
		return ""
	}
	if lang, ok := block.Content["language"].(string); ok {
		return strings.TrimSpace(lang)
	}
	return ""
}

type listItem struct {
	Indent int
	Text   string
}

func parseListLine(raw string) (listItem, bool) {
	expanded := strings.ReplaceAll(raw, "\t", "  ")
	leadingSpaces := len(expanded) - len(strings.TrimLeft(expanded, " "))
	indent := leadingSpaces / 2
	if indent > 3 {
		indent = 3
	}
	trimmed := strings.TrimSpace(expanded)
	trimmed = strings.TrimLeft(trimmed, "-*• ")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return listItem{}, false
	}
	return listItem{Indent: indent, Text: trimmed}, true
}

func extractNestedListItems(block documentir.Block) []listItem {
	if block.Content != nil {
		if rawItems, ok := block.Content["items"].([]interface{}); ok && len(rawItems) > 0 {
			items := make([]listItem, 0, len(rawItems))
			for _, item := range rawItems {
				if s, ok := item.(string); ok {
					if parsed, valid := parseListLine(s); valid {
						items = append(items, parsed)
					}
				}
			}
			if len(items) > 0 {
				return items
			}
		}
	}

	text := extractBlockText(block)
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	items := make([]listItem, 0, len(lines))
	for _, line := range lines {
		if parsed, valid := parseListLine(line); valid {
			items = append(items, parsed)
		}
	}
	return items
}

func extractTableData(block documentir.Block) ([]string, [][]string) {
	if block.Content == nil {
		return nil, nil
	}
	var headers []string
	if rawHeaders, ok := block.Content["headers"].([]interface{}); ok {
		for _, h := range rawHeaders {
			headers = append(headers, fmt.Sprint(h))
		}
	}
	var rows [][]string
	if rawRows, ok := block.Content["rows"].([]interface{}); ok {
		for _, r := range rawRows {
			if rowSlice, ok := r.([]interface{}); ok {
				row := make([]string, 0, len(rowSlice))
				for _, cell := range rowSlice {
					row = append(row, fmt.Sprint(cell))
				}
				rows = append(rows, row)
			}
		}
	}
	return headers, rows
}
