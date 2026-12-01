package render

import (
	"context"
	"strings"
	"testing"

	"inktype-backend/internal/documentir"
)

func TestEscapeTypst(t *testing.T) {
	input := `Price is $100 #tag @user *bold* _italic_ <tag> [box] ` + "`code`" + ` ~tilde \slash`
	got := EscapeTypst(input)

	expectedFragments := []string{
		`\$100`, `\#tag`, `\@user`, `\*bold\*`, `\_italic\_`, `\<tag\>`, `\[box\]`, "\\`code\\`", `\~tilde`, `\\slash`,
	}
	for _, frag := range expectedFragments {
		if !strings.Contains(got, frag) {
			t.Errorf("EscapeTypst output missing %q; got %q", frag, got)
		}
	}
}

func TestConvertLatexToTypstMath(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		contains []string
	}{
		{
			name:     "fraction and sqrt",
			input:    `$$\frac{-b \pm \sqrt{b^2 - 4ac}}{2a}$$`,
			contains: []string{"(-b plus.minus sqrt(b^2 - 4ac))/(2a)"},
		},
		{
			name:     "summation with subscripts",
			input:    `\sum_{i=1}^{n} x_{i} \leq \infty`,
			contains: []string{"sum_(i=1)^(n)", "x_(i)", "<=", "oo"},
		},
		{
			name:     "greek letters and text",
			input:    `\alpha + \beta = \text{total}`,
			contains: []string{"alpha + beta =", `"total"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ConvertLatexToTypstMath(tc.input)
			for _, want := range tc.contains {
				if !strings.Contains(got, want) {
					t.Errorf("ConvertLatexToTypstMath(%q) = %q, expected substring %q", tc.input, got, want)
				}
			}
		})
	}
}

func TestTypstRendererGenerateSource(t *testing.T) {
	doc := &documentir.Document{
		Pages: []documentir.Page{
			{
				PageNumber: 1,
				Blocks: []documentir.Block{
					{ID: "p1-b1", Type: documentir.TypeHeading, Confidence: 0.98, Content: map[string]interface{}{"text": "Quantum Notes #1", "level": float64(1)}},
					{ID: "p1-b2", Type: documentir.TypeHeading, Confidence: 0.95, Content: map[string]interface{}{"text": "Overview", "level": float64(2)}},
					{ID: "p1-b3", Type: documentir.TypeParagraph, Confidence: 0.92, Content: map[string]interface{}{"text": "Energy costs $5 @ lab."}},
					{ID: "p1-b4", Type: documentir.TypeEquation, Confidence: 0.89, Content: map[string]interface{}{"text": `\frac{E}{c^2} = m`}},
					{ID: "p1-b5", Type: documentir.TypeList, Confidence: 0.95, Content: map[string]interface{}{"items": []interface{}{"First item", "Second item"}}},
					{ID: "p1-b6", Type: documentir.TypeCode, Confidence: 0.97, Content: map[string]interface{}{"text": "fmt.Println(\"hi\")", "language": "go"}},
					{ID: "p1-b7", Type: documentir.TypeQuote, Confidence: 0.90, Content: map[string]interface{}{"text": "Simplicity is prerequisite for reliability."}},
					{ID: "p1-b8", Type: documentir.TypeTable, Confidence: 0.93, Content: map[string]interface{}{
						"headers": []interface{}{"Var", "Value"},
						"rows":    []interface{}{[]interface{}{"x", "42"}},
					}},
				},
			},
			{
				PageNumber: 2,
				Blocks: []documentir.Block{
					{ID: "p2-b1", Type: documentir.TypeParagraph, Confidence: 0.99, Content: map[string]interface{}{"text": "Final page."}},
				},
			},
		},
	}

	renderer := NewTypstRenderer()
	for _, tmpl := range []string{TemplateMinimal, TemplateAcademic, TemplateModern} {
		src := renderer.GenerateSource(doc, tmpl)
		if !strings.Contains(src, `= Quantum Notes \#1`) {
			t.Errorf("[%s] missing escaped h1", tmpl)
		}
		if !strings.Contains(src, `== Overview`) {
			t.Errorf("[%s] missing h2", tmpl)
		}
		if !strings.Contains(src, `\$5 \@ lab.`) {
			t.Errorf("[%s] missing escaped paragraph", tmpl)
		}
		if !strings.Contains(src, `$ (E)/(c^2) = m $`) {
			t.Errorf("[%s] missing converted equation", tmpl)
		}
		if !strings.Contains(src, "- First item\n- Second item\n") {
			t.Errorf("[%s] missing list items", tmpl)
		}
		if !strings.Contains(src, "```go\nfmt.Println(\"hi\")\n```") {
			t.Errorf("[%s] missing code block", tmpl)
		}
		if !strings.Contains(src, "#quote(block: true)[Simplicity is prerequisite for reliability.]") {
			t.Errorf("[%s] missing quote block", tmpl)
		}
		if !strings.Contains(src, "#table(") {
			t.Errorf("[%s] missing table block", tmpl)
		}
		// Should have exactly 1 pagebreak between 2 pages (no trailing blank page!)
		if count := strings.Count(src, "#pagebreak()"); count != 1 {
			t.Errorf("[%s] expected 1 pagebreak between 2 pages, got %d", tmpl, count)
		}
	}
}

