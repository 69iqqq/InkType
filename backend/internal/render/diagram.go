package render

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"math"
	"regexp"
	"strings"

	"inktype-backend/internal/documentir"
)

type graphNode struct {
	ID    string
	Label string
	X     float64
	Y     float64
	HasXY bool
}

type graphEdge struct {
	From     string
	To       string
	Label    string
	Directed bool
}

// RenderBlockSVG builds a monochrome SVG for graph/diagram blocks.
func RenderBlockSVG(block documentir.Block) (string, bool) {
	if block.Content == nil {
		return "", false
	}

	kind := strings.ToLower(strings.TrimSpace(strField(block.Content, "kind")))
	nodes := extractGraphNodes(block.Content)
	edges := extractGraphEdges(block.Content, kind != "undirected")

	if len(nodes) > 0 {
		switch kind {
		case "tree":
			return renderTreeSVG(nodes, edges), true
		case "markov", "chain", "fsm", "automaton", "state":
			return renderMarkovSVG(nodes, edges), true
		default:
			if block.Type == documentir.TypeGraph || len(edges) > 0 {
				if looksLikeLinearChain(nodes, edges) {
					return renderMarkovSVG(nodes, edges), true
				}
				return renderGeneralGraphSVG(nodes, edges), true
			}
		}
	}

	if rawSVG := strings.TrimSpace(strField(block.Content, "svg")); rawSVG != "" {
		if sanitized, ok := SanitizeSVG(rawSVG); ok {
			return sanitized, true
		}
	}

	return "", false
}

