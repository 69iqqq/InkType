import type { DocumentBlock, DocumentBlockContent } from "../api";
import { DIRECTIVE_RE, makeBlockId, parseAttrs } from "./shared";

export function blocksToTypst(blocks: DocumentBlock[]): string {
  if (!blocks || blocks.length === 0) return "";

  const chunks: string[] = [];

  for (const block of blocks) {
    if (typeof block.content?.raw_typst === "string" && block.content.raw_typst.trim()) {
      chunks.push(block.content.raw_typst.trim());
      continue;
    }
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
            : Math.min(4, Math.max(1, Number(block.content?.level || 1)));
        chunks.push(`${"=".repeat(level)} ${text}`);
        break;
      }

      case "equation": {
        const expr = (block.content?.typst || text).trim();
        if (boxed) {
          chunks.push(`#box[\n  $ ${expr} $\n]`);
        } else {
          chunks.push(`$ ${expr} $`);
        }
        break;
      }

      case "list": {
        const ordered = Boolean(block.content?.ordered);
        const items =
          Array.isArray(block.content?.items) && block.content.items.length > 0
            ? block.content.items
            : text.split("\n").filter((l) => l.trim().length > 0);
        const marker = ordered ? "+" : "-";
        chunks.push(
          items
            .map((item) => `${marker} ${item.trim().replace(/^[-*•+]\s*/, "")}`)
            .join("\n")
        );
        break;
      }

      case "quote": {
        chunks.push(`#quote[\n  ${text.replace(/\n/g, "\n  ")}\n]`);
        break;
      }

      case "callout": {
        const kind = (block.content?.kind || "note").toLowerCase();
        const title = block.content?.title || "";
        const header = title ? `${kind}: ${title}` : kind;
        chunks.push(`#callout("${header}")[\n  ${text.replace(/\n/g, "\n  ")}\n]`);
        break;
      }

      case "code": {
        const lang = block.content?.language || "";
        chunks.push(`\`\`\`${lang}\n${block.content?.text || ""}\n\`\`\``);
        break;
      }

      case "diagram":
      case "graph":
      case "table": {
        const title = block.content?.title || "";
        const headerAttrs = `id=${block.id}, type=${block.type}`;
        const lines = [`// @block[${headerAttrs}] ${title}`.trimEnd()];
        if (text) {
          lines.push(text);
        }
        chunks.push(lines.join("\n"));
        break;
      }

      default: {
        if (boxed) {
          chunks.push(`#box[\n  ${text}\n]`);
        } else if (text) {
          chunks.push(text);
        }
        break;
      }
    }
  }

  return chunks.join("\n\n");
}

