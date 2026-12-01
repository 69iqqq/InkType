package render

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"inktype-backend/internal/documentir"
)

const (
	TemplateBook     = "book"
	TemplateMinimal  = "minimal"
	TemplateAcademic = "academic"
	TemplateModern   = "modern"
)

// TypstRepairFunc is called if primary Typst compilation fails, allowing an AI
// provider to repair syntax errors from the compiler stderr before falling back.
type TypstRepairFunc func(ctx context.Context, brokenSource string, compilerOutput string) (string, error)

// ValidTemplate returns true if the template name is supported.
func ValidTemplate(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case TemplateBook, TemplateMinimal, TemplateAcademic, TemplateModern:
		return true
	default:
		return false
	}
}

// NormalizeTemplate returns a valid template name, defaulting to "minimal".
func NormalizeTemplate(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case TemplateBook:
		return TemplateBook
	case TemplateAcademic:
		return TemplateAcademic
	case TemplateModern:
		return TemplateModern
	default:
		return TemplateMinimal
	}
}

type TypstRenderer struct{}

func NewTypstRenderer() *TypstRenderer {
	return &TypstRenderer{}
}

// GenerateSource produces the Typst markup source for a DocumentIR and template.
func (r *TypstRenderer) GenerateSource(doc *documentir.Document, templateName string) string {
	tmpl := NormalizeTemplate(templateName)
	var buf bytes.Buffer

	title := resolveDocumentTitle(doc)
	buf.WriteString(templatePreamble(tmpl, title))

	if tmpl == TemplateBook {
		writeBookFrontMatter(&buf, doc, title)
	}

	for pageIdx, page := range doc.Pages {
		for _, block := range page.Blocks {
			writeTypstBlock(&buf, block, tmpl)
		}
		// In Book mode, let prose and chapters flow naturally across pages without forced breaks per raw scan page.
		if tmpl != TemplateBook && pageIdx < len(doc.Pages)-1 {
			buf.WriteString("#pagebreak()\n\n")
		}
	}

	return buf.String()
}

// GenerateSafeFallbackSource produces a guaranteed-compilable Typst source where equations
// and complex blocks are rendered as literal raw blocks and all prose is strictly escaped.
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
				buf.WriteString(fmt.Sprintf("#block(fill: luma(246), stroke: (left: 2pt + luma(60)), inset: 10pt, width: 100%%)[*%s* \\ %s]\n\n", EscapeTypst(label), EscapeTypst(body)))
			case documentir.TypeDiagram:
				dTitle, steps, desc := extractDiagramData(block)
				combined := desc
				if len(steps) > 0 {
					combined = strings.Join(steps, " -> ")
					if desc != "" {
						combined += "\n" + desc
					}
				}
				buf.WriteString(fmt.Sprintf("#block(stroke: 0.5pt + luma(180), inset: 10pt, width: 100%%)[*%s* \\ %s]\n\n", EscapeTypst(dTitle), EscapeTypst(combined)))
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

func (r *TypstRenderer) CompileDocument(ctx context.Context, doc *documentir.Document, templateName string) ([]byte, error) {
	return r.CompileDocumentWithRepair(ctx, doc, templateName, nil)
}