func strField(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func extractGraphNodes(content map[string]interface{}) []graphNode {
	rawNodes, ok := content["nodes"].([]interface{})
	if !ok || len(rawNodes) == 0 {
		return nil
	}
	nodes := make([]graphNode, 0, len(rawNodes))
	seen := make(map[string]bool)
	for i, item := range rawNodes {
		switch v := item.(type) {
		case string:
			id := strings.TrimSpace(v)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			nodes = append(nodes, graphNode{ID: id, Label: id})
		case map[string]interface{}:
			id := strings.TrimSpace(fmt.Sprint(v["id"]))
			if v["id"] == nil || id == "" {
				id = fmt.Sprintf("n%d", i)
			}
			if seen[id] {
				continue
			}
			seen[id] = true
			label := strings.TrimSpace(strField(v, "label"))
			if label == "" {
				label = id
			}
			gn := graphNode{ID: id, Label: label}
			if x, okX := toFloat(v["x"]); okX {
				if y, okY := toFloat(v["y"]); okY {
					gn.X = x
					gn.Y = y
					gn.HasXY = true
				}
			}
			nodes = append(nodes, gn)
		}
	}
	return nodes
}

func extractGraphEdges(content map[string]interface{}, defaultDirected bool) []graphEdge {
	if d, ok := content["directed"].(bool); ok {
		defaultDirected = d
	}
	rawEdges, ok := content["edges"].([]interface{})
	if !ok || len(rawEdges) == 0 {
		return nil
	}
	edges := make([]graphEdge, 0, len(rawEdges))
	for _, item := range rawEdges {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		from := strings.TrimSpace(fmt.Sprint(m["from"]))
		to := strings.TrimSpace(fmt.Sprint(m["to"]))
		if m["from"] == nil || m["to"] == nil || from == "" || to == "" {
			continue
		}
		directed := defaultDirected
		if d, ok := m["directed"].(bool); ok {
			directed = d
		}
		label := strings.TrimSpace(strField(m, "label"))
		if label == "" && m["weight"] != nil {
			label = strings.TrimSpace(fmt.Sprint(m["weight"]))
		}
		edges = append(edges, graphEdge{
			From:     from,
			To:       to,
			Label:    label,
			Directed: directed,
		})
	}
	return edges
}

func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func looksLikeLinearChain(nodes []graphNode, edges []graphEdge) bool {
	if len(nodes) < 2 || len(nodes) > 8 {
		return false
	}
	idx := make(map[string]int, len(nodes))
	for i, n := range nodes {
		idx[n.ID] = i
	}
	adjacentCount := 0
	nonSelfCount := 0
	for _, e := range edges {
		a, okA := idx[e.From]
		b, okB := idx[e.To]
		if !okA || !okB || a == b {
			continue
		}
		nonSelfCount++
		if a-b == 1 || b-a == 1 {
			adjacentCount++
		}
	}
	return nonSelfCount > 0 && float64(adjacentCount)/float64(nonSelfCount) >= 0.7
}

// renderMarkovSVG draws a state-transition diagram with curved forward/backward arcs and self-loops.
func renderMarkovSVG(nodes []graphNode, edges []graphEdge) string {
	n := len(nodes)
	if n == 0 {
		return ""
	}

	const (
		radius  = 22.0
		spacing = 112.0
		padX    = 58.0
	)

	// Layout linearly for up to 7 states; wrap neatly onto a circle for larger state spaces
	useCircle := n > 7
	pos := make(map[string][2]float64, n)
	var width, height float64

	if !useCircle {
		width = math.Max(340, padX*2+float64(n-1)*spacing)
		height = 196.0
		cy := height / 2.0
		for i, node := range nodes {
			pos[node.ID] = [2]float64{padX + float64(i)*spacing, cy}
		}
	} else {
		ringR := math.Max(110, float64(n)*28.0)
		width = ringR*2 + 140
		height = ringR*2 + 140
		cx, cy := width/2, height/2
		for i, node := range nodes {
			angle := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
			pos[node.ID] = [2]float64{cx + ringR*math.Cos(angle), cy + ringR*math.Sin(angle)}
		}
	}

	return buildGraphSVG(nodes, edges, pos, width, height, radius, true)
}

// renderTreeSVG lays out a rooted tree hierarchically (BFS levels + balanced leaf spacing).
func renderTreeSVG(nodes []graphNode, edges []graphEdge) string {
	n := len(nodes)
	if n == 0 {
		return ""
	}

	nodeMap := make(map[string]graphNode, n)
	inDeg := make(map[string]int, n)
	children := make(map[string][]string, n)
	for _, nd := range nodes {
		nodeMap[nd.ID] = nd
		inDeg[nd.ID] = 0
	}
	for _, e := range edges {
		if _, okF := nodeMap[e.From]; !okF {
			continue
		}
		if _, okT := nodeMap[e.To]; !okT || e.From == e.To {
			continue
		}
		children[e.From] = append(children[e.From], e.To)
		inDeg[e.To]++
	}

	// Find root(s): nodes with in-degree 0 (fallback to first node)
	var roots []string
	for _, nd := range nodes {
		if inDeg[nd.ID] == 0 {
			roots = append(roots, nd.ID)
		}
	}
	if len(roots) == 0 {
		roots = []string{nodes[0].ID}
	}

	const (
		radius = 20.0
		colGap = 92.0
		rowGap = 86.0
		padX   = 52.0
		padY   = 46.0
	)

	// Assign X via leaf-order post-order traversal and Y via depth
	visited := make(map[string]bool, n)
	pos := make(map[string][2]float64, n)
	leafCursor := 0
	maxDepth := 0

	var place func(id string, depth int) float64
	place = func(id string, depth int) float64 {
		visited[id] = true
		if depth > maxDepth {
			maxDepth = depth
		}
		var validKids []string
		for _, k := range children[id] {
			if !visited[k] {
				validKids = append(validKids, k)
			}
		}
		var x float64
		if len(validKids) == 0 {
			x = padX + float64(leafCursor)*colGap
			leafCursor++
		} else {
			sumX := 0.0
			for _, k := range validKids {
				sumX += place(k, depth+1)
			}
			x = sumX / float64(len(validKids))
		}
		pos[id] = [2]float64{x, padY + float64(depth)*rowGap}
		return x
	}

	for _, r := range roots {
		if !visited[r] {
			place(r, 0)
		}
	}
	// Place any disconnected nodes gracefully
	for _, nd := range nodes {
		if !visited[nd.ID] {
			place(nd.ID, 0)
		}
	}

	maxX := padX
	for _, p := range pos {
		if p[0] > maxX {
			maxX = p[0]
		}
	}
	width := math.Max(300, maxX+padX)
	height := math.Max(150, padY*2+float64(maxDepth)*rowGap)

	return buildGraphSVG(nodes, edges, pos, width, height, radius, false)
}

// renderGeneralGraphSVG renders an arbitrary directed/undirected graph cleanly on a circle
// (or honors explicit normalized coordinates if provided).
func renderGeneralGraphSVG(nodes []graphNode, edges []graphEdge) string {
	n := len(nodes)
	if n == 0 {
		return ""
	}
	const radius = 21.0

	pos := make(map[string][2]float64, n)
	allHaveXY := true
	for _, nd := range nodes {
		if !nd.HasXY {
			allHaveXY = false
			break
		}
	}

	var width, height float64
	if allHaveXY && n >= 2 {
		minX, maxX := nodes[0].X, nodes[0].X
		minY, maxY := nodes[0].Y, nodes[0].Y
		for _, nd := range nodes {
			if nd.X < minX {
				minX = nd.X
			}
			if nd.X > maxX {
				maxX = nd.X
			}
			if nd.Y < minY {
				minY = nd.Y
			}
			if nd.Y > maxY {
				maxY = nd.Y
			}
		}
		width, height = 520.0, 280.0
		pad := 52.0
		spanX := math.Max(1, maxX-minX)
		spanY := math.Max(1, maxY-minY)
		for _, nd := range nodes {
			px := pad + ((nd.X-minX)/spanX)*(width-2*pad)
			py := pad + ((nd.Y-minY)/spanY)*(height-2*pad)
			pos[nd.ID] = [2]float64{px, py}
		}
	} else if n == 1 {
		width, height = 220, 150
		pos[nodes[0].ID] = [2]float64{110, 85}
	} else {
		ringR := math.Max(82, float64(n)*22.0)
		width = ringR*2 + 130
		height = ringR*2 + 110
		cx, cy := width/2, height/2
		for i, nd := range nodes {
			angle := -math.Pi/2 + 2*math.Pi*float64(i)/float64(n)
			pos[nd.ID] = [2]float64{cx + ringR*math.Cos(angle), cy + ringR*math.Sin(angle)}
		}
	}

	return buildGraphSVG(nodes, edges, pos, width, height, radius, true)
}

func buildGraphSVG(nodes []graphNode, edges []graphEdge, pos map[string][2]float64, width, height, radius float64, curveBidirectional bool) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.1f %.1f" width="%.0f" height="%.0f">`, width, height, width, height)
	sb.WriteString("\n")
	sb.WriteString(`  <rect width="100%" height="100%" fill="#ffffff"/>` + "\n")

	// Detect bidirectional pairs so forward & backward edges curve cleanly apart
	edgeExists := make(map[string]bool, len(edges))
	for _, e := range edges {
		edgeExists[e.From+"->"+e.To] = true
	}

	// edges first, underneath nodes
	for _, e := range edges {
		p1, ok1 := pos[e.From]
		p2, ok2 := pos[e.To]
		if !ok1 || !ok2 {
			continue
		}

		// Self-loop above the node
		if e.From == e.To {
			drawSelfLoop(&sb, p1[0], p1[1], radius, e.Label, e.Directed)
			continue
		}

		dx := p2[0] - p1[0]
		dy := p2[1] - p1[1]
		dist := math.Hypot(dx, dy)
		if dist < 1 {
			continue
		}

		hasReverse := curveBidirectional && edgeExists[e.To+"->"+e.From]
		// For long jumps across a horizontal chain (e.g. state 0 -> state 2), arch higher so it clears intermediate nodes
		isLongJump := curveBidirectional && math.Abs(dy) < 1 && dist > 150

		if hasReverse || isLongJump {
			curveOffset := 30.0
			if isLongJump {
				curveOffset = math.Min(68, dist*0.24)
			}
			// Unit normal pointing left of travel direction (so left-to-right arcs UP, right-to-left arcs DOWN)
			nx := dy / dist
			ny := -dx / dist
			mx := (p1[0]+p2[0])/2 + nx*curveOffset
			my := (p1[1]+p2[1])/2 + ny*curveOffset

			// Start/end points trimmed cleanly to circle circumference along initial/final tangents
			sAngle := math.Atan2(my-p1[1], mx-p1[0])
			eAngle := math.Atan2(my-p2[1], mx-p2[0])
			sx := p1[0] + radius*math.Cos(sAngle)
			sy := p1[1] + radius*math.Sin(sAngle)
			ex := p2[0] + (radius+2)*math.Cos(eAngle)
			ey := p2[1] + (radius+2)*math.Sin(eAngle)

			fmt.Fprintf(&sb, `  <path d="M %.1f %.1f Q %.1f %.1f %.1f %.1f" fill="none" stroke="#111111" stroke-width="1.25"/>`+"\n", sx, sy, mx, my, ex, ey)
			if e.Directed {
				// Tangent at t=1 for quadratic Bezier is (ex - mx, ey - my)
				drawArrowhead(&sb, ex, ey, math.Atan2(ey-my, ex-mx))
			}
			if e.Label != "" {
				// Midpoint of quadratic Bezier at t=0.5, nudged slightly outward
				lx := 0.25*sx + 0.5*mx + 0.25*ex + nx*13
				ly := 0.25*sy + 0.5*my + 0.25*ey + ny*13
				drawEdgeLabel(&sb, lx, ly, e.Label)
			}
		} else {
			ux := dx / dist
			uy := dy / dist
			sx := p1[0] + ux*radius
			sy := p1[1] + uy*radius
			trimEnd := radius
			if e.Directed {
				trimEnd = radius + 2
			}
			ex := p2[0] - ux*trimEnd
			ey := p2[1] - uy*trimEnd

			fmt.Fprintf(&sb, `  <line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#111111" stroke-width="1.25"/>`+"\n", sx, sy, ex, ey)
			if e.Directed {
				drawArrowhead(&sb, ex, ey, math.Atan2(dy, dx))
			}
			if e.Label != "" {
				nx := dy / dist
				ny := -dx / dist
				lx := (sx+ex)/2 + nx*12
				ly := (sy+ey)/2 + ny*12
				drawEdgeLabel(&sb, lx, ly, e.Label)
			}
		}
	}

	// nodes on top
	for _, nd := range nodes {
		p := pos[nd.ID]
		label := formatSVGMathLabel(nd.Label)
		if len([]rune(label)) <= 4 {
			fmt.Fprintf(&sb, `  <circle cx="%.1f" cy="%.1f" r="%.1f" fill="#ffffff" stroke="#111111" stroke-width="1.4"/>`+"\n", p[0], p[1], radius)
		} else {
			boxW := math.Max(radius*2.2, float64(len([]rune(label)))*7.6+18)
			boxH := 32.0
			fmt.Fprintf(&sb, `  <rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="2" fill="#ffffff" stroke="#111111" stroke-width="1.4"/>`+"\n", p[0]-boxW/2, p[1]-boxH/2, boxW, boxH)
		}
		fmt.Fprintf(&sb, `  <text x="%.1f" y="%.1f" text-anchor="middle" dominant-baseline="central" font-family="Georgia, 'Times New Roman', serif" font-size="13" fill="#111111">%s</text>`+"\n", p[0], p[1], html.EscapeString(label))
	}

	sb.WriteString("</svg>\n")
	return sb.String()
}

