export const DIRECTIVE_RE = /^@block\[([^\]]+)\]\s*(.*)$/;

export function parseAttrs(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const part of raw.split(",")) {
    const eq = part.indexOf("=");
    if (eq > 0) {
      const k = part.slice(0, eq).trim();
      const v = part.slice(eq + 1).trim();
      if (k) out[k] = v;
    }
  }
  return out;
}

export function makeBlockId(pagePrefix: string, idx: number): string {
  return `${pagePrefix}-b${idx + 1}`;
}