func TestMarkdownRenderer(t *testing.T) {
	doc := &documentir.Document{
		Pages: []documentir.Page{
			{
				PageNumber: 1,
				Blocks: []documentir.Block{
					{Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "Title", "level": float64(1)}},
					{Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "Sub", "level": float64(2)}},
					{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": "E = mc^2"}},
					{Type: documentir.TypeList, Content: map[string]interface{}{"items": []interface{}{"Alpha", "Beta"}}},
					{Type: documentir.TypeQuote, Content: map[string]interface{}{"text": "A wise quote"}},
					{Type: documentir.TypeTable, Content: map[string]interface{}{
						"headers": []interface{}{"Key", "Val"},
						"rows":    []interface{}{[]interface{}{"a", "1"}},
					}},
				},
			},
			{
				PageNumber: 2,
				Blocks: []documentir.Block{
					{Type: documentir.TypeParagraph, Content: map[string]interface{}{"text": "Second page"}},
				},
			},
		},
	}

	mdBytes, err := NewMarkdownRenderer().CompileDocument(context.Background(), doc)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	md := string(mdBytes)

	for _, want := range []string{
		"# Title",
		"## Sub",
		"$$\nE = mc^2\n$$",
		"- Alpha\n- Beta",
		"> A wise quote",
		"| Key | Val |\n| --- | --- |\n| a | 1 |",
		"Second page",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q;\ngot:\n%s", want, md)
		}
	}

	if strings.HasSuffix(md, "---") {
		t.Errorf("markdown should not end with trailing horizontal rule")
	}
}

func TestBookTemplateAndInlineMath(t *testing.T) {
	prose := FormatTypstProseWithInlineMath(`By Einstein's law, $E = \frac{m c^2}{\gamma}$ holds at $5 cost.`)
	if !strings.Contains(prose, `$E = (m c^2)/(gamma)$`) {
		t.Errorf("expected inline math conversion, got: %s", prose)
	}
	if !strings.Contains(prose, `\$5 cost.`) {
		t.Errorf("expected escaped currency, got: %s", prose)
	}

	doc := &documentir.Document{
		Title:    "Introduction to Thermodynamics",
		Subtitle: "Structured Lecture Monograph",
		Pages: []documentir.Page{
			{
				PageNumber: 1,
				Blocks: []documentir.Block{
					{ID: "b1", Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "First Law", "level": float64(1)}},
					{ID: "b2", Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "Internal Energy", "level": float64(2)}},
					{ID: "b3", Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "Applications", "level": float64(3)}},
					{ID: "b4", Type: documentir.TypeCallout, Content: map[string]interface{}{
						"kind":  "definition",
						"title": "Enthalpy",
						"text":  `Enthalpy is defined as $H = U + PV$.`,
					}},
				},
			},
			{
				PageNumber: 2,
				Blocks: []documentir.Block{
					{ID: "b5", Type: documentir.TypeParagraph, Content: map[string]interface{}{"text": "Continuous flow without forced page break."}},
				},
			},
		},
	}

	src := NewTypstRenderer().GenerateSource(doc, TemplateBook)
	for _, want := range []string{
		"INKTYPE EDITION",
		"Introduction to Thermodynamics",
		"#outline(",
		"Libertinus Serif",
		"Definition — Enthalpy",
		"$H = U + PV$",
		"CHAPTER #counter(heading).display()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("book Typst source missing %q", want)
		}
	}
	if strings.Contains(src, "#pagebreak()") {
		t.Errorf("book mode should flow continuously without forced #pagebreak() between raw scan pages")
	}

	mdBytes, err := NewMarkdownRenderer().CompileDocument(context.Background(), doc)
	if err != nil {
		t.Fatalf("unexpected markdown error: %v", err)
	}
	if !strings.Contains(string(mdBytes), "> **Definition — Enthalpy**") {
		t.Errorf("markdown missing book callout formatting: %s", string(mdBytes))
	}
}

func TestRichInlineNestedListsBoxedAndDiagram(t *testing.T) {
	rich := FormatTypstProseWithInlineMath("Apply **Newton's Law** (*classical*) using `force` and $F = m a$.")
	for _, want := range []string{"#strong[Newton's Law]", "#emph[classical]", "`force`", "$F = m a$"} {
		if !strings.Contains(rich, want) {
			t.Errorf("rich inline prose missing %q; got %q", want, rich)
		}
	}

	matOut := ConvertLatexToTypstMath(`\begin{bmatrix} 1 & 2 \\ 3 & 4 \end{bmatrix}`)
	if matOut != "mat(1, 2; 3, 4)" {
		t.Errorf("matrix conversion got %q, want %q", matOut, "mat(1, 2; 3, 4)")
	}

	doc := &documentir.Document{
		Pages: []documentir.Page{
			{
				PageNumber: 1,
				Blocks: []documentir.Block{
					{
						Type: documentir.TypeEquation,
						Content: map[string]interface{}{
							"text":  `x = 5`,
							"typst": `x &= 2 + 3 \ &= 5`,
							"boxed": true,
						},
					},
					{
						Type: documentir.TypeList,
						Content: map[string]interface{}{
							"ordered": true,
							"items":   []interface{}{"First step", "  Sub detail", "Second step"},
						},
					},
					{
						Type: documentir.TypeDiagram,
						Content: map[string]interface{}{
							"title": "Pipeline",
							"steps": []interface{}{"Scan", "Vision AI", "Typst PDF"},
							"text":  "End-to-end flow.",
						},
					},
				},
			},
		},
	}

	src := NewTypstRenderer().GenerateSource(doc, TemplateMinimal)
	for _, want := range []string{
		`#box(fill: rgb("#fafaf8")`,
		`x &= 2 + 3 \ &= 5`,
		"+ First step\n  - Sub detail\n+ Second step",
		"$arrow.r$",
		"Pipeline",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("Typst output missing %q;\ngot:\n%s", want, src)
		}
	}
}