func drawSelfLoop(sb *strings.Builder, cx, cy, radius float64, label string, directed bool) {
	sx := cx - radius*0.55
	sy := cy - radius*0.84
	ex := cx + radius*0.55
	ey := cy - radius*0.84
	c1x, c1y := cx-radius*1.45, cy-radius*2.65
	c2x, c2y := cx+radius*1.45, cy-radius*2.65
	fmt.Fprintf(sb, `  <path d="M %.1f %.1f C %.1f %.1f %.1f %.1f %.1f %.1f" fill="none" stroke="#111111" stroke-width="1.25"/>`+"\n", sx, sy, c1x, c1y, c2x, c2y, ex, ey)
	if directed {
		drawArrowhead(sb, ex, ey, math.Atan2(ey-c2y, ex-c2x))
	}
	if label != "" {
		drawEdgeLabel(sb, cx, cy-radius*2.35, label)
	}
}

func drawArrowhead(sb *strings.Builder, tipX, tipY, angle float64) {
	const (
		arrowLen   = 8.5
		arrowWidth = 3.6
	)
	bx := tipX - arrowLen*math.Cos(angle)
	by := tipY - arrowLen*math.Sin(angle)
	p1x := bx - arrowWidth*math.Sin(angle)
	p1y := by + arrowWidth*math.Cos(angle)
	p2x := bx + arrowWidth*math.Sin(angle)
	p2y := by - arrowWidth*math.Cos(angle)
	fmt.Fprintf(sb, `  <polygon points="%.1f,%.1f %.1f,%.1f %.1f,%.1f" fill="#111111"/>`+"\n", tipX, tipY, p1x, p1y, p2x, p2y)
}

