package render

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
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
			contains: []string{"(-b plus.minus sqrt(b^2 - 4a c))/(2a)"},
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
		"$H = U + P V$",
		"CHAPTER #counter(heading).display()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("book Typst source missing %q", want)
		}
	}
	// Exactly 1 pagebreak after the Contents page (none between raw scan pages)
	if count := strings.Count(src, "#pagebreak()"); count != 1 {
		t.Errorf("expected 1 pagebreak after Contents page only, got %d", count)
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
		`#box(stroke: 0.6pt + rgb("#111111")`,
		`x &= 2 + 3 \ &= 5`,
		"+ First step\n  - Sub detail\n+ Second step",
		"$arrow.r$",
		"PIPELINE",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("Typst output missing %q;\ngot:\n%s", want, src)
		}
	}
}

func TestDifferentialAndIntegralTypstCompile(t *testing.T) {
	doc := &documentir.Document{
		Title:    "Calculus Reference",
		Subtitle: "Differentials and Integrals",
		Pages: []documentir.Page{
			{
				PageNumber: 1,
				Blocks: []documentir.Block{
					{Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "Differential Equations", "level": float64(1)}},
					{Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "Integrating Factors", "level": float64(2)}},
					{Type: documentir.TypeHeading, Content: map[string]interface{}{"text": "General Solution", "level": float64(3)}},
					{Type: documentir.TypeCallout, Content: map[string]interface{}{
						"kind":  "theorem",
						"title": "First-Order Linear ODE",
						"text":  `For $y'(t) + a y(t) = b$, multiplying by $e^{\int a dt}$ yields a closed-form solution.`,
					}},
					{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": `\frac{d y(t)}{d t} = -a y(t)`}},
					{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": `\Rightarrow y(t) \cdot e^{\int a dt} = \int \left(b e^{\int a dt}\right) dt + \text{constant}`}},
					{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": `y(t) = e^{-a t}`, "boxed": true}},
					{Type: documentir.TypeParagraph, Content: map[string]interface{}{"text": `This implies that $P_n = \mathbb{P}\{X = n\}$ and $M = \mathbb{E}[X]$.`}},
					{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": `[\text{using } \star] = \mathbb{P}\{X \ge n\} - \mathbb{P}\{X \ge n+1\}`}},
					{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": "= \\sum_{n=0}^{\\infty} n \\cdot \\mathbb{P}\\{X = n\\} \\\\\n + 2F_2(t) + 3F_3(t) + \\dots + n \\to \\infty"}},
				},
			},
		},
	}

	renderer := NewTypstRenderer()
	src := renderer.GenerateSource(doc, TemplateBook)

	if strings.Contains(src, `\frac`) || strings.Contains(src, `\Rightarrow`) {
		t.Fatalf("raw LaTeX leaked into Typst source:\n%s", src)
	}
	if !strings.Contains(src, "dif t") {
		t.Fatalf("expected differential `dt` to be converted to `dif t`")
	}

	if typstBin := os.Getenv("TYPST_BIN"); typstBin != "" {
		tmpDir := t.TempDir()
		typPath := filepath.Join(tmpDir, "book.typ")
		pdfPath := filepath.Join(tmpDir, "book.pdf")
		if err := os.WriteFile(typPath, []byte(src), 0644); err != nil {
			t.Fatalf("write typ failed: %v", err)
		}
		out, err := exec.Command(typstBin, "compile", typPath, pdfPath).CombinedOutput()
		if err != nil {
			t.Fatalf("primary Typst book compile failed: %v\nOutput:\n%s", err, string(out))
		}
		pdfBytes, err := os.ReadFile(pdfPath)
		if err != nil || len(pdfBytes) < 1000 || !strings.HasPrefix(string(pdfBytes[:5]), "%PDF-") {
			t.Fatalf("compiled PDF output invalid (%d bytes, err=%v)", len(pdfBytes), err)
		}
	}
}

func TestVectorGraphsTreesMarkovAndPlotsCompile(t *testing.T) {
	// Verify SVG sanitization strips script tags & event handlers
	unsafeSVG := `<svg viewBox="0 0 100 100" onclick="alert(1)"><script>evil()</script><line x1="0" y1="0" x2="100" y2="100" stroke="#111111"/></svg>`
	cleanSVG, ok := SanitizeSVG(unsafeSVG)
	if !ok {
		t.Fatal("expected sanitized SVG to succeed")
	}
	if strings.Contains(cleanSVG, "script") || strings.Contains(cleanSVG, "onclick") {
		t.Fatalf("unsafe SVG content survived sanitization: %s", cleanSVG)
	}
	if !strings.Contains(cleanSVG, `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("expected xmlns to be injected: %s", cleanSVG)
	}

	doc := &documentir.Document{
		Title:    "Graph & Plot Showcase",
		Subtitle: "Vector Figures Test",
		Pages: []documentir.Page{
			{
				PageNumber: 1,
				Blocks: []documentir.Block{
					{
						Type: documentir.TypeGraph,
						Content: map[string]interface{}{
							"kind":     "markov",
							"title":    "Birth-Death State Transition Chain",
							"directed": true,
							"nodes": []interface{}{
								map[string]interface{}{"id": "0", "label": "0"},
								map[string]interface{}{"id": "1", "label": "1"},
								map[string]interface{}{"id": "2", "label": "2"},
							},
							"edges": []interface{}{
								map[string]interface{}{"from": "0", "to": "1", "label": `\lambda_0`},
								map[string]interface{}{"from": "1", "to": "2", "label": `\lambda_1`},
								map[string]interface{}{"from": "1", "to": "0", "label": `\mu_1`},
								map[string]interface{}{"from": "2", "to": "1", "label": `\mu_2`},
								map[string]interface{}{"from": "0", "to": "0", "label": `1-\lambda_0`},
							},
							"text": "Continuous-time chain with forward and backward transitions.",
						},
					},
					{
						Type: documentir.TypeGraph,
						Content: map[string]interface{}{
							"kind":     "tree",
							"title":    "Probability Decision Tree",
							"directed": true,
							"nodes": []interface{}{
								map[string]interface{}{"id": "r", "label": "S"},
								map[string]interface{}{"id": "a", "label": "H"},
								map[string]interface{}{"id": "b", "label": "T"},
								map[string]interface{}{"id": "a1", "label": "HH"},
								map[string]interface{}{"id": "a2", "label": "HT"},
							},
							"edges": []interface{}{
								map[string]interface{}{"from": "r", "to": "a", "label": "p"},
								map[string]interface{}{"from": "r", "to": "b", "label": "1-p"},
								map[string]interface{}{"from": "a", "to": "a1", "label": "p"},
								map[string]interface{}{"from": "a", "to": "a2", "label": "1-p"},
							},
							"text": "Two-step Bernoulli tree.",
						},
					},
					{
						Type: documentir.TypeDiagram,
						Content: map[string]interface{}{
							"title": "Exponential Decay Plot",
							"svg":   `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 420 200" width="420" height="200"><rect width="100%" height="100%" fill="#ffffff"/><line x1="40" y1="170" x2="390" y2="170" stroke="#111111" stroke-width="1.2"/><line x1="40" y1="170" x2="40" y2="20" stroke="#111111" stroke-width="1.2"/><path d="M 40 35 Q 140 155 380 168" fill="none" stroke="#111111" stroke-width="1.6"/><text x="392" y="174" font-family="Georgia, serif" font-size="12" fill="#111111">t</text></svg>`,
							"text":  "Decay curve of P_0(t).",
						},
					},
				},
			},
		},
	}

	renderer := NewTypstRenderer()
	src, assets := renderer.GenerateSourceWithAssets(doc, TemplateBook)
	if len(assets) != 3 {
		t.Fatalf("expected 3 SVG assets (markov, tree, plot), got %d", len(assets))
	}
	if !strings.Contains(src, `#image("diagram-1.svg"`) || !strings.Contains(src, `#image("diagram-2.svg"`) || !strings.Contains(src, `#image("diagram-3.svg"`) {
		t.Fatalf("missing #image figure embeds in Typst source:\n%s", src)
	}

	// Verify real Typst compilation embeds all 3 vector SVGs cleanly
	if typstBin := os.Getenv("TYPST_BIN"); typstBin != "" {
		pdfBytes, err := renderer.CompileDocument(context.Background(), doc, TemplateBook)
		if err != nil {
			t.Fatalf("failed to compile book PDF with vector graphs & plots: %v", err)
		}
		if len(pdfBytes) < 2000 || !strings.HasPrefix(string(pdfBytes[:5]), "%PDF-") {
			t.Fatalf("unexpected PDF output size: %d bytes", len(pdfBytes))
		}
	}
}