func (r *TypstRenderer) CompileDocumentWithRepair(ctx context.Context, doc *documentir.Document, templateName string, repairFn TypstRepairFunc) ([]byte, error) {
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

	primarySrc := r.GenerateSource(doc, templateName)
	if err := os.WriteFile(typPath, []byte(primarySrc), 0644); err != nil {
		return nil, fmt.Errorf("failed to write typst file: %w", err)
	}

	typstCmd := resolveTypstBinary()

	cmd := exec.CommandContext(ctx, typstCmd, "compile", typPath, pdfPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		repaired := false

		// Self-healing step: feed the exact Typst compiler error back to Gemini once to repair cleanly.
		if repairFn != nil {
			if fixedSrc, repairErr := repairFn(ctx, primarySrc, string(output)); repairErr == nil && strings.TrimSpace(fixedSrc) != "" {
				if writeErr := os.WriteFile(typPath, []byte(fixedSrc), 0644); writeErr == nil {
					cmdRepair := exec.CommandContext(ctx, typstCmd, "compile", typPath, pdfPath)
					if _, rErr := cmdRepair.CombinedOutput(); rErr == nil {
						repaired = true
					}
				}
			}
		}

		// Last-resort guaranteed-compilable fallback
		if !repaired {
			fallbackSrc := r.GenerateSafeFallbackSource(doc, templateName)
			if writeErr := os.WriteFile(typPath, []byte(fallbackSrc), 0644); writeErr != nil {
				return nil, fmt.Errorf("typst compile failed: %w, output: %s", err, strings.TrimSpace(string(output)))
			}
			cmdFallback := exec.CommandContext(ctx, typstCmd, "compile", typPath, pdfPath)
			if fbOut, fbErr := cmdFallback.CombinedOutput(); fbErr != nil {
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

func resolveDocumentTitle(doc *documentir.Document) string {
	if doc == nil {
		return ""
	}
	if strings.TrimSpace(doc.Title) != "" {
		return strings.TrimSpace(doc.Title)
	}
	for _, p := range doc.Pages {
		for _, b := range p.Blocks {
			if b.Type == documentir.TypeHeading {
				if t := extractBlockText(b); t != "" {
					return t
				}
			}
		}
	}
	return "Structured Notes"
}

func countHeadings(doc *documentir.Document) int {
	n := 0
	for _, p := range doc.Pages {
		for _, b := range p.Blocks {
			if b.Type == documentir.TypeHeading {
				n++
			}
		}
	}
	return n
}

func writeBookFrontMatter(buf *bytes.Buffer, doc *documentir.Document, title string) {
	if title == "" {
		return
	}
	subtitle := strings.TrimSpace(doc.Subtitle)
	if subtitle == "" {
		subtitle = "Structured & Typeset Edition"
	}

	buf.WriteString("#v(1.2em)\n")
	buf.WriteString("#align(left)[\n")
	buf.WriteString("  #text(size: 9pt, tracking: 0.16em, fill: luma(110), weight: \"bold\")[INKTYPE EDITION]\n")
	buf.WriteString("  #v(0.5em)\n")
	buf.WriteString(fmt.Sprintf("  #text(size: 24pt, weight: \"bold\", fill: rgb(\"#111111\"))[%s]\n", EscapeTypst(title)))
	buf.WriteString("  #v(0.35em)\n")
	buf.WriteString(fmt.Sprintf("  #text(size: 11.5pt, style: \"italic\", fill: luma(90))[%s]\n", EscapeTypst(subtitle)))
	buf.WriteString("  #v(0.8em)\n")
	buf.WriteString("  #line(length: 100%, stroke: 1.2pt + rgb(\"#111111\"))\n")
	buf.WriteString("]\n")
	buf.WriteString("#v(1.2em)\n\n")

	if countHeadings(doc) >= 3 {
		buf.WriteString("#outline(title: text(size: 12pt, weight: \"bold\")[Contents], indent: 1.4em, depth: 3)\n")
		buf.WriteString("#v(1.4em)\n")
		buf.WriteString("#line(length: 100%, stroke: 0.4pt + luma(200))\n")
		buf.WriteString("#v(1.2em)\n\n")
	}
}

func escapeTypstStringLiteral(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func templatePreamble(templateName, docTitle string) string {
	switch templateName {
	case TemplateBook:
		safeHeaderTitle := escapeTypstStringLiteral(docTitle)
		return fmt.Sprintf(`#set page(
  paper: "a4",
  margin: (top: 1.15in, bottom: 1.15in, left: 1.2in, right: 1.2in),
  header: context {
    if counter(page).get().first() > 1 {
      align(right, text(size: 8.5pt, style: "italic", fill: luma(115), "%s"))
      v(-0.55em)
      line(length: 100%%, stroke: 0.35pt + luma(210))
    }
  },
  footer: context {
    align(center, text(size: 9.5pt, fill: luma(100), counter(page).display("1")))
  },
)
#set text(
  font: ("Libertinus Serif", "New Computer Modern", "Georgia", "Times New Roman"),
  size: 11pt,
  fill: rgb("#161616"),
  lang: "en",
)
#set par(justify: true, leading: 0.74em, first-line-indent: 1.2em)
#set heading(numbering: "1.1")
#set math.equation(numbering: "(1)")
#show heading.where(level: 1): it => block(
  above: 2em,
  below: 0.9em,
  sticky: true,
  {
    if it.numbering != none {
      text(size: 9pt, tracking: 0.14em, fill: luma(110), weight: "bold")[CHAPTER #counter(heading).display()]
      v(0.2em)
    }
    text(size: 17pt, weight: "bold", fill: rgb("#111111"), it.body)
    v(-0.35em)
    line(length: 100%%, stroke: 0.6pt + luma(180))
  }
)
#show heading.where(level: 2): it => block(
  above: 1.5em,
  below: 0.6em,
  sticky: true,
  text(size: 13pt, weight: "bold", fill: rgb("#1c1c1c"), it),
)
#show heading.where(level: 3): it => block(
  above: 1.2em,
  below: 0.45em,
  sticky: true,
  text(size: 11.2pt, weight: "bold", style: "italic", fill: rgb("#2a2a2a"), it),
)
#show raw.where(block: true): it => block(
  fill: rgb("#f7f7f5"),
  stroke: 0.5pt + luma(205),
  inset: 10pt,
  radius: 2pt,
  width: 100%%,
  text(size: 9.2pt, it),
)
#show quote.where(block: true): it => pad(x: 1em, block(
  stroke: (left: 2pt + luma(120)),
  inset: (left: 11pt, y: 5pt),
  text(style: "italic", fill: luma(60), it.body),
))

`, safeHeaderTitle)
	case TemplateAcademic:
		return `#set page(
  paper: "us-letter",
  margin: (x: 1.25in, y: 1.15in),
  numbering: "1",
  number-align: center,
)
#set text(
  font: ("Libertinus Serif", "New Computer Modern", "Georgia"),
  size: 11pt,
  lang: "en",
)
#set par(justify: true, leading: 0.72em, first-line-indent: 0pt)
#set heading(numbering: "1.1.")
#set math.equation(numbering: "(1)")
#show heading.where(level: 1): set text(size: 16pt, weight: "bold")
#show heading.where(level: 1): set block(above: 1.4em, below: 0.8em, sticky: true)
#show heading.where(level: 2): set text(size: 13pt, weight: "bold")
#show heading.where(level: 2): set block(above: 1.2em, below: 0.6em, sticky: true)
#show raw.where(block: true): it => block(
  fill: luma(246),
  stroke: 0.5pt + luma(210),
  inset: 10pt,
  radius: 2pt,
  width: 100%,
  it,
)
#show quote.where(block: true): it => pad(left: 1em, block(
  stroke: (left: 2pt + luma(140)),
  inset: (left: 10pt, y: 4pt),
  text(style: "italic", fill: luma(60), it.body),
))

`
	case TemplateModern:
		return `#set page(
  paper: "a4",
  margin: (x: 0.9in, y: 0.95in),
  numbering: "1 / 1",
  number-align: right,
)
#set text(size: 10.5pt, fill: rgb("#18181b"), lang: "en")
#set par(leading: 0.75em)
#show heading.where(level: 1): it => block(
  above: 1.4em,
  below: 0.7em,
  sticky: true,
  {
    text(size: 18pt, weight: "bold", fill: rgb("#09090b"), it.body)
    v(-0.4em)
    line(length: 100%, stroke: 0.75pt + rgb("#d4d4d8"))
  }
)
#show heading.where(level: 2): set text(size: 13.5pt, weight: "bold", fill: rgb("#27272a"))
#show heading.where(level: 2): set block(above: 1.2em, below: 0.5em, sticky: true)
#show raw.where(block: true): it => block(
  fill: rgb("#f4f4f5"),
  stroke: 0.5pt + rgb("#e4e4e7"),
  inset: 10pt,
  radius: 4pt,
  width: 100%,
  it,
)
#show quote.where(block: true): it => block(
  fill: rgb("#fafafa"),
  stroke: (left: 2.5pt + rgb("#18181b")),
  inset: (left: 12pt, y: 6pt, right: 8pt),
  width: 100%,
  it.body,
)

`
	default: // minimal
		return `#set page(
  paper: "a4",
  margin: (x: 1in, y: 1in),
  numbering: "1",
  number-align: center,
)
#set text(
  font: ("Libertinus Serif", "New Computer Modern", "Georgia"),
  size: 11pt,
  fill: rgb("#111111"),
  lang: "en",
)
#set par(leading: 0.7em)
#show heading.where(level: 1): set text(size: 17pt, weight: "bold")
#show heading.where(level: 1): set block(above: 1.3em, below: 0.7em, sticky: true)
#show heading.where(level: 2): set text(size: 13.5pt, weight: "bold")
#show heading.where(level: 2): set block(above: 1.1em, below: 0.5em, sticky: true)
#show raw.where(block: true): it => block(
  fill: luma(248),
  stroke: 0.5pt + luma(220),
  inset: 9pt,
  width: 100%,
  it,
)
#show quote.where(block: true): it => block(
  stroke: (left: 1.5pt + luma(160)),
  inset: (left: 10pt, y: 4pt),
  it.body,
)

`
	}
}

func writeTypstBlock(buf *bytes.Buffer, block documentir.Block, tmpl string) {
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
				buf.WriteString(fmt.Sprintf("#block(fill: rgb(\"#fafaf8\"), stroke: 0.9pt + rgb(\"#111111\"), inset: 10pt, radius: 2pt, width: 100%%)[%s]\n\n", formatted))
			} else {
				buf.WriteString(formatted + "\n\n")
			}
		}
	case documentir.TypeEquation:
		mathExpr := extractTypstEquation(block)
		if mathExpr != "" {
			if boxed {
				buf.WriteString(fmt.Sprintf("#align(center)[#box(fill: rgb(\"#fafaf8\"), stroke: 0.9pt + rgb(\"#111111\"), inset: (x: 14pt, y: 9pt), radius: 2pt)[$ %s $]]\n\n", mathExpr))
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
			accentColor, fillColor := calloutColors(extractCalloutKind(block))
			buf.WriteString(fmt.Sprintf(
				"#block(fill: rgb(\"%s\"), stroke: (left: 2.5pt + rgb(\"%s\"), rest: 0.4pt + luma(220)), inset: (x: 12pt, y: 9pt), radius: 2pt, width: 100%%, breakable: true)[\n  #text(size: 9.5pt, weight: \"bold\", fill: rgb(\"%s\"))[%s]\n  #v(0.25em)\n  %s\n]\n\n",
				fillColor, accentColor, accentColor, EscapeTypst(label), FormatTypstProseWithInlineMath(body),
			))
		}
	case documentir.TypeDiagram:
		dTitle, steps, desc := extractDiagramData(block)
		buf.WriteString("#block(fill: rgb(\"#fafaf8\"), stroke: 0.6pt + luma(195), inset: 12pt, radius: 2pt, width: 100%, breakable: true)[\n")
		if dTitle != "" {
			buf.WriteString(fmt.Sprintf("  #align(center)[#text(size: 9.5pt, weight: \"bold\", fill: luma(60))[%s]]\n  #v(0.5em)\n", EscapeTypst(dTitle)))
		}
		if len(steps) > 0 {
			buf.WriteString("  #align(center)[\n")
			for i, step := range steps {
				buf.WriteString(fmt.Sprintf("    #box(fill: white, stroke: 0.7pt + rgb(\"#222222\"), inset: (x: 9pt, y: 5pt), radius: 2pt)[#text(size: 9.5pt)[%s]]", FormatTypstProseWithInlineMath(step)))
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
			buf.WriteString(fmt.Sprintf("  #text(size: 9.5pt, fill: luma(70))[%s]\n", FormatTypstProseWithInlineMath(desc)))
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
					buf.WriteString(fmt.Sprintf("#table(\n  columns: %d,\n  stroke: none,\n  inset: 7pt,\n  table.hline(stroke: 1.1pt + rgb(\"#111111\")),\n", cols))
					if len(headers) > 0 {
						for _, h := range headers {
							buf.WriteString(fmt.Sprintf("  [*%s*],\n", FormatTypstProseWithInlineMath(h)))
						}
						buf.WriteString("  table.hline(stroke: 0.5pt + luma(120)),\n")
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
					buf.WriteString("  table.hline(stroke: 1.1pt + rgb(\"#111111\")),\n)\n\n")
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

func calloutColors(kind string) (accentHex, fillHex string) {
	switch kind {
	case "definition":
		return "#1e3a5f", "#f5f8fc"
	case "theorem":
		return "#3b2f63", "#f7f6fb"
	case "example":
		return "#1f513f", "#f4faf7"
	case "summary":
		return "#111111", "#f4f4f2"
	default: // note
		return "#6b4f1d", "#fbf9f3"
	}
}

// EscapeTypst escapes special Typst markup characters in plain prose.
func EscapeTypst(input string) string {
	var b strings.Builder
	b.Grow(len(input) + 16)
	for _, r := range input {
		switch r {
		case '\\', '#', '$', '*', '_', '@', '<', '>', '[', ']', '`', '~':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	reInlineMath   = regexp.MustCompile(`\$([^$\n]+?)\$`)
	reInlineCode   = regexp.MustCompile("`([^`\n]+?)`")
	reInlineBold   = regexp.MustCompile(`\*\*([^\*\n]+?)\*\*`)
	reInlineItalic = regexp.MustCompile(`\*([^\*\n]+?)\*`)
)

// FormatTypstProseWithInlineMath renders rich inline Markdown (**bold**, *italic*, `code`,
// and $inline math$) into safe Typst markup while escaping all other special syntax characters.
func FormatTypstProseWithInlineMath(input string) string {
	// Tokenize inline math and inline code first so their internals aren't touched by bold/italic parsing.
	type token struct {
		start int
		end   int
		typst string
	}
	var tokens []token

	// 1. Find inline math spans
	for _, m := range reInlineMath.FindAllStringSubmatchIndex(input, -1) {
		inner := strings.TrimSpace(input[m[2]:m[3]])
		if inner == "" || isLikelyCurrencySpan(inner) {
			continue
		}
		tokens = append(tokens, token{
			start: m[0],
			end:   m[1],
			typst: "$" + ConvertLatexToTypstMath(inner) + "$",
		})
	}

	// 2. Find inline code spans that don't overlap math
	for _, m := range reInlineCode.FindAllStringSubmatchIndex(input, -1) {
		overlaps := false
		for _, t := range tokens {
			if m[0] < t.end && m[1] > t.start {
				overlaps = true
				break
			}
		}
		if overlaps {
			continue
		}
		codeInner := input[m[2]:m[3]]
		tokens = append(tokens, token{
			start: m[0],
			end:   m[1],
			typst: "`" + codeInner + "`",
		})
	}

	// Sort tokens by start position (simple insertion sort — typically < 10 tokens per paragraph)
	for i := 1; i < len(tokens); i++ {
		for j := i; j > 0 && tokens[j].start < tokens[j-1].start; j-- {
			tokens[j], tokens[j-1] = tokens[j-1], tokens[j]
		}
	}

	var b strings.Builder
	lastEnd := 0
	for _, tok := range tokens {
		if tok.start < lastEnd {
			continue
		}
		b.WriteString(formatRichPlainSegment(input[lastEnd:tok.start]))
		b.WriteString(tok.typst)
		lastEnd = tok.end
	}
	b.WriteString(formatRichPlainSegment(input[lastEnd:]))
	return b.String()
}

// formatRichPlainSegment converts **bold** and *italic* into Typst #strong[...] / #emph[...]
// while safely escaping all remaining plain text characters.
func formatRichPlainSegment(seg string) string {
	if seg == "" {
		return ""
	}
	var b strings.Builder
	last := 0
	for _, m := range reInlineBold.FindAllStringSubmatchIndex(seg, -1) {
		b.WriteString(formatItalicSegment(seg[last:m[0]]))
		b.WriteString("#strong[")
		b.WriteString(EscapeTypst(seg[m[2]:m[3]]))
		b.WriteString("]")
		last = m[1]
	}
	b.WriteString(formatItalicSegment(seg[last:]))
	return b.String()
}

func formatItalicSegment(seg string) string {
	if seg == "" {
		return ""
	}
	var b strings.Builder
	last := 0
	for _, m := range reInlineItalic.FindAllStringSubmatchIndex(seg, -1) {
		b.WriteString(EscapeTypst(seg[last:m[0]]))
		b.WriteString("#emph[")
		b.WriteString(EscapeTypst(seg[m[2]:m[3]]))
		b.WriteString("]")
		last = m[1]
	}
	b.WriteString(EscapeTypst(seg[last:]))
	return b.String()
}

func isLikelyCurrencySpan(inner string) bool {
	if len(inner) == 0 {
		return true
	}
	if inner[0] >= '0' && inner[0] <= '9' && strings.Contains(inner, " ") {
		if !strings.ContainsAny(inner, `=+-*/^_\`) {
			return true
		}
	}
	return false
}

func formatTypstRawBlock(code, lang string) string {
	fence := "```"
	for strings.Contains(code, fence) {
		fence += "`"
	}
	cleanLang := regexp.MustCompile(`[^a-zA-Z0-9_+-]`).ReplaceAllString(lang, "")
	return fmt.Sprintf("%s%s\n%s\n%s", fence, cleanLang, code, fence)
}

var (
	reFrac      = regexp.MustCompile(`\\frac\{([^{}]+)\}\{([^{}]+)\}`)
	reSqrt      = regexp.MustCompile(`\\sqrt\{([^{}]+)\}`)
	reText      = regexp.MustCompile(`\\text\{([^{}]+)\}`)
	reMathRm    = regexp.MustCompile(`\\mathrm\{([^{}]+)\}`)
	reVec       = regexp.MustCompile(`\\vec\{([^{}]+)\}`)
	reHat       = regexp.MustCompile(`\\hat\{([^{}]+)\}`)
	reBar       = regexp.MustCompile(`\\(?:bar|overline)\{([^{}]+)\}`)
	reSubBraces = regexp.MustCompile(`_\{([^{}]+)\}`)
	reSupBraces = regexp.MustCompile(`\^\{([^{}]+)\}`)
	reAligned   = regexp.MustCompile(`(?s)\\begin\{aligned?\*?\}(.*?)\\end\{aligned?\*?\}`)
	reBMatrix   = regexp.MustCompile(`(?s)\\begin\{[bp]matrix\}(.*?)\\end\{[bp]matrix\}`)
	reCases     = regexp.MustCompile(`(?s)\\begin\{cases\}(.*?)\\end\{cases\}`)
)

// ConvertLatexToTypstMath converts LaTeX math constructs (including aligned derivations,
// matrices, cases, nested fractions/roots, vectors, and symbols) into Typst math syntax.
func ConvertLatexToTypstMath(latex string) string {
	s := strings.TrimSpace(latex)
	s = strings.TrimPrefix(s, "$$")
	s = strings.TrimSuffix(s, "$$")
	s = strings.TrimPrefix(s, "$")
	s = strings.TrimSuffix(s, "$")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	// Convert environments before inline command substitution
	s = reAligned.ReplaceAllStringFunc(s, func(match string) string {
		sub := reAligned.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		body := strings.TrimSpace(sub[1])
		body = strings.ReplaceAll(body, `\\`, " \\ ")
		return body
	})
	s = reBMatrix.ReplaceAllStringFunc(s, func(match string) string {
		sub := reBMatrix.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		rows := strings.Split(strings.TrimSpace(sub[1]), `\\`)
		typstRows := make([]string, 0, len(rows))
		for _, r := range rows {
			r = strings.TrimSpace(r)
			if r == "" {
				continue
			}
			cells := strings.Split(r, "&")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			typstRows = append(typstRows, strings.Join(cells, ", "))
		}
		return "mat(" + strings.Join(typstRows, "; ") + ")"
	})
	s = reCases.ReplaceAllStringFunc(s, func(match string) string {
		sub := reCases.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		rows := strings.Split(strings.TrimSpace(sub[1]), `\\`)
		typstRows := make([]string, 0, len(rows))
		for _, r := range rows {
			r = strings.TrimSpace(r)
			if r != "" {
				typstRows = append(typstRows, r)
			}
		}
		return "cases(" + strings.Join(typstRows, ", ") + ")"
	})

	// Iteratively unwrap inner brace commands and \frac so nested forms resolve cleanly
	for i := 0; i < 6; i++ {
		prev := s
		s = reSqrt.ReplaceAllString(s, "sqrt($1)")
		s = reText.ReplaceAllString(s, `"$1"`)
		s = reMathRm.ReplaceAllString(s, `"$1"`)
		s = reVec.ReplaceAllString(s, "arrow($1)")
		s = reHat.ReplaceAllString(s, "hat($1)")
		s = reBar.ReplaceAllString(s, "overline($1)")
		s = reSubBraces.ReplaceAllString(s, `_($1)`)
		s = reSupBraces.ReplaceAllString(s, `^($1)`)
		s = reFrac.ReplaceAllString(s, "($1)/($2)")
		if s == prev {
			break
		}
	}

	replacements := [][2]string{
		{`\left(`, "("}, {`\right)`, ")"},
		{`\left[`, "["}, {`\right]`, "]"},
		{`\left|`, "|"}, {`\right|`, "|"},
		{`\left\{`, "{"}, {`\right\}`, "}"},
		{`\cdot`, "dot"}, {`\times`, "times"}, {`\pm`, "plus.minus"}, {`\mp`, "minus.plus"},
		{`\leq`, "<="}, {`\le`, "<="}, {`\geq`, ">="}, {`\ge`, ">="}, {`\neq`, "!="},
		{`\approx`, "approx"}, {`\equiv`, "equiv"}, {`\propto`, "prop"}, {`\infty`, "oo"},
		{`\rightarrow`, "->"}, {`\to`, "->"}, {`\Rightarrow`, "=>"}, {`\leftarrow`, "<-"}, {`\iff`, "<=>"},
		{`\sum`, "sum"}, {`\prod`, "product"}, {`\int`, "integral"}, {`\partial`, "diff"},
		{`\nabla`, "nabla"}, {`\forall`, "forall"}, {`\exists`, "exists"}, {`\in`, "in"}, {`\notin`, "in.not"},
		{`\subset`, "subset"}, {`\subseteq`, "subset.eq"}, {`\cup`, "union"}, {`\cap`, "sect"},
		{`\cdots`, "dots.c"}, {`\ldots`, "dots"}, {`\dots`, "dots"},
		{`\quad`, " quad "}, {`\qquad`, " wide "}, {`\,`, " "}, {`\;`, " "},
		{`\alpha`, "alpha"}, {`\beta`, "beta"}, {`\gamma`, "gamma"}, {`\delta`, "delta"},
		{`\epsilon`, "epsilon"}, {`\varepsilon`, "epsilon.alt"}, {`\theta`, "theta"}, {`\lambda`, "lambda"},
		{`\mu`, "mu"}, {`\nu`, "nu"}, {`\pi`, "pi"}, {`\rho`, "rho"}, {`\sigma`, "sigma"},
		{`\tau`, "tau"}, {`\phi`, "phi"}, {`\psi`, "psi"}, {`\omega`, "omega"},
		{`\Delta`, "Delta"}, {`\Sigma`, "Sigma"}, {`\Omega`, "Omega"}, {`\Pi`, "Pi"}, {`\Phi`, "Phi"}, {`\Psi`, "Psi"},
		{`\sin`, "sin"}, {`\cos`, "cos"}, {`\tan`, "tan"}, {`\log`, "log"}, {`\ln`, "ln"}, {`\lim`, "lim"}, {`\exp`, "exp"},
	}
	for _, pair := range replacements {
		s = strings.ReplaceAll(s, pair[0], pair[1])
	}

	return strings.TrimSpace(s)
}

func extractTypstEquation(block documentir.Block) string {
	if block.Content != nil {
		if nativeTypst, ok := block.Content["typst"].(string); ok {
			trimmed := strings.TrimSpace(nativeTypst)
			trimmed = strings.TrimPrefix(trimmed, "$$")
			trimmed = strings.TrimSuffix(trimmed, "$$")
			trimmed = strings.TrimPrefix(trimmed, "$")
			trimmed = strings.TrimSuffix(trimmed, "$")
			trimmed = strings.TrimSpace(trimmed)
			// Only trust native typst if it doesn't accidentally contain raw LaTeX commands like \frac
			if trimmed != "" && !strings.Contains(trimmed, `\frac`) && !strings.Contains(trimmed, `\begin{`) {
				return trimmed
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
