package render

import (
	"fmt"
	"regexp"
	"strings"
)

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

func FormatTypstProseWithInlineMath(input string) string {
	type token struct {
		start int
		end   int
		typst string
	}
	var tokens []token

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
		tokens = append(tokens, token{
			start: m[0],
			end:   m[1],
			typst: "`" + input[m[2]:m[3]] + "`",
		})
	}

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
	reFrac       = regexp.MustCompile(`\\frac\{([^{}]+)\}\{([^{}]+)\}`)
	reBinom      = regexp.MustCompile(`\\binom\{([^{}]+)\}\{([^{}]+)\}`)
	reSqrtN      = regexp.MustCompile(`\\sqrt\[([^\[\]]+)\]\{([^{}]+)\}`)
	reSqrt       = regexp.MustCompile(`\\sqrt\{([^{}]+)\}`)
	reText       = regexp.MustCompile(`\\(?:text|textrm|textbf|textit|mathrm|mbox)\{([^{}]+)\}`)
	reOpName     = regexp.MustCompile(`\\operatorname\{([^{}]+)\}`)
	reMathBB     = regexp.MustCompile(`\\mathbb\{([A-Za-z])\}`)
	reMathCal    = regexp.MustCompile(`\\mathcal\{([A-Za-z])\}`)
	reMathBF     = regexp.MustCompile(`\\mathbf\{([^{}]+)\}`)
	reVec        = regexp.MustCompile(`\\vec\{([^{}]+)\}`)
	reHat        = regexp.MustCompile(`\\hat\{([^{}]+)\}`)
	reTilde      = regexp.MustCompile(`\\tilde\{([^{}]+)\}`)
	reDot        = regexp.MustCompile(`\\dot\{([^{}]+)\}`)
	reDDot       = regexp.MustCompile(`\\ddot\{([^{}]+)\}`)
	reBar        = regexp.MustCompile(`\\(?:bar|overline)\{([^{}]+)\}`)
	reCancel     = regexp.MustCompile(`\\cancel\{([^{}]+)\}`)
	reBoxedMath  = regexp.MustCompile(`\\boxed\{([^{}]+)\}`)
	reSubBraces  = regexp.MustCompile(`_\{([^{}]+)\}`)
	reSupBraces  = regexp.MustCompile(`\^\{([^{}]+)\}`)
	reAligned    = regexp.MustCompile(`(?s)\\begin\{aligned?\*?\}(.*?)\\end\{aligned?\*?\}`)
	reBMatrix    = regexp.MustCompile(`(?s)\\begin\{[bpvV]?matrix\}(.*?)\\end\{[bpvV]?matrix\}`)
	reCases      = regexp.MustCompile(`(?s)\\begin\{cases\}(.*?)\\end\{cases\}`)
	reStrayLatex = regexp.MustCompile(`\\([A-Za-z]+)`)
)

