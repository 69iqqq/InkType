import type { DocumentBlock, DocumentBlockContent } from "../api";
import { DIRECTIVE_RE, makeBlockId, parseAttrs } from "./shared";

export function blocksToLatex(blocks: DocumentBlock[]): string {
  if (!blocks || blocks.length === 0) return "";

  const chunks: string[] = [];

  for (const block of blocks) {
    const text = (block.content?.text || "").trim();
    const boxed = Boolean(block.content?.boxed);

    switch (block.type) {
      case "heading":
      case "h1":
      case "h2":
      case "h3": {
        const level =
          block.type === "h2"
            ? 2
            : block.type === "h3"
            ? 3
            : Math.min(3, Math.max(1, Number(block.content?.level || 1)));
        const cmd =
          level === 1 ? "section" : level === 2 ? "subsection" : "subsubsection";
        chunks.push(`\\${cmd}{${text}}`);
        break;
      }

      case "equation": {
        if (boxed) {
          chunks.push(`\\[\n  \\boxed{${text}}\n\\]`);
        } else {
          chunks.push(`\\[\n  ${text}\n\\]`);
        }
        break;
      }

      case "list": {
        const ordered = Boolean(block.content?.ordered);
        const env = ordered ? "enumerate" : "itemize";
        const items =
          Array.isArray(block.content?.items) && block.content.items.length > 0
            ? block.content.items
            : text.split("\n").filter((l) => l.trim().length > 0);
        const body = items
          .map((item) => `  \\item ${item.trim().replace(/^[-*•+]\s*/, "")}`)
          .join("\n");
        chunks.push(`\\begin{${env}}\n${body}\n\\end{${env}}`);
        break;
      }

      case "quote": {
        chunks.push(`\\begin{quote}\n  ${text.replace(/\n/g, "\n  ")}\n\\end{quote}`);
        break;
      }

      case "callout": {
        const kind = (block.content?.kind || "note").toLowerCase();
        const title = block.content?.title ? `[${block.content.title}]` : "";
        chunks.push(`\\begin{${kind}}${title}\n  ${text.replace(/\n/g, "\n  ")}\n\\end{${kind}}`);
        break;
      }

      case "code": {
        const lang = block.content?.language;
        const opt = lang ? `[language=${lang}]` : "";
        chunks.push(`\\begin{lstlisting}${opt}\n${block.content?.text || ""}\n\\end{lstlisting}`);
        break;
      }

      case "diagram":
      case "graph":
      case "table": {
        const title = block.content?.title || "";
        const lines = [`% @block[id=${block.id}, type=${block.type}] ${title}`.trimEnd()];
        if (text) {
          lines.push(`\\caption{${text}}`);
        }
        chunks.push(lines.join("\n"));
        break;
      }

      default: {
        if (boxed) {
          chunks.push(`\\fbox{${text}}`);
        } else if (text) {
          chunks.push(text);
        }
        break;
      }
    }
  }

  return chunks.join("\n\n");
}

