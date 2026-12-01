"use client";

import React, { useState, useRef, useEffect } from "react";
import { DocumentDetail, downloadDocumentFile, fetchMarkdownText } from "../../lib/api";
import type { DocumentTemplate } from "../../lib/preferences";

const TEMPLATES: DocumentTemplate[] = ["book", "academic", "minimal", "modern"];

export function DownloadDropdown({
  documentInfo,
  onToast,
}: {
  documentInfo?: DocumentDetail | null;
  onToast?: (msg: string, type?: "info" | "error") => void;
}) {
  const [open, setOpen] = useState(false);
  const [busyFormat, setBusyFormat] = useState<string | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const handleClickOutside = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") setOpen(false);
    };
    window.addEventListener("mousedown", handleClickOutside);
    window.addEventListener("keydown", handleKeyDown);
    return () => {
      window.removeEventListener("mousedown", handleClickOutside);
      window.removeEventListener("keydown", handleKeyDown);
    };
  }, [open]);

  const isCompleted = documentInfo?.status === "completed";

  const handleDownload = async (format: "pdf" | "md" | "original") => {
    if (!documentInfo?.id) return;
    setBusyFormat(format);
    try {
      await downloadDocumentFile(documentInfo.id, format, documentInfo.original_filename);
      onToast?.(`Downloaded ${format.toUpperCase()} file.`);
    } catch (e) {
      onToast?.(e instanceof Error ? e.message : "Download failed", "error");
    } finally {
      setBusyFormat(null);
      setOpen(false);
    }
  };

  const handleCopyMarkdown = async () => {
    if (!documentInfo?.id) return;
    setBusyFormat("copy");
    try {
      const md = await fetchMarkdownText(documentInfo.id);
      await navigator.clipboard.writeText(md);
      onToast?.("Markdown copied to clipboard.");
    } catch (e) {
      onToast?.(e instanceof Error ? e.message : "Failed to copy Markdown", "error");
    } finally {
      setBusyFormat(null);
      setOpen(false);
    }
  };

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        disabled={!documentInfo?.id || busyFormat !== null}
        className="flex items-center px-3.5 py-2 text-xs font-bold uppercase tracking-wider bg-foreground text-background hover:bg-transparent hover:text-foreground border-2 border-foreground transition-colors disabled:opacity-50"
      >
        <span>{busyFormat ? "Exporting..." : "Export"}</span>
        <span className="ml-3 text-[10px] font-normal opacity-60">{open ? "▲" : "▼"}</span>
      </button>

      {open && (
        <div className="absolute right-0 mt-2 w-56 bg-background border-2 border-foreground shadow-xl z-50">
          <button
            type="button"
            disabled={!isCompleted || busyFormat !== null}
            onClick={() => handleDownload("pdf")}
            className="w-full text-left px-4 py-2.5 text-xs font-bold hover:bg-hover transition-colors disabled:opacity-40 flex items-center justify-between"
          >
            <span>Download Typeset PDF</span>
            <span className="text-[10px] text-secondary">.pdf</span>
          </button>
          <button
            type="button"
            disabled={!isCompleted || busyFormat !== null}
            onClick={() => handleDownload("md")}
            className="w-full text-left px-4 py-2.5 text-xs font-bold hover:bg-hover transition-colors border-t border-border disabled:opacity-40 flex items-center justify-between"
          >
            <span>Download Markdown</span>
            <span className="text-[10px] text-secondary">.md</span>
          </button>
          <button
            type="button"
            disabled={!isCompleted || busyFormat !== null}
            onClick={handleCopyMarkdown}
            className="w-full text-left px-4 py-2.5 text-xs font-bold hover:bg-hover transition-colors border-t border-border disabled:opacity-40 flex items-center justify-between"
          >
            <span>Copy Markdown</span>
            <span className="text-[10px] text-secondary">⌘C</span>
          </button>
          <button
            type="button"
            disabled={busyFormat !== null}
            onClick={() => handleDownload("original")}
            className="w-full text-left px-4 py-2.5 text-xs text-secondary hover:text-foreground hover:bg-hover transition-colors border-t border-border disabled:opacity-40 flex items-center justify-between"
          >
            <span>Download Original PDF</span>
            <span className="text-[10px]">src</span>
          </button>
        </div>
      )}
    </div>
  );
}