// ConvertLatexToTypstMath converts LaTeX math into valid Typst math and sanitizes
// multi-letter identifiers (like `dt` -> `dif t`, unknown words -> `"word"`).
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

	// Normalize raw newlines inside math to spaces (Typst math linebreaks use `\ `)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\n", " ")

	// Protect LaTeX set braces (\{ and \}, \left\{ and \right\}) with sentinels before unwrapping
	// LaTeX argument braces ({...}), since Typst math requires escaped \{ and \} for set braces!
	const (
		openSetBrace  = "\x01LBRACE\x01"
		closeSetBrace = "\x01RBRACE\x01"
	)
	s = strings.ReplaceAll(s, `\left\{`, openSetBrace)
	s = strings.ReplaceAll(s, `\right\}`, closeSetBrace)
	s = strings.ReplaceAll(s, `\{`, openSetBrace)
	s = strings.ReplaceAll(s, `\}`, closeSetBrace)

	// Strip non-semantic LaTeX layout commands
	for _, noise := range []string{
		`\displaystyle`, `\textstyle`, `\scriptstyle`, `\limits`, `\nolimits`,
		`\nonumber`, `\notag`, `\bigl`, `\bigr`, `\Bigl`, `\Bigr`, `\biggl`, `\biggr`,
		`\big`, `\Big`, `\bigg`, `\Bigg`, `\!`,
	} {
		s = strings.ReplaceAll(s, noise, " ")
	}

	// Iteratively unwrap nested brace commands and \frac
	for i := 0; i < 8; i++ {
		prev := s
		s = reSqrtN.ReplaceAllString(s, "root($1, $2)")
		s = reSqrt.ReplaceAllString(s, "sqrt($1)")
		s = reText.ReplaceAllString(s, `"$1"`)
		s = reOpName.ReplaceAllString(s, `op("$1")`)
		s = reMathBB.ReplaceAllString(s, `$1$1`)
		s = reMathCal.ReplaceAllString(s, `cal($1)`)
		s = reMathBF.ReplaceAllString(s, `bold($1)`)
		s = reVec.ReplaceAllString(s, "arrow($1)")
		s = reHat.ReplaceAllString(s, "hat($1)")
		s = reTilde.ReplaceAllString(s, "tilde($1)")
		s = reDot.ReplaceAllString(s, "dot($1)")
		s = reDDot.ReplaceAllString(s, "dot.double($1)")
		s = reBar.ReplaceAllString(s, "overline($1)")
		s = reCancel.ReplaceAllString(s, "cancel($1)")
		s = reBoxedMath.ReplaceAllString(s, "$1")
		s = reBinom.ReplaceAllString(s, "binom($1, $2)")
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
		{`\left.`, ""}, {`\right.`, ""},
		{`\|`, " bar.v.double "},
		{`\cdot`, " dot "}, {`\times`, " times "}, {`\pm`, " plus.minus "}, {`\mp`, " minus.plus "}, {`\star`, " star "}, {`\ast`, " ast "}, {`\circ`, " circ "},
		{`\leq`, " <= "}, {`\le`, " <= "}, {`\geq`, " >= "}, {`\ge`, " >= "}, {`\neq`, " != "}, {`\ne`, " != "},
		{`\approx`, " approx "}, {`\equiv`, " equiv "}, {`\propto`, " prop "}, {`\infty`, " oo "}, {`\sim`, " tilde.op "},
		{`\rightarrow`, " -> "}, {`\to`, " -> "}, {`\Rightarrow`, " => "}, {`\leftarrow`, " <- "}, {`\Leftarrow`, " <= "}, {`\iff`, " <=> "}, {`\mapsto`, " |-> "},
		{`\sum`, " sum "}, {`\prod`, " product "}, {`\int`, " integral "}, {`\oint`, " integral.cont "}, {`\partial`, " diff "},
		{`\nabla`, " nabla "}, {`\forall`, " forall "}, {`\exists`, " exists "}, {`\in`, " in "}, {`\notin`, " in.not "},
		{`\subset`, " subset "}, {`\subseteq`, " subset.eq "}, {`\cup`, " union "}, {`\cap`, " sect "}, {`\emptyset`, " emptyset "},
		{`\cdots`, " dots.c "}, {`\ldots`, " dots "}, {`\dots`, " dots "}, {`\prime`, "'"},
		{`\quad`, " quad "}, {`\qquad`, " wide "}, {`\,`, " "}, {`\;`, " "}, {`\:`, " "}, {`\ `, " "},
		{`\alpha`, " alpha "}, {`\beta`, " beta "}, {`\gamma`, " gamma "}, {`\delta`, " delta "},
		{`\epsilon`, " epsilon "}, {`\varepsilon`, " epsilon.alt "}, {`\zeta`, " zeta "}, {`\eta`, " eta "},
		{`\theta`, " theta "}, {`\vartheta`, " theta.alt "}, {`\iota`, " iota "}, {`\kappa`, " kappa "},
		{`\lambda`, " lambda "}, {`\mu`, " mu "}, {`\nu`, " nu "}, {`\xi`, " xi "},
		{`\pi`, " pi "}, {`\rho`, " rho "}, {`\sigma`, " sigma "}, {`\tau`, " tau "},
		{`\upsilon`, " upsilon "}, {`\phi`, " phi "}, {`\varphi`, " phi.alt "}, {`\chi`, " chi "}, {`\psi`, " psi "}, {`\omega`, " omega "},
		{`\Gamma`, " Gamma "}, {`\Delta`, " Delta "}, {`\Theta`, " Theta "}, {`\Lambda`, " Lambda "},
		{`\Xi`, " Xi "}, {`\Pi`, " Pi "}, {`\Sigma`, " Sigma "}, {`\Phi`, " Phi "}, {`\Psi`, " Psi "}, {`\Omega`, " Omega "},
		{`\sin`, " sin "}, {`\cos`, " cos "}, {`\tan`, " tan "}, {`\csc`, " csc "}, {`\sec`, " sec "}, {`\cot`, " cot "},
		{`\sinh`, " sinh "}, {`\cosh`, " cosh "}, {`\tanh`, " tanh "}, {`\arcsin`, " arcsin "}, {`\arccos`, " arccos "}, {`\arctan`, " arctan "},
		{`\log`, " log "}, {`\ln`, " ln "}, {`\lim`, " lim "}, {`\exp`, " exp "}, {`\det`, " det "}, {`\min`, " min "}, {`\max`, " max "},
		{`\sup`, " sup "}, {`\inf`, " inf "}, {`\Pr`, " Pr "}, {`\deg`, " deg "}, {`\gcd`, " gcd "}, {`\dim`, " dim "}, {`\ker`, " ker "},
		{`\\`, " \\ "},
	}
	for _, pair := range replacements {
		s = strings.ReplaceAll(s, pair[0], pair[1])
	}

	// Remove any remaining unrecognized LaTeX backslash commands (e.g. \foo -> foo)
	s = reStrayLatex.ReplaceAllString(s, ` $1 `)

	// Convert any leftover bare LaTeX grouping braces `{` / `}` into parentheses so Typst never sees code blocks in math
	s = strings.ReplaceAll(s, "{", "(")
	s = strings.ReplaceAll(s, "}", ")")

	// Restore set braces as escaped Typst math braces `\{` and `\}` with surrounding spaces
	s = strings.ReplaceAll(s, openSetBrace, ` \{ `)
	s = strings.ReplaceAll(s, closeSetBrace, ` \} `)

	return sanitizeTypstMathIdentifiers(s)
}