export function parseLatexToBlocks(
  source: string,
  originalBlocks: DocumentBlock[],
  pageNumber = 1
): DocumentBlock[] {
  const byId = new Map<string, DocumentBlock>();
  for (const b of originalBlocks) {
    if (b.id) byId.set(b.id, b);
  }

  const normalized = source.replace(/\r\n/g, "\n").trim();
  if (!normalized) return [];

  const segments = splitSmartLatexSegments(normalized);
  const result: DocumentBlock[] = [];
  const prefix = `p${pageNumber}`;

  for (const rawSeg of segments) {
    const seg = rawSeg.trim();
    if (!seg) continue;

    if (seg.startsWith("%")) {
      const firstNl = seg.indexOf("\n");
      const firstLine = (firstNl === -1 ? seg : seg.slice(0, firstNl))
        .replace(/^%\s*/, "")
        .trim();
      const rest = firstNl === -1 ? "" : seg.slice(firstNl + 1).trim();
      const m = firstLine.match(DIRECTIVE_RE);
      if (m) {
        const attrs = parseAttrs(m[1]);
        const titleOverride = m[2]?.trim();
        const existing = attrs.id ? byId.get(attrs.id) : undefined;
        if (existing) {
          const capMatch = rest.match(/^\\caption\{([\s\S]*)\}$/);
          const captionText = capMatch ? capMatch[1].trim() : rest;
          const nextContent: DocumentBlockContent = {
            ...(existing.content || {}),
            text: captionText || existing.content?.text,
          };
          if (titleOverride) nextContent.title = titleOverride;
          result.push({ ...existing, confidence: 1.0, content: nextContent });
          continue;
        }
      }
    }

    const secMatch = seg.match(/^\\(sub)*section\*?\{([\s\S]*)\}$/);
    if (secMatch && !seg.includes("\n")) {
      const level = seg.startsWith("\\subsubsection")
        ? 3
        : seg.startsWith("\\subsection")
        ? 2
        : 1;
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "heading",
        confidence: 1.0,
        content: { level, text: secMatch[2].trim() },
      });
      continue;
    }

    const displayMath =
      seg.match(/^\\\[\s*([\s\S]*?)\s*\\\]$/) ||
      seg.match(/^\$\$\s*([\s\S]*?)\s*\$\$$/) ||
      seg.match(/^\\begin\{(?:equation|align)\*?\}\s*([\s\S]*?)\s*\\end\{(?:equation|align)\*?\}$/);
    if (displayMath) {
      let expr = displayMath[1].trim();
      let boxed = false;
      const boxInner = expr.match(/^\\boxed\{([\s\S]*)\}$/);
      if (boxInner) {
        boxed = true;
        expr = boxInner[1].trim();
      }
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "equation",
        confidence: 1.0,
        content: { text: expr, ...(boxed ? { boxed: true } : {}) },
      });
      continue;
    }

    const listMatch = seg.match(
      /^\\begin\{(itemize|enumerate)\}\s*([\s\S]*?)\s*\\end\{\1\}$/
    );
    if (listMatch) {
      const ordered = listMatch[1] === "enumerate";
      const items = listMatch[2]
        .split(/\\item\b/)
        .map((s) => s.trim())
        .filter(Boolean);
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "list",
        confidence: 1.0,
        content: { ordered, items, text: items.join("\n") },
      });
      continue;
    }

    const quoteMatch = seg.match(/^\\begin\{quote\}\s*([\s\S]*?)\s*\\end\{quote\}$/);
    if (quoteMatch) {
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "quote",
        confidence: 1.0,
        content: { text: quoteMatch[1].replace(/^\s{1,2}/gm, "").trim() },
      });
      continue;
    }

    const codeMatch = seg.match(
      /^\\begin\{(?:lstlisting|verbatim)\}(?:\[language=([^\]]*)\])?\n?([\s\S]*?)\n?\\end\{(?:lstlisting|verbatim)\}$/
    );
    if (codeMatch) {
      const lang = codeMatch[1]?.trim() || "";
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "code",
        confidence: 1.0,
        content: { text: codeMatch[2], ...(lang ? { language: lang } : {}) },
      });
      continue;
    }

    const envMatch = seg.match(
      /^\\begin\{([a-zA-Z]+)\}(?:\[([^\]]*)\])?\s*([\s\S]*?)\s*\\end\{\1\}$/
    );
    if (envMatch) {
      const kind = envMatch[1].toLowerCase();
      const title = envMatch[2]?.trim() || "";
      const body = envMatch[3].replace(/^\s{1,2}/gm, "").trim();
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "callout",
        confidence: 1.0,
        content: { kind, ...(title ? { title } : {}), text: body },
      });
      continue;
    }

    const fboxMatch = seg.match(/^\\fbox\{([\s\S]*)\}$/);
    if (fboxMatch) {
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "paragraph",
        confidence: 1.0,
        content: { text: fboxMatch[1].trim(), boxed: true },
      });
      continue;
    }

    result.push({
      id: makeBlockId(prefix, result.length),
      type: "paragraph",
      confidence: 1.0,
      content: { text: seg },
    });
  }

  return result;
}

function splitSmartLatexSegments(text: string): string[] {
  const lines = text.split("\n");
  const out: string[] = [];
  let buf: string[] = [];
  let envDepth = 0;
  let inDisplayBracket = false;

  for (const line of lines) {
    const trimmed = line.trim();
    if (trimmed.startsWith("\\begin{")) envDepth++;
    if (trimmed.startsWith("\\[")) inDisplayBracket = true;

    if (envDepth === 0 && !inDisplayBracket && trimmed === "") {
      if (buf.length > 0) {
        out.push(buf.join("\n"));
        buf = [];
      }
    } else {
      buf.push(line);
    }

    if (trimmed.endsWith("\\end{") || /\\end\{[^}]+\}$/.test(trimmed)) {
      envDepth = Math.max(0, envDepth - 1);
    }
    if (trimmed.endsWith("\\]")) {
      inDisplayBracket = false;
    }
  }

  if (buf.length > 0) out.push(buf.join("\n"));
  return out;
}
