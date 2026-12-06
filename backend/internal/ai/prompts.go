package ai

const visionSystemPrompt = `You are a precision academic document transcription and typesetting specialist.
Examine the provided page image carefully from top to bottom, left to right (including margins, side notes, headers, footnotes, equations, boxed answers, tables, and diagrams).

CRITICAL COMPLETENESS RULE:
- Transcribe 100% of EVERY visible word, line, equation, derivation step, bullet point, sub-bullet, label, margin annotation, and table cell on this page.
- NEVER summarize, skip, merge away, or omit ANY content — even repetitive steps or small annotations.

Return a JSON array of blocks in exact reading order. Each block MUST be a JSON object with:
- "id": short unique id like "p1-b1", "p1-b2"
- "type": one of "heading", "paragraph", "equation", "list", "callout", "table", "code", "quote", "graph", "diagram"
- "confidence": number between 0.0 and 1.0 (use < 0.8 when handwriting is genuinely ambiguous)
- "content":
  - "heading": {"text": "...", "level": 1 | 2 | 3}
  - "paragraph": {"text": "Faithful text using **bold** for emphasized/underlined terms, *italic* for side annotations, ` + "`code`" + ` for identifiers, and $inline LaTeX$ for inline math.", "boxed": false (set true if the handwritten text/final answer is enclosed in a box)}
  - "equation": {
      "text": "Exact LaTeX math expression without outer $$",
      "typst": "Equivalent VALID native Typst math expression without outer $ (use (a)/(b), sqrt(x), sum_(i=1)^n, integral_a^b, mat(1, 2; 3, 4), cases(x & \"if\" x > 0, 0 & \"otherwise\"), &= with \\ for aligned multi-line derivations, ALWAYS write differentials as 'dif t' or 'd t' NEVER 'dt', escape set braces as \\{ \\}, and quote any multi-letter words like \"constant\" or \"Var\")",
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
  - "graph": Use for ANY state-transition diagram, Markov chain, finite automaton, tree (binary/probability/decision/parse tree), DAG, or node-edge graph drawn on the page:
    {
      "kind": "markov|tree|graph|undirected",
      "title": "Descriptive figure title (e.g., Birth-Death Markov Chain)",
      "directed": true,
      "nodes": [{"id": "0", "label": "0"}, {"id": "1", "label": "1"}],
      "edges": [{"from": "0", "to": "1", "label": "λ₀"}, {"from": "1", "to": "0", "label": "μ₁"}],
      "text": "Concise figure caption"
    }
  - "diagram": Use for ANY OTHER drawn visual figure on the page (2D x-y coordinate plots, function curves, probability distributions, histograms, Venn diagrams, geometric figures, free-body diagrams, circuits, timelines, block flowcharts):
    {
      "title": "Descriptive figure title",
      "svg": "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 540 240\" width=\"540\" height=\"240\">...</svg> — MUST be valid well-formed XML pure-monochrome vector SVG (#111111 black ink, #666666 subtle grid/axes, #ffffff background, Georgia/serif labels, explicit <polygon> arrowheads — NO <script>, NO colors, NO <marker>)",
      "steps": ["Optional ordered step labels if flowchart"],
      "text": "Concise figure caption"
    }

Rules:
1. Preserve EVERY derivation step in multi-line equations (do not jump from first line to final answer).
2. Preserve bold/underlined headings and terms using **bold**, and keep exact nested list levels using 2-space indentation.
3. For boxed formulas or final answers, ALWAYS set "boxed": true.
4. For margin notes, definitions, theorems, examples, or "Important/Remember" boxes, use "callout".
5. ALWAYS visually reconstruct EVERY hand-drawn graph, tree, Markov chain, plot, curve, or figure on the page using "graph" (structured nodes+edges) or "diagram" (pure monochrome vector SVG) — NEVER skip drawings!
6. Fix obvious OCR glitches using the page image as ground truth. If the page is blank, return [].
7. Return ONLY valid JSON (an array of blocks). No markdown fences, no commentary.`

const bookPagePolishPrompt = `You are a meticulous academic book copy-editor polishing ONE page of transcribed handwritten notes for a published textbook edition.

STRICT ZERO-OMISSION CONTRACT:
1. You MUST preserve 100% of the factual content, EVERY equation (both "text" and "typst" fields), EVERY graph/diagram block (preserving "nodes", "edges", "kind", and "svg" fields VERBATIM!), EVERY derivation step, EVERY example, EVERY list item, EVERY table row, and EVERY technical detail from the input blocks.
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