var typstMathBuiltins = map[string]bool{
	"sin": true, "cos": true, "tan": true, "csc": true, "sec": true, "cot": true,
	"sinh": true, "cosh": true, "tanh": true, "arcsin": true, "arccos": true, "arctan": true,
	"log": true, "ln": true, "exp": true, "lim": true, "limsup": true, "liminf": true,
	"sup": true, "inf": true, "min": true, "max": true, "det": true, "dim": true,
	"ker": true, "hom": true, "deg": true, "gcd": true, "lcm": true, "mod": true,
	"arg": true, "Pr": true, "sum": true, "product": true, "integral": true,
	"dif": true, "diff": true, "nabla": true, "sqrt": true, "root": true,
	"mat": true, "vec": true, "cases": true, "binom": true, "frac": true,
	"arrow": true, "hat": true, "bar": true, "tilde": true, "dot": true,
	"overline": true, "underline": true, "underbrace": true, "overbrace": true,
	"cancel": true, "bold": true, "italic": true, "upright": true, "cal": true,
	"bb": true, "frak": true, "mono": true, "op": true, "accent": true, "attach": true,
	"limits": true, "scripts": true, "display": true, "inline": true, "lr": true,
	"abs": true, "norm": true, "floor": true, "ceil": true, "round": true,
	"alpha": true, "beta": true, "gamma": true, "delta": true, "epsilon": true,
	"zeta": true, "eta": true, "theta": true, "iota": true, "kappa": true,
	"lambda": true, "mu": true, "nu": true, "xi": true, "omicron": true,
	"pi": true, "rho": true, "sigma": true, "tau": true, "upsilon": true,
	"phi": true, "chi": true, "psi": true, "omega": true,
	"Alpha": true, "Beta": true, "Gamma": true, "Delta": true, "Theta": true,
	"Lambda": true, "Xi": true, "Pi": true, "Sigma": true, "Phi": true, "Psi": true, "Omega": true,
	"oo": true, "infinity": true, "plus": true, "minus": true, "times": true, "div": true,
	"approx": true, "equiv": true, "prop": true, "forall": true, "exists": true,
	"in": true, "not": true, "subset": true, "supset": true, "eq": true,
	"union": true, "sect": true, "and": true, "or": true, "xor": true,
	"dots": true, "quad": true, "wide": true, "space": true, "thin": true, "med": true, "thick": true,
	"ell": true, "hbar": true, "planck": true, "emptyset": true, "nothing": true,
	"RR": true, "NN": true, "ZZ": true, "QQ": true, "CC": true, "EE": true, "PP": true,
	"Re": true, "Im": true, "star": true, "ast": true, "circ": true, "bullet": true,
	"perp": true, "parallel": true, "angle": true, "triangle": true, "square": true,
	"top": true, "bot": true, "vdash": true, "models": true, "mapsto": true,
	"to": true, "implies": true, "iff": true, "because": true, "therefore": true,
	"lt": true, "gt": true, "le": true, "ge": true, "ne": true, "ll": true, "gg": true,
	"sim": true, "simeq": true, "cong": true, "prec": true, "succ": true, "mid": true,
	// Dotted symbol modifiers (e.g. plus.minus, dots.c, epsilon.alt, dot.double, integral.cont, in.not, arrow.r)
	"alt": true, "double": true, "triple": true, "cont": true, "op.c": true,
}

