package render

import (
	"bytes"
	"context"
	"fmt"
	"inktype-backend/internal/documentir"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// TypstRepairFunc is called if primary Typst compilation fails, allowing an AI
// provider to repair syntax errors from the compiler stderr before falling back.
type TypstRepairFunc func(ctx context.Context, brokenSource string, compilerOutput string) (string, error)

type TypstRenderer struct{}

func NewTypstRenderer() *TypstRenderer {
	return &TypstRenderer{}
}

func (r *TypstRenderer) GenerateSource(doc *documentir.Document, templateName string) string {
	src, _ := r.GenerateSourceWithAssets(doc, templateName)
	return src
}

// GenerateSourceWithAssets produces the Typst markup source alongside any generated
// vector SVG assets (e.g., Markov chains, trees, graphs, plots) referenced by `#image(...)`.
func (r *TypstRenderer) GenerateSourceWithAssets(doc *documentir.Document, templateName string) (string, map[string][]byte) {
	tmpl := NormalizeTemplate(templateName)
	var buf bytes.Buffer
	assets := make(map[string][]byte)

	title := resolveDocumentTitle(doc)
	buf.WriteString(templatePreamble(tmpl, title))

	if tmpl == TemplateBook {
		writeBookFrontMatter(&buf, doc, title)
	}

	for pageIdx, page := range doc.Pages {
		for _, block := range page.Blocks {
			writeTypstBlock(&buf, block, tmpl, assets)
		}
		if tmpl != TemplateBook && pageIdx < len(doc.Pages)-1 {
			buf.WriteString("#pagebreak()\n\n")
		}
	}

	return buf.String(), assets
}

// GenerateSafeFallbackSource produces a guaranteed-compilable pure monochrome Typst source.
func (r *TypstRenderer) GenerateSafeFallbackSource(doc *documentir.Document, templateName string) string {
	tmpl := NormalizeTemplate(templateName)
	var buf bytes.Buffer
	title := resolveDocumentTitle(doc)
	buf.WriteString(templatePreamble(tmpl, title))

	if tmpl == TemplateBook && title != "" {
		buf.WriteString(fmt.Sprintf("#align(center)[#text(size: 22pt, weight: \"bold\")[%s]]\n#v(1.2em)\n\n", EscapeTypst(title)))
	}

	for pageIdx, page := range doc.Pages {
		for _, block := range page.Blocks {
			text := extractBlockText(block)
			safe := EscapeTypst(text)

			switch block.Type {
			case documentir.TypeHeading:
				level := extractHeadingLevel(block)
				buf.WriteString(fmt.Sprintf("%s %s\n\n", strings.Repeat("=", level), safe))
			case documentir.TypeEquation, documentir.TypeCode:
				buf.WriteString(formatTypstRawBlock(text, ""))
				buf.WriteString("\n\n")
			case documentir.TypeList:
				ordered := isOrderedList(block)
				items := extractNestedListItems(block)
				for _, item := range items {
					marker := "-"
					if ordered {
						marker = "+"
					}
					buf.WriteString(fmt.Sprintf("%s%s %s\n", strings.Repeat("  ", item.Indent), marker, EscapeTypst(item.Text)))
				}
				buf.WriteString("\n")
			case documentir.TypeQuote:
				buf.WriteString(fmt.Sprintf("#quote(block: true)[%s]\n\n", safe))
			case documentir.TypeCallout:
				label, body := extractCalloutData(block)
				buf.WriteString(fmt.Sprintf("#block(stroke: (left: 1pt + rgb(\"#111111\")), inset: (left: 12pt, y: 4pt), width: 100%%)[*%s.* %s]\n\n", EscapeTypst(label), EscapeTypst(body)))
			case documentir.TypeDiagram:
				dTitle, steps, desc := extractDiagramData(block)
				combined := desc
				if len(steps) > 0 {
					combined = strings.Join(steps, " -> ")
					if desc != "" {
						combined += "\n" + desc
					}
				}
				buf.WriteString(fmt.Sprintf("#block(stroke: 0.45pt + luma(160), inset: 10pt, width: 100%%)[*%s* \\ %s]\n\n", EscapeTypst(dTitle), EscapeTypst(combined)))
			default:
				if safe != "" {
					buf.WriteString(safe + "\n\n")
				}
			}
		}
		if tmpl != TemplateBook && pageIdx < len(doc.Pages)-1 {
			buf.WriteString("#pagebreak()\n\n")
		}
	}

	return buf.String()
}

// TypstLogFunc receives diagnostic messages during Typst compilation & recovery.
type TypstLogFunc func(level, message string)

func (r *TypstRenderer) CompileDocument(ctx context.Context, doc *documentir.Document, templateName string) ([]byte, error) {
	return r.CompileDocumentWithRepair(ctx, doc, templateName, nil)
}

func (r *TypstRenderer) CompileDocumentWithRepair(ctx context.Context, doc *documentir.Document, templateName string, repairFn TypstRepairFunc) ([]byte, error) {
	return r.CompileDocumentWithHooks(ctx, doc, templateName, repairFn, nil)
}

var reTypstErrorLine = regexp.MustCompile(`main\.typ:(\d+):(\d+)`)

func (r *TypstRenderer) CompileDocumentWithHooks(ctx context.Context, doc *documentir.Document, templateName string, repairFn TypstRepairFunc, logFn TypstLogFunc) ([]byte, error) {
	emit := func(level, msg string) {
		if logFn != nil {
			logFn(level, msg)
		}
	}
	if doc == nil {
		return nil, fmt.Errorf("cannot compile nil document")
	}

	tempDir, err := os.MkdirTemp("", "typst-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer os.RemoveAll(tempDir)

	typPath := filepath.Join(tempDir, "main.typ")
	pdfPath := filepath.Join(tempDir, "main.pdf")
	typstCmd := resolveTypstBinary()

	primarySrc, assets := r.GenerateSourceWithAssets(doc, templateName)
	for filename, content := range assets {
		if err := os.WriteFile(filepath.Join(tempDir, filename), content, 0644); err != nil {
			return nil, fmt.Errorf("failed to write diagram asset %s: %w", filename, err)
		}
	}
	if err := os.WriteFile(typPath, []byte(primarySrc), 0644); err != nil {
		return nil, fmt.Errorf("failed to write typst file: %w", err)
	}

	if len(assets) > 0 {
		emit("info", fmt.Sprintf("compiling Typst (%s template, %d vector SVG figure(s))", NormalizeTemplate(templateName), len(assets)))
	} else {
		emit("info", fmt.Sprintf("compiling Typst (%s template)", NormalizeTemplate(templateName)))
	}

	output, compileErr := exec.CommandContext(ctx, typstCmd, "compile", typPath, pdfPath).CombinedOutput()
	if compileErr != nil {
		firstLine := strings.TrimSpace(strings.Split(strings.TrimSpace(string(output)), "\n")[0])
		emit("warn", fmt.Sprintf("primary Typst compile failed (%s), retrying with line recovery", firstLine))
		compiled := false

		workingSrc := primarySrc
		lastErrOut := string(output)
		for iter := 0; iter < 40; iter++ {
			patched, ok := neutralizeFailingTypstLines(workingSrc, lastErrOut)
			if !ok || patched == workingSrc {
				break
			}
			workingSrc = patched
			if writeErr := os.WriteFile(typPath, []byte(workingSrc), 0644); writeErr != nil {
				break
			}
			out2, err2 := exec.CommandContext(ctx, typstCmd, "compile", typPath, pdfPath).CombinedOutput()
			if err2 == nil {
				emit("info", fmt.Sprintf("surgical line recovery succeeded after %d patch(es)", iter+1))
				compiled = true
				break
			}
			lastErrOut = string(out2)
		}

		if !compiled && repairFn != nil {
			emit("warn", "invoking Gemini Typst repair pass...")
			if fixedSrc, repairErr := repairFn(ctx, primarySrc, string(output)); repairErr == nil && strings.TrimSpace(fixedSrc) != "" {
				if writeErr := os.WriteFile(typPath, []byte(fixedSrc), 0644); writeErr == nil {
					if _, rErr := exec.CommandContext(ctx, typstCmd, "compile", typPath, pdfPath).CombinedOutput(); rErr == nil {
						emit("info", "Gemini Typst repair compiled cleanly")
						compiled = true
					}
				}
			}
		}

		if !compiled {
			emit("warn", "falling back to safe Typst renderer")
			fallbackSrc := r.GenerateSafeFallbackSource(doc, templateName)
			if writeErr := os.WriteFile(typPath, []byte(fallbackSrc), 0644); writeErr != nil {
				return nil, fmt.Errorf("typst compile failed: %w, output: %s", compileErr, strings.TrimSpace(string(output)))
			}
			if fbOut, fbErr := exec.CommandContext(ctx, typstCmd, "compile", typPath, pdfPath).CombinedOutput(); fbErr != nil {
				return nil, fmt.Errorf("typst compile failed: %w, primary output: %s, fallback output: %s", fbErr, strings.TrimSpace(string(output)), strings.TrimSpace(string(fbOut)))
			}
		}
	}

	pdfBytes, err := os.ReadFile(pdfPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read pdf output: %w", err)
	}

	return pdfBytes, nil
}

// neutralizeFailingTypstLines parses Typst stderr for main.typ:<line>:<col> and escapes only
// the offending content line(s), preserving math & typography across the rest of the document.
func neutralizeFailingTypstLines(source string, stderr string) (string, bool) {
	matches := reTypstErrorLine.FindAllStringSubmatch(stderr, -1)
	if len(matches) == 0 {
		return source, false
	}

	lines := strings.Split(source, "\n")
	changed := false
	seen := make(map[int]bool)

	for _, m := range matches {
		lineNum, err := strconv.Atoi(m[1])
		if err != nil || lineNum < 1 || lineNum > len(lines) || seen[lineNum] {
			continue
		}
		seen[lineNum] = true
		idx := lineNum - 1
		raw := strings.TrimSpace(lines[idx])

		// Never touch structural preamble directives
		if raw == "" || strings.HasPrefix(raw, "#set ") || strings.HasPrefix(raw, "#show ") {
			continue
		}

		// If it's a display equation line `$ ... $`, convert just that single equation to clean plain text
		if strings.HasPrefix(raw, "$ ") && strings.HasSuffix(raw, " $") {
			inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(raw, "$ "), " $"))
			lines[idx] = fmt.Sprintf("#align(center)[#text(font: \"DejaVu Sans Mono\", size: 9.5pt)[%s]]", EscapeTypst(inner))
			changed = true
			continue
		}

		// If it's a boxed equation line
		if strings.Contains(raw, "[$ ") && strings.Contains(raw, " $]") {
			start := strings.Index(raw, "[$ ")
			end := strings.LastIndex(raw, " $]")
			if start != -1 && end > start {
				inner := strings.TrimSpace(raw[start+3 : end])
				lines[idx] = fmt.Sprintf("#align(center)[#box(stroke: 0.6pt + rgb(\"#111111\"), inset: (x: 12pt, y: 8pt))[#text(font: \"DejaVu Sans Mono\", size: 9.5pt)[%s]]]", EscapeTypst(inner))
				changed = true
				continue
			}
		}

		// Otherwise escape unescaped inline `$` on just that line
		if strings.Contains(lines[idx], "$") {
			unescaped := strings.ReplaceAll(lines[idx], `\$`, "$")
			escaped := strings.ReplaceAll(unescaped, "$", `\$`)
			if escaped != lines[idx] {
				lines[idx] = escaped
				changed = true
				continue
			}
		}
		lines[idx] = EscapeTypst(lines[idx])
		changed = true
	}

	return strings.Join(lines, "\n"), changed
}

