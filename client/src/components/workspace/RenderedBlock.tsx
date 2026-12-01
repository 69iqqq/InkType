"use client";

import React from "react";
import type { DocumentBlock } from "../../lib/api";

function renderRichInline(text: string): React.ReactNode {
  const parts = text.split(/(\*\*[^*]+\*\*|\*[^*]+\*|`[^`]+`|\$[^$\n]+\$)/g);
  return parts.map((part, i) => {
    if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
      return (
        <strong key={i} className="font-bold text-foreground">
          {part.slice(2, -2)}
        </strong>
      );
    }
    if (part.startsWith("*") && part.endsWith("*") && part.length > 2) {
      return (
        <em key={i} className="italic">
          {part.slice(1, -1)}
        </em>
      );
    }
    if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      return (
        <code key={i} className="px-1 py-0.5 bg-sidebar border border-border text-[12px] font-mono">
          {part.slice(1, -1)}
        </code>
      );
    }
    if (part.startsWith("$") && part.endsWith("$") && part.length > 2) {
      return (
        <span key={i} className="px-1 py-0.5 bg-sidebar/80 font-mono text-[13px] text-foreground">
          {part.slice(1, -1)}
        </span>
      );
    }
    return <React.Fragment key={i}>{part}</React.Fragment>;
  });
}

export function RenderedBlock({
  block,
  highlightLowConfidence,
  editing,
  draftText,
  onStartEdit,
  onDraftChange,
  onSaveEdit,
  onCancelEdit,
  saving,
}: {
  block: DocumentBlock;
  highlightLowConfidence: boolean;
  editing: boolean;
  draftText: string;
  onStartEdit: () => void;
  onDraftChange: (v: string) => void;
  onSaveEdit: () => void;
  onCancelEdit: () => void;
  saving: boolean;
}) {
  const text = block.content?.text || "";
  const isLowConfidence =
    highlightLowConfidence && block.confidence !== undefined && block.confidence < 0.8;

  if (editing) {
    return (
      <div className="mb-5 p-3 border-2 border-foreground bg-sidebar/60">
        <div className="flex items-center justify-between mb-2 text-[10px] uppercase tracking-wider text-secondary font-bold">
          <span>Editing {block.type}</span>
          {block.confidence !== undefined && (
            <span>AI Confidence: {Math.round(block.confidence * 100)}%</span>
          )}
        </div>
        <textarea
          value={draftText}
          onChange={(e) => onDraftChange(e.target.value)}
          rows={Math.min(8, Math.max(2, draftText.split("\n").length + 1))}
          autoFocus
          className="w-full p-2 text-xs bg-background border border-border focus:border-foreground focus:outline-none font-mono leading-relaxed"
        />
        <div className="flex items-center justify-end gap-2 mt-2">
          <button
            type="button"
            disabled={saving}
            onClick={onCancelEdit}
            className="px-2.5 py-1 text-[11px] text-secondary hover:text-foreground border border-border"
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={saving}
            onClick={onSaveEdit}
            className="px-3 py-1 text-[11px] font-bold bg-foreground text-background hover:opacity-90 disabled:opacity-50"
          >
            {saving ? "Saving..." : "Save & Recompile"}
          </button>
        </div>
      </div>
    );
  }

  const wrapperClass = `group relative rounded-sm transition-colors cursor-pointer ${
    isLowConfidence
      ? "bg-amber-500/15 border-l-2 border-amber-500 pl-3 py-1 hover:bg-amber-500/20"
      : "hover:bg-hover/60 px-1 -mx-1"
  }`;

  const renderInner = () => {
    const isBoxed = Boolean(block.content?.boxed);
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
            : Number(block.content?.level || 1);
        if (level === 1) {
          return <h1 className="text-2xl font-bold tracking-tight mb-5">{renderRichInline(text)}</h1>;
        }
        if (level === 2) {
          return <h2 className="text-lg font-bold tracking-tight mb-4 mt-2">{renderRichInline(text)}</h2>;
        }
        return <h3 className="text-base font-bold mb-3 mt-1">{renderRichInline(text)}</h3>;
      }
      case "equation":
        return (
          <div
            className={`my-5 px-4 py-3 text-center font-mono text-sm overflow-x-auto ${
              isBoxed
                ? "bg-sidebar border-2 border-foreground shadow-xs"
                : "bg-sidebar border border-border"
            }`}
          >
            {text}
          </div>
        );
      case "code":
        return (
          <div className="my-5 border border-border bg-sidebar overflow-hidden">
            {block.content?.language && (
              <div className="px-3 py-1 border-b border-border text-[10px] uppercase tracking-widest text-secondary font-bold">
                {block.content.language}
              </div>
            )}
            <pre className="p-3 text-xs overflow-x-auto leading-relaxed">
              <code>{text}</code>
            </pre>
          </div>
        );
      case "list": {
        const ordered = Boolean(block.content?.ordered);
        const rawItems =
          Array.isArray(block.content?.items) && block.content.items.length > 0
            ? block.content.items
            : text.split("\n").filter((l) => l.trim().length > 0);
        const ListTag = ordered ? "ol" : "ul";
        return (
          <ListTag
            className={`${
              ordered ? "list-decimal" : "list-disc"
            } pl-5 mb-5 space-y-1.5 text-sm leading-relaxed`}
          >
            {rawItems.map((raw, i) => {
              const leadingSpaces = raw.length - raw.trimStart().length;
              const indentLevel = Math.min(3, Math.floor(leadingSpaces / 2));
              const clean = raw.trim().replace(/^[-*•]\s*/, "");
              return (
                <li
                  key={i}
                  style={indentLevel > 0 ? { marginLeft: `${indentLevel * 1.25}rem` } : undefined}
                  className={indentLevel > 0 ? "list-[circle]" : undefined}
                >
                  {renderRichInline(clean)}
                </li>
              );
            })}
          </ListTag>
        );
      }
      case "quote":
        return (
          <blockquote className="my-5 pl-4 border-l-2 border-foreground/60 italic text-sm text-secondary leading-relaxed">
            {renderRichInline(text)}
          </blockquote>
        );
      case "callout": {
        const kind = (block.content?.kind || "note").toLowerCase();
        const kindLabel =
          kind === "summary"
            ? "Key Takeaways"
            : kind.charAt(0).toUpperCase() + kind.slice(1);
        const title = block.content?.title ? `${kindLabel} — ${block.content.title}` : kindLabel;
        return (
          <div className="my-5 p-4 bg-sidebar border border-border border-l-4 border-l-foreground">
            <div className="text-[11px] font-bold uppercase tracking-wider text-foreground mb-1.5">
              {title}
            </div>
            <p className="text-sm leading-relaxed whitespace-pre-wrap text-foreground/90">
              {renderRichInline(text)}
            </p>
          </div>
        );
      }
      case "diagram": {
        const dTitle = block.content?.title || "Diagram";
        const steps = Array.isArray(block.content?.steps) ? block.content.steps : [];
        return (
          <div className="my-5 p-4 bg-sidebar border border-border">
            <div className="text-[11px] font-bold uppercase tracking-wider text-secondary mb-3 text-center">
              {dTitle}
            </div>
            {steps.length > 0 && (
              <div className="flex flex-wrap items-center justify-center gap-2 mb-3">
                {steps.map((step, i) => (
                  <React.Fragment key={i}>
                    <span className="px-3 py-1.5 bg-background border border-foreground text-xs font-medium">
                      {renderRichInline(step)}
                    </span>
                    {i < steps.length - 1 && (
                      <span className="text-xs font-bold text-secondary">→</span>
                    )}
                  </React.Fragment>
                ))}
              </div>
            )}
            {text && (
              <p className="text-xs text-secondary leading-relaxed text-center">
                {renderRichInline(text)}
              </p>
            )}
          </div>
        );
      }
      case "table": {
        const headers = Array.isArray(block.content?.headers) ? block.content.headers : [];
        const rows = Array.isArray(block.content?.rows) ? block.content.rows : [];
        if (headers.length > 0 || rows.length > 0) {
          return (
            <div className="my-5 overflow-x-auto">
              <table className="w-full border-collapse border border-border text-xs">
                {headers.length > 0 && (
                  <thead className="bg-sidebar">
                    <tr>
                      {headers.map((h, i) => (
                        <th key={i} className="border border-border px-2.5 py-1.5 text-left font-bold">
                          {renderRichInline(h)}
                        </th>
                      ))}
                    </tr>
                  </thead>
                )}
                <tbody>
                  {rows.map((row, ri) => (
                    <tr key={ri}>
                      {row.map((cell, ci) => (
                        <td key={ci} className="border border-border px-2.5 py-1.5">
                          {renderRichInline(cell)}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          );
        }
        return <p className="mb-5 leading-relaxed text-sm">{renderRichInline(text)}</p>;
      }
      default:
        return isBoxed ? (
          <div className="my-5 p-3.5 bg-sidebar border-2 border-foreground text-sm leading-relaxed whitespace-pre-wrap">
            {renderRichInline(text)}
          </div>
        ) : (
          <p className="mb-5 leading-relaxed text-sm whitespace-pre-wrap">
            {renderRichInline(text)}
          </p>
        );
    }
  };

  return (
    <div
      className={wrapperClass}
      onClick={onStartEdit}
      title={
        isLowConfidence
          ? `Low confidence (${Math.round((block.confidence || 0) * 100)}%) — click to edit`
          : "Click to edit block"
      }
    >
      {renderInner()}
      <span className="opacity-0 group-hover:opacity-100 transition-opacity absolute top-1 right-1 text-[10px] font-bold uppercase tracking-wider bg-background border border-border px-1.5 py-0.5 text-secondary">
        Edit
      </span>
    </div>
  );
}
