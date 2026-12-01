"use client";

import React from "react";
import type { DocumentDetail } from "../../lib/api";
import { DocumentHeader } from "./DocumentHeader";

export function ProcessingView({
  filename,
  message,
  pagesCompleted,
  pagesTotal,
  onOpenMobileMenu,
}: {
  filename?: string;
  message?: string;
  pagesCompleted?: number;
  pagesTotal?: number;
  onOpenMobileMenu?: () => void;
}) {
  const pct =
    pagesTotal && pagesTotal > 0
      ? Math.min(98, Math.max(8, Math.round(((pagesCompleted || 0) / pagesTotal) * 100)))
      : null;

  return (
    <div className="flex-1 flex flex-col h-full bg-background">
      <div className="md:hidden px-4 py-3 border-b border-border flex items-center">
        <button
          type="button"
          onClick={onOpenMobileMenu}
          className="px-2.5 py-1.5 text-xs font-bold uppercase tracking-wider border border-border"
        >
          Menu
        </button>
      </div>
      <div className="flex-1 flex flex-col items-center justify-center p-8">
        <div className="w-full max-w-md flex flex-col items-center">
          <div className="w-10 h-10 rounded-full border-4 border-border border-t-foreground animate-spin mb-6" />
          <h2 className="text-xl font-bold mb-2 text-center">Processing document...</h2>
          {filename && (
            <p className="text-xs font-bold text-secondary uppercase tracking-wider mb-6 truncate max-w-full">
              {filename}
            </p>
          )}

          <div className="w-full h-1.5 bg-border overflow-hidden mb-3">
            {pct !== null ? (
              <div
                className="h-full bg-foreground transition-all duration-500"
                style={{ width: `${pct}%` }}
              />
            ) : (
              <div className="h-full w-1/3 bg-foreground animate-pulse" />
            )}
          </div>

          <p className="text-secondary text-xs text-center">
            {message || "Extracting pages, analyzing handwriting, and compiling Typst PDF..."}
          </p>
        </div>
      </div>
    </div>
  );
}

export function FailedView({
  documentInfo,
  retrying,
  onRetry,
  onDelete,
  onReset,
  onOpenMobileMenu,
}: {
  documentInfo: DocumentDetail;
  retrying: boolean;
  onRetry: () => void;
  onDelete: () => void;
  onReset: () => void;
  onOpenMobileMenu?: () => void;
}) {
  return (
    <div className="flex-1 flex flex-col h-full bg-background">
      <DocumentHeader
        title={documentInfo.original_filename || "Failed Document"}
        documentInfo={documentInfo}
        onReset={onReset}
        onDelete={onDelete}
        onOpenMobileMenu={onOpenMobileMenu}
      />
      <div className="flex-1 flex items-center justify-center p-8">
        <div className="max-w-md w-full border-2 border-red-500/40 bg-red-500/5 p-8 text-center">
          <div className="text-xs font-bold uppercase tracking-widest text-red-600 mb-3">
            Conversion Failed
          </div>
          <h2 className="text-lg font-bold mb-3">{documentInfo.original_filename}</h2>
          <p className="text-xs text-secondary leading-relaxed mb-6 break-words">
            {documentInfo.error ||
              "An unexpected error occurred while processing this document. You can safely retry conversion."}
          </p>
          <div className="flex items-center justify-center gap-3">
            <button
              type="button"
              disabled={retrying}
              onClick={onRetry}
              className="px-5 py-2.5 text-xs font-bold uppercase tracking-wider bg-foreground text-background hover:opacity-90 disabled:opacity-50"
            >
              {retrying ? "Retrying..." : "Retry Conversion"}
            </button>
            <button
              type="button"
              onClick={onReset}
              className="px-4 py-2.5 text-xs font-bold uppercase tracking-wider border border-border hover:border-foreground"
            >
              Upload Another
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
