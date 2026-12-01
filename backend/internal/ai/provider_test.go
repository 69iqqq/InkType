package ai

import (
	"testing"

	"inktype-backend/internal/documentir"
)

func TestParseVisionBlocks(t *testing.T) {
	t.Run("fenced json array with shorthand headings", func(t *testing.T) {
		raw := "```json\n" + `[
			{"type": "h2", "content": {"text": "Section A"}, "confidence": 0.95},
			{"type": "equation", "content": {"text": "a^2 + b^2 = c^2"}, "confidence": 1.5},
			{"type": "unknown_type", "content": {"text": "fallback"}, "confidence": 0}
		]` + "\n```"

		blocks, err := ParseVisionBlocks(raw, 3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(blocks) != 3 {
			t.Fatalf("expected 3 blocks, got %d", len(blocks))
		}
		if blocks[0].ID != "p3-b1" || blocks[0].Type != documentir.TypeHeading {
			t.Errorf("unexpected block[0]: %+v", blocks[0])
		}
		if lvl, _ := blocks[0].Content["level"].(float64); lvl != 2 {
			t.Errorf("expected h2 level=2, got %v", blocks[0].Content["level"])
		}
		if blocks[1].Confidence != 1.0 {
			t.Errorf("expected clamped confidence 1.0, got %v", blocks[1].Confidence)
		}
		if blocks[2].Type != documentir.TypeParagraph || blocks[2].Confidence != 0.9 {
			t.Errorf("unexpected fallback normalization: %+v", blocks[2])
		}
	})

	t.Run("object wrapped blocks", func(t *testing.T) {
		raw := `Here is your JSON: {"blocks": [{"id": "custom-1", "type": "paragraph", "content": {"text": "Hello"}, "confidence": 0.72}]}`
		blocks, err := ParseVisionBlocks(raw, 1)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(blocks) != 1 || blocks[0].ID != "custom-1" || blocks[0].Confidence != 0.72 {
			t.Fatalf("unexpected blocks: %+v", blocks)
		}
	})

	t.Run("empty array for blank page", func(t *testing.T) {
		blocks, err := ParseVisionBlocks("[]", 1)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(blocks) != 0 {
			t.Fatalf("expected 0 blocks, got %d", len(blocks))
		}
	})
}

func TestParseBookDocument(t *testing.T) {
	raw := `{
		"title": "Linear Algebra Foundations",
		"subtitle": "Structured Study Edition",
		"blocks": [
			{"type": "heading", "content": {"text": "Vector Spaces", "level": 1}, "confidence": 0.98},
			{"type": "definition", "content": {"title": "Basis", "text": "A linearly independent spanning set."}, "confidence": 0.95}
		]
	}`

	doc, err := ParseBookDocument(raw, "notes.pdf")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if doc.Title != "Linear Algebra Foundations" || len(doc.Pages) != 1 || len(doc.Pages[0].Blocks) != 2 {
		t.Fatalf("unexpected book doc: %+v", doc)
	}
	if doc.Pages[0].Blocks[1].Type != documentir.TypeCallout {
		t.Errorf("expected definition shorthand normalized to callout, got %s", doc.Pages[0].Blocks[1].Type)
	}
}

func TestIsSufficientlyComplete(t *testing.T) {
	original := []documentir.Block{
		{Type: documentir.TypeParagraph, Content: map[string]interface{}{"text": "The conservation of momentum holds in any isolated physical system without external forces."}},
		{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": `p = m v`}},
	}

	// Dropping an equation must be rejected
	droppedEq := []documentir.Block{
		{Type: documentir.TypeParagraph, Content: map[string]interface{}{"text": "The conservation of momentum holds in any isolated physical system without external forces and equals mass times velocity."}},
	}
	if IsSufficientlyComplete(original, droppedEq) {
		t.Fatal("expected completeness guard to reject dropped equation")
	}

	// Over-summarizing/truncating text must be rejected
	shortened := []documentir.Block{
		{Type: documentir.TypeParagraph, Content: map[string]interface{}{"text": "Momentum is conserved."}},
		{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": `p = m v`}},
	}
	if IsSufficientlyComplete(original, shortened) {
		t.Fatal("expected completeness guard to reject heavily shortened rewrite")
	}

	// Expanding shorthand while keeping equation must pass
	polished := []documentir.Block{
		{Type: documentir.TypeParagraph, Content: map[string]interface{}{"text": "**Conservation of Momentum:** In any isolated physical system with no external forces, total linear momentum remains constant."}},
		{Type: documentir.TypeEquation, Content: map[string]interface{}{"text": `p = m v`, "typst": `p = m v`}},
	}
	if !IsSufficientlyComplete(original, polished) {
		t.Fatal("expected completeness guard to accept complete book polish")
	}
}
