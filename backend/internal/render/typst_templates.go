package render

import (
	"bytes"
	"fmt"
	"inktype-backend/internal/documentir"
	"strings"
)

const (
	TemplateBook     = "book"
	TemplateMinimal  = "minimal"
	TemplateAcademic = "academic"
	TemplateModern   = "modern"
)

func ValidTemplate(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case TemplateBook, TemplateMinimal, TemplateAcademic, TemplateModern:
		return true
	default:
		return false
	}
}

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
		subtitle = "Monograph & Structured Notes"
	}

	// Dedicated fine-press monochrome title page
	buf.WriteString("#page(header: none, footer: none)[\n")
	buf.WriteString("  #v(20%)\n")
	buf.WriteString("  #align(left)[\n")
	buf.WriteString("    #text(size: 8.5pt, tracking: 0.22em, fill: luma(100), weight: \"regular\")[INKTYPE EDITION]\n")
	buf.WriteString("    #v(0.8em)\n")
	buf.WriteString("    #line(length: 100%, stroke: 1.1pt + rgb(\"#111111\"))\n")
	buf.WriteString("    #v(-0.65em)\n")
	buf.WriteString("    #line(length: 100%, stroke: 0.35pt + rgb(\"#111111\"))\n")
	buf.WriteString("    #v(1.6em)\n")
	buf.WriteString(fmt.Sprintf("    #text(size: 26pt, weight: \"bold\", fill: rgb(\"#111111\"))[%s]\n", EscapeTypst(title)))
	buf.WriteString("    #v(0.6em)\n")
	buf.WriteString(fmt.Sprintf("    #text(size: 12.5pt, style: \"italic\", fill: luma(80))[%s]\n", EscapeTypst(subtitle)))
	buf.WriteString("    #v(1.8em)\n")
	buf.WriteString("    #line(length: 32%, stroke: 0.5pt + rgb(\"#111111\"))\n")
	buf.WriteString("  ]\n")
	buf.WriteString("  #v(1fr)\n")
	buf.WriteString("  #line(length: 100%, stroke: 0.35pt + luma(190))\n")
	buf.WriteString("  #v(0.3em)\n")
	buf.WriteString("  #text(size: 8.5pt, fill: luma(115), style: \"italic\")[Typeset with InkType]\n")
	buf.WriteString("]\n")
	buf.WriteString("#counter(page).update(1)\n\n")

	// Classic dotted-leader Contents page when document has 3+ sections
	if countHeadings(doc) >= 3 {
		buf.WriteString("#v(1em)\n")
		buf.WriteString("#text(size: 16pt, weight: \"bold\", fill: rgb(\"#111111\"))[Contents]\n")
		buf.WriteString("#v(0.3em)\n")
		buf.WriteString("#line(length: 100%, stroke: 0.5pt + rgb(\"#111111\"))\n")
		buf.WriteString("#v(0.8em)\n")
		buf.WriteString("#outline(title: none, indent: 1.5em, depth: 3)\n")
		buf.WriteString("#pagebreak()\n\n")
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
  margin: (top: 1.15in, bottom: 1.2in, left: 1.25in, right: 1.25in),
  header: context {
    if counter(page).get().first() > 1 {
      align(right, text(size: 8.5pt, style: "italic", fill: luma(105), "%s"))
      v(-0.55em)
      line(length: 100%%, stroke: 0.35pt + luma(195))
    }
  },
  footer: context {
    align(center, text(size: 9.5pt, fill: luma(85), counter(page).display("1")))
  },
)
#set text(
  font: ("Libertinus Serif", "New Computer Modern", "Georgia", "Times New Roman"),
  size: 11pt,
  fill: rgb("#111111"),
  lang: "en",
)
#set par(justify: true, leading: 0.76em, first-line-indent: 1.25em)
#set heading(numbering: "1.1")
#set math.equation(numbering: "(1)")
#show math.equation.where(block: true): set block(above: 1.1em, below: 1.1em)
#show heading.where(level: 1): it => block(
  above: 2.3em,
  below: 1.0em,
  sticky: true,
  {
    if it.numbering != none {
      text(size: 8.5pt, tracking: 0.18em, fill: luma(100), weight: "regular")[CHAPTER #counter(heading).display()]
      v(0.25em)
    }
    text(size: 19pt, weight: "bold", fill: rgb("#111111"), it.body)
    v(-0.35em)
    line(length: 100%%, stroke: 0.5pt + rgb("#111111"))
  }
)
#show heading.where(level: 2): it => block(
  above: 1.6em,
  below: 0.65em,
  sticky: true,
  text(size: 13pt, weight: "bold", fill: rgb("#111111"), it),
)
#show heading.where(level: 3): it => block(
  above: 1.25em,
  below: 0.45em,
  sticky: true,
  text(size: 11.2pt, weight: "bold", style: "italic", fill: rgb("#222222"), it),
)
#show raw.where(block: true): it => block(
  fill: luma(250),
  stroke: 0.45pt + luma(195),
  inset: 10pt,
  radius: 0pt,
  width: 100%%,
  text(size: 9pt, it),
)
#show quote.where(block: true): it => pad(x: 1.2em, block(
  stroke: (left: 1pt + rgb("#111111")),
  inset: (left: 12pt, y: 4pt),
  text(style: "italic", fill: luma(45), it.body),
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
  fill: rgb("#111111"),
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
  fill: luma(248),
  stroke: 0.45pt + luma(200),
  inset: 10pt,
  radius: 0pt,
  width: 100%,
  it,
)
#show quote.where(block: true): it => pad(left: 1em, block(
  stroke: (left: 1.5pt + luma(120)),
  inset: (left: 10pt, y: 4pt),
  text(style: "italic", fill: luma(55), it.body),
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