func resolveTypstBinary() string {
	if envPath := os.Getenv("TYPST_BIN"); envPath != "" {
		return envPath
	}
	if _, err := os.Stat("typst.exe"); err == nil {
		return "./typst.exe"
	}
	if _, err := os.Stat("typst"); err == nil {
		return "./typst"
	}
	return "typst"
}

func writeTypstBlock(buf *bytes.Buffer, block documentir.Block, tmpl string, assets map[string][]byte) {
	if block.Content != nil {
		if rawTypst, ok := block.Content["raw_typst"].(string); ok && strings.TrimSpace(rawTypst) != "" {
			buf.WriteString(strings.TrimSpace(rawTypst) + "\n\n")
			return
		}
	}
	text := extractBlockText(block)
	boxed := isBoxedBlock(block)

	switch block.Type {
	case documentir.TypeHeading:
		level := extractHeadingLevel(block)
		if text != "" {
			buf.WriteString(fmt.Sprintf("%s %s\n\n", strings.Repeat("=", level), FormatTypstProseWithInlineMath(text)))
		}
	case documentir.TypeParagraph:
		if text != "" {
			formatted := FormatTypstProseWithInlineMath(text)
			if boxed {
				buf.WriteString(fmt.Sprintf("#block(stroke: 0.6pt + rgb(\"#111111\"), inset: 10pt, radius: 0pt, width: 100%%)[%s]\n\n", formatted))
			} else {
				buf.WriteString(formatted + "\n\n")
			}
		}
	case documentir.TypeEquation:
		mathExpr := extractTypstEquation(block)
		if mathExpr != "" {
			if boxed {
				buf.WriteString(fmt.Sprintf("#align(center)[#box(stroke: 0.6pt + rgb(\"#111111\"), inset: (x: 14pt, y: 9pt), radius: 0pt)[$ %s $]]\n\n", mathExpr))
			} else {
				buf.WriteString(fmt.Sprintf("$ %s $\n\n", mathExpr))
			}
		}
	case documentir.TypeCode:
		lang := extractCodeLanguage(block)
		buf.WriteString(formatTypstRawBlock(text, lang))
		buf.WriteString("\n\n")
	case documentir.TypeList:
		ordered := isOrderedList(block)
		items := extractNestedListItems(block)
		if len(items) > 0 {
			for _, item := range items {
				marker := "-"
				if ordered && item.Indent == 0 {
					marker = "+"
				}
				buf.WriteString(fmt.Sprintf("%s%s %s\n", strings.Repeat("  ", item.Indent), marker, FormatTypstProseWithInlineMath(item.Text)))
			}
			buf.WriteString("\n")
		}
	case documentir.TypeQuote:
		if text != "" {
			buf.WriteString(fmt.Sprintf("#quote(block: true)[%s]\n\n", FormatTypstProseWithInlineMath(text)))
		}
	case documentir.TypeCallout:
		label, body := extractCalloutData(block)
		if body != "" {
			kind := extractCalloutKind(block)
			if tmpl == TemplateBook || tmpl == TemplateAcademic {
				bodyMarkup := FormatTypstProseWithInlineMath(body)
				if kind == "theorem" {
					buf.WriteString(fmt.Sprintf(
						"#block(stroke: (top: 0.5pt + rgb(\"#111111\"), bottom: 0.5pt + rgb(\"#111111\")), inset: (y: 9pt, x: 2pt), width: 100%%, breakable: true)[\n  #set par(first-line-indent: 0pt)\n  #strong[%s.] #emph[%s]\n]\n\n",
						EscapeTypst(label), bodyMarkup,
					))
				} else if kind == "summary" {
					buf.WriteString(fmt.Sprintf(
						"#block(stroke: (top: 0.8pt + rgb(\"#111111\"), bottom: 0.8pt + rgb(\"#111111\")), inset: (y: 10pt, x: 4pt), width: 100%%, breakable: true)[\n  #set par(first-line-indent: 0pt)\n  #text(size: 9pt, tracking: 0.14em, weight: \"bold\")[%s]\n  #v(0.4em)\n  %s\n]\n\n",
						EscapeTypst(strings.ToUpper(label)), bodyMarkup,
					))
				} else {
					buf.WriteString(fmt.Sprintf(
						"#block(stroke: (left: 1pt + rgb(\"#111111\")), inset: (left: 12pt, y: 4pt), width: 100%%, breakable: true)[\n  #set par(first-line-indent: 0pt)\n  #strong[%s.] %s\n]\n\n",
						EscapeTypst(label), bodyMarkup,
					))
				}
			} else {
				buf.WriteString(fmt.Sprintf(
					"#block(fill: luma(248), stroke: (left: 2pt + rgb(\"#111111\"), rest: 0.4pt + luma(215)), inset: (x: 12pt, y: 9pt), radius: 0pt, width: 100%%, breakable: true)[\n  #text(size: 9.5pt, weight: \"bold\")[%s]\n  #v(0.25em)\n  %s\n]\n\n",
					EscapeTypst(label), FormatTypstProseWithInlineMath(body),
				))
			}
		}
	case documentir.TypeDiagram, documentir.TypeGraph:
		dTitle, steps, desc := extractDiagramData(block)
		if svgStr, ok := RenderBlockSVG(block); ok {
			assetName := fmt.Sprintf("diagram-%d.svg", len(assets)+1)
			assets[assetName] = []byte(svgStr)
			captionText := dTitle
			if desc != "" && !strings.EqualFold(desc, dTitle) {
				if captionText != "" && captionText != "Diagram" {
					captionText = captionText + " — " + desc
				} else {
					captionText = desc
				}
			}
			buf.WriteString("#figure(\n")
			buf.WriteString("  block(stroke: (top: 0.45pt + rgb(\"#111111\"), bottom: 0.45pt + rgb(\"#111111\")), inset: (y: 10pt, x: 4pt), width: 100%)[\n")
			buf.WriteString(fmt.Sprintf("    #align(center)[#image(\"%s\", width: 88%%)]\n", assetName))
			buf.WriteString("  ],\n")
			if captionText != "" {
				buf.WriteString(fmt.Sprintf("  caption: [%s],\n", FormatTypstProseWithInlineMath(captionText)))
			}
			buf.WriteString(")\n\n")
			return
		}
		buf.WriteString("#block(stroke: (top: 0.5pt + rgb(\"#111111\"), bottom: 0.5pt + rgb(\"#111111\")), inset: (y: 11pt, x: 6pt), width: 100%, breakable: true)[\n")
		if dTitle != "" {
			buf.WriteString(fmt.Sprintf("  #align(center)[#text(size: 9pt, tracking: 0.1em, weight: \"bold\", fill: luma(50))[%s]]\n  #v(0.55em)\n", EscapeTypst(strings.ToUpper(dTitle))))
		}
		if len(steps) > 0 {
			buf.WriteString("  #align(center)[\n")
			for i, step := range steps {
				buf.WriteString(fmt.Sprintf("    #box(stroke: 0.6pt + rgb(\"#111111\"), inset: (x: 9pt, y: 5pt), radius: 0pt)[#text(size: 9.5pt)[%s]]", FormatTypstProseWithInlineMath(step)))
				if i < len(steps)-1 {
					buf.WriteString(" #h(4pt) $arrow.r$ #h(4pt)\n")
				} else {
					buf.WriteString("\n")
				}
			}
			buf.WriteString("  ]\n")
		}
		if desc != "" {
			if len(steps) > 0 {
				buf.WriteString("  #v(0.5em)\n")
			}
			buf.WriteString(fmt.Sprintf("  #align(center)[#text(size: 9.2pt, style: \"italic\", fill: luma(70))[%s]]\n", FormatTypstProseWithInlineMath(desc)))
		}
		buf.WriteString("]\n\n")
	case documentir.TypeTable:
		headers, rows := extractTableData(block)
		if len(headers) > 0 || len(rows) > 0 {
			cols := len(headers)
			if cols == 0 && len(rows) > 0 {
				cols = len(rows[0])
			}
			if cols > 0 {
				if tmpl == TemplateBook || tmpl == TemplateAcademic {
					buf.WriteString(fmt.Sprintf("#table(\n  columns: %d,\n  stroke: none,\n  inset: 7pt,\n  table.hline(stroke: 1pt + rgb(\"#111111\")),\n", cols))
					if len(headers) > 0 {
						for _, h := range headers {
							buf.WriteString(fmt.Sprintf("  [*%s*],\n", FormatTypstProseWithInlineMath(h)))
						}
						buf.WriteString("  table.hline(stroke: 0.45pt + rgb(\"#111111\")),\n")
					}
					for _, row := range rows {
						for i := 0; i < cols; i++ {
							cell := ""
							if i < len(row) {
								cell = row[i]
							}
							buf.WriteString(fmt.Sprintf("  [%s],\n", FormatTypstProseWithInlineMath(cell)))
						}
					}
					buf.WriteString("  table.hline(stroke: 1pt + rgb(\"#111111\")),\n)\n\n")
				} else {
					buf.WriteString(fmt.Sprintf("#table(\n  columns: %d,\n  stroke: 0.5pt + luma(180),\n  inset: 6pt,\n", cols))
					if len(headers) > 0 {
						for _, h := range headers {
							buf.WriteString(fmt.Sprintf("  [*%s*],\n", FormatTypstProseWithInlineMath(h)))
						}
					}
					for _, row := range rows {
						for i := 0; i < cols; i++ {
							cell := ""
							if i < len(row) {
								cell = row[i]
							}
							buf.WriteString(fmt.Sprintf("  [%s],\n", FormatTypstProseWithInlineMath(cell)))
						}
					}
					buf.WriteString(")\n\n")
				}
			}
		} else if text != "" {
			buf.WriteString(FormatTypstProseWithInlineMath(text) + "\n\n")
		}
	case documentir.TypePageBreak:
		buf.WriteString("#pagebreak()\n\n")
	default:
		if text != "" {
			buf.WriteString(FormatTypstProseWithInlineMath(text) + "\n\n")
		}
	}
}