export function DocumentHeader({
  title,
  documentInfo,
  onReset,
  onDelete,
  onOpenMobileMenu,
  onChangeTemplate,
  recompiling,
  onToast,
}: {
  title: string;
  documentInfo?: DocumentDetail | null;
  onReset: () => void;
  onDelete?: () => void;
  onOpenMobileMenu?: () => void;
  onChangeTemplate?: (template: DocumentTemplate) => void;
  recompiling?: boolean;
  onToast?: (msg: string, type?: "info" | "error") => void;
}) {
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const currentTemplate = (documentInfo?.template || "minimal") as DocumentTemplate;

  return (
    <div className="flex flex-wrap items-center justify-between gap-3 px-4 md:px-8 py-3.5 border-b border-border flex-shrink-0 bg-background">
      <div className="flex items-center gap-3 min-w-0">
        <button
          type="button"
          onClick={onOpenMobileMenu}
          className="md:hidden px-2.5 py-1.5 text-xs font-bold uppercase tracking-wider border border-border text-foreground hover:bg-hover transition-colors"
        >
          Menu
        </button>
        <div className="min-w-0">
          <h1 className="text-sm font-bold truncate max-w-[200px] sm:max-w-xs md:max-w-md">
            {title}
          </h1>
          {documentInfo?.page_count ? (
            <p className="text-[10px] text-secondary uppercase tracking-wider">
              {documentInfo.page_count} {documentInfo.page_count === 1 ? "page" : "pages"} &bull;{" "}
              {documentInfo.status}
            </p>
          ) : null}
        </div>
      </div>

      <div className="flex items-center gap-2 md:gap-3">
        {onChangeTemplate && documentInfo?.status === "completed" && (
          <div className="hidden sm:flex items-center border border-border bg-sidebar">
            {TEMPLATES.map((t) => (
              <button
                key={t}
                type="button"
                disabled={recompiling}
                onClick={() => {
                  if (t !== currentTemplate) onChangeTemplate(t);
                }}
                className={`px-2.5 py-1.5 text-[11px] font-bold uppercase tracking-wider transition-colors ${
                  currentTemplate === t
                    ? "bg-foreground text-background"
                    : "text-secondary hover:text-foreground"
                }`}
              >
                {t}
              </button>
            ))}
          </div>
        )}

        {onDelete &&
          (confirmingDelete ? (
            <div className="flex items-center gap-1.5 border border-red-500/40 bg-red-500/5 px-2 py-1 text-xs">
              <span className="text-red-600 font-bold hidden sm:inline">Delete?</span>
              <button
                type="button"
                onClick={() => {
                  setConfirmingDelete(false);
                  onDelete();
                }}
                className="px-2 py-0.5 bg-red-600 text-white font-bold hover:bg-red-700"
              >
                Yes
              </button>
              <button
                type="button"
                onClick={() => setConfirmingDelete(false)}
                className="px-2 py-0.5 text-secondary hover:text-foreground"
              >
                No
              </button>
            </div>
          ) : (
            <button
              type="button"
              onClick={() => setConfirmingDelete(true)}
              className="text-xs text-red-600 hover:bg-red-500/10 px-2.5 py-1.5 rounded-sm transition-colors font-bold uppercase tracking-wider"
            >
              Delete
            </button>
          ))}

        <button
          type="button"
          onClick={onReset}
          className="text-xs text-secondary hover:text-foreground px-2 py-1.5 transition-colors font-bold uppercase tracking-wider"
        >
          New
        </button>

        <DownloadDropdown documentInfo={documentInfo} onToast={onToast} />
      </div>
    </div>
  );
}