var typstDifferentials = map[string]string{
	"dt": "dif t", "dx": "dif x", "dy": "dif y", "dz": "dif z",
	"du": "dif u", "dv": "dif v", "dw": "dif w", "ds": "dif s",
	"dr": "dif r", "dp": "dif p", "dq": "dif q", "dn": "dif n",
}

var typstShortWords = map[string]bool{
	"if": true, "or": true, "of": true, "on": true, "at": true,
	"by": true, "is": true, "as": true, "no": true, "so": true,
	"we": true, "be": true, "an": true, "up": true,
}

var (
	reSpaceBeforeScript = regexp.MustCompile(`\s+([_^])`)
	reSpaceAfterOpen    = regexp.MustCompile(`\(\s+`)
	reSpaceBeforeClose  = regexp.MustCompile(`\s+\)`)
	reMultiSpace        = regexp.MustCompile(`[ \t]{2,}`)
)

// sanitizeTypstMathIdentifiers rewrites differentials (`dt` -> `dif t`), separates 2-letter
// implicit variable products (`ac` -> `a c`, `PV` -> `P V`), and quotes longer unknown bare
// words (`constant` -> `"constant"`) so Typst renders real math without `unknown variable` errors.
func sanitizeTypstMathIdentifiers(expr string) string {
	var out strings.Builder
	out.Grow(len(expr) + 16)

	inQuotes := false
	n := len(expr)
	for i := 0; i < n; {
		ch := expr[i]
		if ch == '"' {
			inQuotes = !inQuotes
			out.WriteByte(ch)
			i++
			continue
		}
		if inQuotes {
			out.WriteByte(ch)
			i++
			continue
		}

		if isASCIIAlpha(ch) {
			j := i + 1
			for j < n && isASCIIAlpha(expr[j]) {
				j++
			}
			word := expr[i:j]

			// Leave dotted symbol modifiers untouched (e.g. `.alt`, `.c`, `.not`, `.minus`)
			if i > 0 && expr[i-1] == '.' {
				out.WriteString(word)
				i = j
				continue
			}

			if len(word) == 1 {
				out.WriteString(word)
			} else if diffRepl, ok := typstDifferentials[word]; ok {
				out.WriteString(diffRepl)
			} else if typstMathBuiltins[word] {
				out.WriteString(word)
			} else if len(word) == 2 && !typstShortWords[strings.ToLower(word)] {
				// Two-letter math product like `ac`, `PV`, `mc`, `xy` -> `a c`, `P V`, `m c`, `x y`
				out.WriteByte(word[0])
				out.WriteByte(' ')
				out.WriteByte(word[1])
			} else {
				out.WriteByte('"')
				out.WriteString(word)
				out.WriteByte('"')
			}
			i = j
			continue
		}

		out.WriteByte(ch)
		i++
	}

	cleaned := out.String()
	cleaned = reSpaceBeforeScript.ReplaceAllString(cleaned, "$1")
	cleaned = reSpaceAfterOpen.ReplaceAllString(cleaned, "(")
	cleaned = reSpaceBeforeClose.ReplaceAllString(cleaned, ")")
	// Collapse excessive whitespace and strip stray trailing `\` right before closing `$`
	cleaned = reMultiSpace.ReplaceAllString(cleaned, " ")
	cleaned = strings.TrimSpace(cleaned)
	cleaned = strings.TrimRight(cleaned, `\`)
	return strings.TrimSpace(cleaned)
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func escapeBareBracesInMath(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 8)
	for i := 0; i < len(s); i++ {
		if (s[i] == '{' || s[i] == '}') && (i == 0 || s[i-1] != '\\') {
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