export function parseTypstToBlocks(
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

  const segments = splitSmartSegments(normalized);
  const result: DocumentBlock[] = [];
  const prefix = `p${pageNumber}`;

  for (const rawSeg of segments) {
    const seg = rawSeg.trim();
    if (!seg) continue;

    if (seg.startsWith("//")) {
      const firstNewline = seg.indexOf("\n");
      const firstLine = (firstNewline === -1 ? seg : seg.slice(0, firstNewline))
        .replace(/^\/\/\s*/, "")
        .trim();
      const rest = firstNewline === -1 ? "" : seg.slice(firstNewline + 1).trim();
      const m = firstLine.match(DIRECTIVE_RE);
      if (m) {
        const attrs = parseAttrs(m[1]);
        const titleOverride = m[2]?.trim();
        const existing = attrs.id ? byId.get(attrs.id) : undefined;
        if (existing) {
          const nextContent: DocumentBlockContent = {
            ...(existing.content || {}),
            text: rest || existing.content?.text,
          };
          if (titleOverride) nextContent.title = titleOverride;
          result.push({ ...existing, confidence: 1.0, content: nextContent });
          continue;
        }
      }
    }

    if (seg.startsWith("```") && seg.endsWith("```") && seg.length >= 6) {
      const firstNl = seg.indexOf("\n");
      const lang = firstNl > 3 ? seg.slice(3, firstNl).trim() : "";
      const codeBody =
        firstNl !== -1 ? seg.slice(firstNl + 1, -3).replace(/\n$/, "") : "";
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "code",
        confidence: 1.0,
        content: { text: codeBody, ...(lang ? { language: lang } : {}) },
      });
      continue;
    }

    const headingMatch = seg.match(/^(=+)\s+([\s\S]+)$/);
    if (headingMatch && !seg.includes("\n")) {
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "heading",
        confidence: 1.0,
        content: {
          level: Math.min(4, headingMatch[1].length),
          text: headingMatch[2].trim(),
        },
      });
      continue;
    }

    const boxMatch = seg.match(/^#box\[\s*([\s\S]*?)\s*\]$/);
    if (boxMatch) {
      const inner = boxMatch[1].trim();
      if (inner.startsWith("$") && inner.endsWith("$") && inner.length >= 2) {
        const mathInner = inner.slice(1, -1).trim();
        result.push({
          id: makeBlockId(prefix, result.length),
          type: "equation",
          confidence: 1.0,
          content: { text: mathInner, typst: mathInner, boxed: true },
        });
      } else {
        result.push({
          id: makeBlockId(prefix, result.length),
          type: "paragraph",
          confidence: 1.0,
          content: { text: inner, boxed: true },
        });
      }
      continue;
    }

    const quoteMatch = seg.match(/^#quote(?:\([^)]*\))?\[\s*([\s\S]*?)\s*\]$/);
    if (quoteMatch) {
      const body = quoteMatch[1]
        .split("\n")
        .map((l) => l.replace(/^\s{1,2}/, ""))
        .join("\n")
        .trim();
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "quote",
        confidence: 1.0,
        content: { text: body },
      });
      continue;
    }

    const calloutMatch = seg.match(/^#callout\("([^"]*)"\)\[\s*([\s\S]*?)\s*\]$/);
    if (calloutMatch) {
      const header = calloutMatch[1].trim();
      const colonIdx = header.indexOf(":");
      const kind = (colonIdx !== -1 ? header.slice(0, colonIdx) : header).trim() || "note";
      const title = colonIdx !== -1 ? header.slice(colonIdx + 1).trim() : "";
      const body = calloutMatch[2]
        .split("\n")
        .map((l) => l.replace(/^\s{1,2}/, ""))
        .join("\n")
        .trim();
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "callout",
        confidence: 1.0,
        content: { kind, ...(title ? { title } : {}), text: body },
      });
      continue;
    }

    if (seg.startsWith("$") && seg.endsWith("$") && seg.length > 2) {
      const inner = seg.slice(1, -1).trim();
      if (!inner.includes("$")) {
        result.push({
          id: makeBlockId(prefix, result.length),
          type: "equation",
          confidence: 1.0,
          content: { text: inner, typst: inner },
        });
        continue;
      }
    }

    if (/^#[a-zA-Z_]/.test(seg)) {
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "paragraph",
        confidence: 1.0,
        content: { text: seg, raw_typst: seg },
      });
      continue;
    }

    const lines = seg.split("\n");
    if (lines.every((l) => /^\s*[-+*]\s+/.test(l))) {
      const ordered = /^\s*\+\s+/.test(lines[0]);
      const items = lines.map((l) => l.replace(/^\s*[-+*]\s+/, "").trim()).filter(Boolean);
      result.push({
        id: makeBlockId(prefix, result.length),
        type: "list",
        confidence: 1.0,
        content: { ordered, items, text: items.join("\n") },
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

function splitSmartSegments(text: string): string[] {
  const lines = text.split("\n");
  const out: string[] = [];
  let buf: string[] = [];
  let inCodeFence = false;
  let bracketDepth = 0;

  for (const line of lines) {
    const trimmed = line.trim();
    if (trimmed.startsWith("```")) {
      inCodeFence = !inCodeFence;
      buf.push(line);
      continue;
    }

    if (!inCodeFence) {
      for (const ch of line) {
        if (ch === "[") bracketDepth++;
        else if (ch === "]") bracketDepth = Math.max(0, bracketDepth - 1);
      }
    }

    if (!inCodeFence && bracketDepth === 0 && trimmed === "") {
      if (buf.length > 0) {
        out.push(buf.join("\n"));
        buf = [];
      }
    } else {
      buf.push(line);
    }
  }

  if (buf.length > 0) out.push(buf.join("\n"));
  return out;
}