func drawEdgeLabel(sb *strings.Builder, x, y float64, raw string) {
	label := formatSVGMathLabel(raw)
	// white halo behind label text
	fmt.Fprintf(sb, `  <text x="%.1f" y="%.1f" text-anchor="middle" dominant-baseline="central" font-family="Georgia, 'Times New Roman', serif" font-style="italic" font-size="12" stroke="#ffffff" stroke-width="4" paint-order="stroke" fill="#111111">%s</text>`+"\n", x, y, html.EscapeString(label))
}

// formatSVGMathLabel renders common LaTeX Greek letters/subscripts cleanly as Unicode for SVG labels.
func formatSVGMathLabel(s string) string {
	s = strings.TrimSpace(strings.Trim(s, "$"))
	replacements := [][2]string{
		{`\lambda`, "λ"}, {`\mu`, "μ"}, {`\alpha`, "α"}, {`\beta`, "β"}, {`\gamma`, "γ"},
		{`\delta`, "δ"}, {`\epsilon`, "ε"}, {`\theta`, "θ"}, {`\pi`, "π"}, {`\sigma`, "σ"},
		{`\tau`, "τ"}, {`\phi`, "φ"}, {`\omega`, "ω"}, {`\infty`, "∞"}, {`\rightarrow`, "→"},
		{`\to`, "→"}, {`\le`, "≤"}, {`\ge`, "≥"}, {`\neq`, "≠"}, {`\pm`, "±"}, {`\cdot`, "·"},
		{"_0", "₀"}, {"_1", "₁"}, {"_2", "₂"}, {"_3", "₃"}, {"_4", "₄"}, {"_5", "₅"},
		{"_6", "₆"}, {"_7", "₇"}, {"_8", "₈"}, {"_9", "₉"}, {"_n", "ₙ"}, {"_i", "ᵢ"}, {"_k", "ₖ"},
		{"_{n-1}", "ₙ₋₁"}, {"_{n+1}", "ₙ₊₁"}, {"_{i+1}", "ᵢ₊₁"}, {"_{i-1}", "ᵢ₋₁"},
	}
	for _, p := range replacements {
		s = strings.ReplaceAll(s, p[0], p[1])
	}
	s = strings.ReplaceAll(s, "{", "")
	s = strings.ReplaceAll(s, "}", "")
	return strings.TrimSpace(s)
}

