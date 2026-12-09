package render

import (
	"bytes"
	"context"
	"fmt"
	"strings"

	"inktype-backend/internal/documentir"
)

type MarkdownRenderer struct{}

func NewMarkdownRenderer() *MarkdownRenderer {
	return &MarkdownRenderer{}
}

func (r *MarkdownRenderer) CompileDocument(ctx context.Context, doc *documentir.Document) ([]byte, error) {
	if doc == nil {
		return nil, fmt.Errorf("cannot compile nil document")
	}

	var md bytes.Buffer

	if strings.TrimSpace(doc.Title) != "" {
		md.WriteString(fmt.Sprintf("# %s\n\n", strings.TrimSpace(doc.Title)))
		if strings.TrimSpace(doc.Subtitle) != "" {
			md.WriteString(fmt.Sprintf("*%s*\n\n", strings.TrimSpace(doc.Subtitle)))
		}
		md.WriteString("---\n\n")
	}

	for pageIdx, page := range doc.Pages {
		for _, block := range page.Blocks {
			text := extractBlockText(block)

			switch block.Type {
			case documentir.TypeHeading:
				level := extractHeadingLevel(block)
				if strings.TrimSpace(doc.Title) != "" && level < 6 {
					level++
				}
				if level > 6 {
					level = 6
				}
				if text != "" {
					md.WriteString(fmt.Sprintf("%s %s\n\n", strings.Repeat("#", level), text))
				}
			case documentir.TypeParagraph:
				if text != "" {
					if isBoxedBlock(block) {
						md.WriteString(fmt.Sprintf("> **%s**\n\n", text))
					} else {
						md.WriteString(text + "\n\n")
					}
				}
			case documentir.TypeEquation:
				cleanMath := strings.TrimSpace(strings.Trim(text, "$"))
				if cleanMath != "" {
					md.WriteString(fmt.Sprintf("$$\n%s\n$$\n\n", cleanMath))
				}
			case documentir.TypeCode:
				lang := extractCodeLanguage(block)
				md.WriteString(fmt.Sprintf("```%s\n%s\n```\n\n", lang, text))
			case documentir.TypeList:
				ordered := isOrderedList(block)
				items := extractNestedListItems(block)
				if len(items) > 0 {
					topNum := 1
					for _, item := range items {
						indent := strings.Repeat("  ", item.Indent)
						if ordered && item.Indent == 0 {
							md.WriteString(fmt.Sprintf("%s%d. %s\n", indent, topNum, item.Text))
							topNum++
						} else {
							md.WriteString(fmt.Sprintf("%s- %s\n", indent, item.Text))
						}
					}
					md.WriteString("\n")
				}
			case documentir.TypeQuote:
				if text != "" {
					for _, line := range strings.Split(text, "\n") {
						md.WriteString(fmt.Sprintf("> %s\n", line))
					}
					md.WriteString("\n")
				}
			case documentir.TypeCallout:
				label, body := extractCalloutData(block)
				if body != "" {
					md.WriteString(fmt.Sprintf("> **%s**\n>\n", label))
					for _, line := range strings.Split(body, "\n") {
						md.WriteString(fmt.Sprintf("> %s\n", line))
					}
					md.WriteString("\n")
				}
			case documentir.TypeDiagram, documentir.TypeGraph:
				dTitle, steps, desc := extractDiagramData(block)
				nodes := extractGraphNodes(block.Content)
				edges := extractGraphEdges(block.Content, true)
				if len(nodes) > 0 && len(edges) > 0 {
					md.WriteString(fmt.Sprintf("**%s**\n\n```mermaid\ngraph LR\n", dTitle))
					for _, nd := range nodes {
						md.WriteString(fmt.Sprintf("  %s((%s))\n", sanitizeMermaidID(nd.ID), nd.Label))
					}
					for _, e := range edges {
						arrow := "-->"
						if !e.Directed {
							arrow = "---"
						}
						if e.Label != "" {
							md.WriteString(fmt.Sprintf("  %s %s|%s| %s\n", sanitizeMermaidID(e.From), arrow, e.Label, sanitizeMermaidID(e.To)))
						} else {
							md.WriteString(fmt.Sprintf("  %s %s %s\n", sanitizeMermaidID(e.From), arrow, sanitizeMermaidID(e.To)))
						}
					}
					md.WriteString("```\n\n")
					if desc != "" {
						md.WriteString(fmt.Sprintf("*%s*\n\n", desc))
					}
				} else {
					md.WriteString(fmt.Sprintf("> **Diagram: %s**\n", dTitle))
					if len(steps) > 0 {
						md.WriteString(fmt.Sprintf("> %s\n", strings.Join(steps, " -> ")))
					}
					if desc != "" {
						md.WriteString(fmt.Sprintf(">\n> %s\n", desc))
					}
					md.WriteString("\n")
				}
			case documentir.TypeTable:
				headers, rows := extractTableData(block)
				if len(headers) > 0 {
					md.WriteString("| " + strings.Join(escapeMarkdownCells(headers), " | ") + " |\n")
					seps := make([]string, len(headers))
					for i := range seps {
						seps[i] = "---"
					}
					md.WriteString("| " + strings.Join(seps, " | ") + " |\n")
					for _, row := range rows {
						padded := make([]string, len(headers))
						for i := range headers {
							if i < len(row) {
								padded[i] = row[i]
							}
						}
						md.WriteString("| " + strings.Join(escapeMarkdownCells(padded), " | ") + " |\n")
					}
					md.WriteString("\n")
				} else if text != "" {
					md.WriteString(text + "\n\n")
				}
			case documentir.TypePageBreak:
				md.WriteString("---\n\n")
			default:
				if text != "" {
					md.WriteString(text + "\n\n")
				}
			}
		}

		if pageIdx < len(doc.Pages)-1 && strings.TrimSpace(doc.Title) == "" {
			md.WriteString("---\n\n")
		}
	}

	return bytes.TrimSpace(md.Bytes()), nil
}

func escapeMarkdownCells(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		c = strings.ReplaceAll(c, "|", `\|`)
		c = strings.ReplaceAll(c, "\n", " ")
		out[i] = strings.TrimSpace(c)
	}
	return out
}

func sanitizeMermaidID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "n"
	}
	if out[0] >= '0' && out[0] <= '9' {
		return "n_" + out
	}
	return out
}