var (
	reSVGScriptTag  = regexp.MustCompile(`(?is)<(script|foreignObject|iframe|object|embed)[^>]*>.*?</(script|foreignObject|iframe|object|embed)>`)
	reSVGEventAttr  = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*')`)
	reSVGJSProto    = regexp.MustCompile(`(?i)(href|xlink:href)\s*=\s*["']\s*javascript:[^"']*["']`)
	reSVGXmlnsCheck = regexp.MustCompile(`(?i)\bxmlns\s*=`)
)

// SanitizeSVG validates XML structure and strips unsafe elements/attributes.
func SanitizeSVG(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	start := strings.Index(strings.ToLower(s), "<svg")
	end := strings.LastIndex(strings.ToLower(s), "</svg>")
	if start == -1 || end == -1 || end <= start {
		return "", false
	}
	s = s[start : end+len("</svg>")]

	s = reSVGScriptTag.ReplaceAllString(s, "")
	s = reSVGEventAttr.ReplaceAllString(s, "")
	s = reSVGJSProto.ReplaceAllString(s, "")

	// Ensure xmlns attribute is present (required by Typst usvg loader)
	if !reSVGXmlnsCheck.MatchString(s) {
		s = strings.Replace(s, "<svg", `<svg xmlns="http://www.w3.org/2000/svg"`, 1)
	}

	// Verify well-formed XML so Typst never errors on malformed SVG
	dec := xml.NewDecoder(bytes.NewBufferString(s))
	for {
		if _, err := dec.Token(); err != nil {
			if err == io.EOF {
				break
			}
			return "", false
		}
	}

	return s, true
}
