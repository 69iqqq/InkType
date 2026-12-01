"use client";

import React, { useState, useRef, useEffect } from "react";
import { DocumentBlock, DocumentDetail, fetchProtectedBlobUrl } from "../../lib/api";
import { RenderedBlock } from "./RenderedBlock";

export function ViewerToolbar({
  pages,
  currentPage,
  zoom,
  onPrev,
  onNext,
  onZoomIn,
  onZoomOut,
  onZoomReset,
}: {
  pages: number;
  currentPage: number;
  zoom: number;
  onPrev: () => void;
  onNext: () => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onZoomReset: () => void;
}) {
  return (
    <div className="flex items-center justify-between px-4 md:px-6 py-2.5 border-t border-border bg-background text-xs text-secondary flex-shrink-0">
      <div className="flex items-center gap-2 md:gap-3">
        <button
          type="button"
          onClick={onPrev}
          disabled={currentPage <= 1}
          className="px-2 py-1 hover:text-foreground hover:bg-hover rounded-sm transition-colors disabled:opacity-35 font-bold"
        >
          &lt; Prev
        </button>
        <span className="font-bold text-foreground tabular-nums">
          {currentPage} / {Math.max(1, pages)}
        </span>
        <button
          type="button"
          onClick={onNext}
          disabled={currentPage >= pages}
          className="px-2 py-1 hover:text-foreground hover:bg-hover rounded-sm transition-colors disabled:opacity-35 font-bold"
        >
          Next &gt;
        </button>
      </div>
      <div className="flex items-center gap-2">
        <button
          type="button"
          onClick={onZoomOut}
          disabled={zoom <= 50}
          aria-label="Zoom out"
          className="px-2 py-1 hover:text-foreground hover:bg-hover rounded-sm transition-colors disabled:opacity-35 font-bold"
        >
          -
        </button>
        <button
          type="button"
          onClick={onZoomReset}
          title="Reset zoom to 100%"
          className="px-1.5 py-0.5 hover:text-foreground tabular-nums font-bold"
        >
          {zoom}%
        </button>
        <button
          type="button"
          onClick={onZoomIn}
          disabled={zoom >= 200}
          aria-label="Zoom in"
          className="px-2 py-1 hover:text-foreground hover:bg-hover rounded-sm transition-colors disabled:opacity-35 font-bold"
        >
          +
        </button>
      </div>
    </div>
  );
}

export function SplitDocumentViewer({
  document,
  highlightLowConfidence,
  onSavePageBlocks,
}: {
  document: DocumentDetail;
  highlightLowConfidence: boolean;
  onSavePageBlocks: (pageNumber: number, blocks: DocumentBlock[]) => Promise<void>;
}) {
  const totalPages = Math.max(1, document.pages?.length || document.page_count || 1);
  const [currentPage, setCurrentPage] = useState(1);
  const [zoom, setZoom] = useState(100);
  const [leftMode, setLeftMode] = useState<"scan" | "pdf">("scan");
  const [rightMode, setRightMode] = useState<"structured" | "pdf">(
    document.template === "book" && document.pdf_url ? "pdf" : "structured"
  );

  const [pageImageUrls, setPageImageUrls] = useState<Record<number, string>>({});
  const [failedImagePages, setFailedImagePages] = useState<Record<number, boolean>>({});
  const [originalPdfUrl, setOriginalPdfUrl] = useState<string | null>(null);
  const [typesetPdfUrl, setTypesetPdfUrl] = useState<string | null>(null);
  const blobUrlsRef = useRef<string[]>([]);

  const [editingIdx, setEditingIdx] = useState<number | null>(null);
  const [draftText, setDraftText] = useState("");
  const [savingBlock, setSavingBlock] = useState(false);

  useEffect(() => {
    const urls = blobUrlsRef.current;
    return () => {
      urls.forEach((u) => URL.revokeObjectURL(u));
    };
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (editingIdx !== null) return;
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA") return;
      if (e.key === "ArrowLeft") setCurrentPage((p) => Math.max(1, p - 1));
      if (e.key === "ArrowRight") setCurrentPage((p) => Math.min(totalPages, p + 1));
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [totalPages, editingIdx]);

  const activePageData = document.pages?.find((p) => p.page_number === currentPage);

  useEffect(() => {
    if (leftMode !== "scan" || !activePageData?.image_url) return;
    if (pageImageUrls[currentPage] || failedImagePages[currentPage]) return;

    let cancelled = false;
    fetchProtectedBlobUrl(activePageData.image_url)
      .then((blobUrl) => {
        if (cancelled) {
          URL.revokeObjectURL(blobUrl);
          return;
        }
        blobUrlsRef.current.push(blobUrl);
        setPageImageUrls((prev) => ({ ...prev, [currentPage]: blobUrl }));
      })
      .catch(() => {
        if (!cancelled) {
          setFailedImagePages((prev) => ({ ...prev, [currentPage]: true }));
        }
      });

    return () => {
      cancelled = true;
    };
  }, [leftMode, activePageData?.image_url, currentPage, pageImageUrls, failedImagePages]);

  useEffect(() => {
    if (leftMode !== "pdf" || originalPdfUrl || !document.original_url) return;
    let cancelled = false;
    fetchProtectedBlobUrl(document.original_url)
      .then((url) => {
        if (cancelled) URL.revokeObjectURL(url);
        else {
          blobUrlsRef.current.push(url);
          setOriginalPdfUrl(url);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [leftMode, originalPdfUrl, document.original_url]);

  useEffect(() => {
    if (rightMode !== "pdf" || typesetPdfUrl || !document.pdf_url) return;
    let cancelled = false;
    fetchProtectedBlobUrl(`${document.pdf_url}&inline=true`)
      .then((url) => {
        if (cancelled) URL.revokeObjectURL(url);
        else {
          blobUrlsRef.current.push(url);
          setTypesetPdfUrl(url);
        }
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [rightMode, typesetPdfUrl, document.pdf_url]);

  const pageImageLoading = Boolean(
    leftMode === "scan" &&
      activePageData?.image_url &&
      !pageImageUrls[currentPage] &&
      !failedImagePages[currentPage]
  );

  const handleStartEdit = (idx: number, block: DocumentBlock) => {
    setEditingIdx(idx);
    if (block.type === "list" && Array.isArray(block.content?.items) && block.content.items.length > 0) {
      setDraftText(block.content.items.join("\n"));
    } else {
      setDraftText(block.content?.text || "");
    }
  };

  const handleSaveEdit = async () => {
    if (editingIdx === null || !activePageData) return;
    setSavingBlock(true);
    try {
      const updatedBlocks = activePageData.blocks.map((b, idx) => {
        if (idx !== editingIdx) return b;
        const nextContent = { ...(b.content || {}), text: draftText };
        if (b.type === "list") {
          nextContent.items = draftText
            .split("\n")
            .map((l) => l.replace(/^[-*•]\s*/, "").trim())
            .filter(Boolean);
        }
        return { ...b, confidence: 1.0, content: nextContent };
      });
      await onSavePageBlocks(currentPage, updatedBlocks);
      setEditingIdx(null);
    } finally {
      setSavingBlock(false);
    }
  };

  const zoomWidthPx = Math.round(540 * (zoom / 100));
  const currentScanUrl = pageImageUrls[currentPage];
  const currentBlocks = activePageData?.blocks || [];

  return (
    <div className="flex flex-col flex-1 overflow-hidden">
      <div className="flex flex-col lg:flex-row flex-1 overflow-hidden">
        <div className="flex flex-col flex-1 h-1/2 lg:h-full bg-sidebar border-b lg:border-b-0 lg:border-r border-border relative overflow-hidden">
          <div className="px-4 py-2.5 border-b border-border bg-sidebar/95 flex items-center justify-between z-10">
            <span className="text-[11px] font-bold text-secondary uppercase tracking-widest">
              Original Document
            </span>
            <div className="flex items-center border border-border bg-background text-[10px] font-bold uppercase tracking-wider">
              <button
                type="button"
                onClick={() => setLeftMode("scan")}
                className={`px-2 py-1 ${
                  leftMode === "scan" ? "bg-foreground text-background" : "text-secondary hover:text-foreground"
                }`}
              >
                Page Scan
              </button>
              <button
                type="button"
                onClick={() => setLeftMode("pdf")}
                className={`px-2 py-1 ${
                  leftMode === "pdf" ? "bg-foreground text-background" : "text-secondary hover:text-foreground"
                }`}
              >
                Raw PDF
              </button>
            </div>
          </div>

          <div className="flex-1 overflow-auto p-6 flex justify-center items-start">
            {leftMode === "pdf" ? (
              originalPdfUrl ? (
                <iframe
                  src={originalPdfUrl}
                  title="Original PDF"
                  className="w-full h-full min-h-[500px] border border-border bg-background"
                />
              ) : (
                <div className="flex items-center justify-center h-full text-xs text-secondary">
                  Loading original PDF...
                </div>
              )
            ) : currentScanUrl ? (
              <div
                style={{ width: `${zoomWidthPx}px` }}
                className="max-w-full bg-background border border-border shadow-sm p-2 transition-[width] duration-150"
              >
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={currentScanUrl}
                  alt={`Original page ${currentPage}`}
                  className="w-full h-auto block"
                />
              </div>
            ) : pageImageLoading ? (
              <div className="w-full max-w-[540px] min-h-[600px] bg-background border border-border animate-pulse flex items-center justify-center text-xs text-secondary">
                Loading page {currentPage} scan...
              </div>
            ) : (
              <div className="w-full max-w-[540px] min-h-[420px] bg-background border border-border p-10 flex flex-col items-center justify-center text-center gap-3">
                <p className="text-xs uppercase tracking-widest text-secondary font-bold">
                  Page {currentPage}
                </p>
                <p className="text-sm font-bold">{document.original_filename}</p>
                <button
                  type="button"
                  onClick={() => setLeftMode("pdf")}
                  className="mt-2 px-3 py-1.5 text-xs font-bold border border-foreground hover:bg-foreground hover:text-background transition-colors"
                >
                  Open Raw PDF View
                </button>
              </div>
            )}
          </div>
        </div>

        <div className="flex flex-col flex-1 h-1/2 lg:h-full bg-sidebar relative overflow-hidden">
          <div className="px-4 py-2.5 border-b border-border bg-sidebar/95 flex items-center justify-between z-10">
            <span className="text-[11px] font-bold text-secondary uppercase tracking-widest">
              Typeset Output
            </span>
            <div className="flex items-center border border-border bg-background text-[10px] font-bold uppercase tracking-wider">
              <button
                type="button"
                onClick={() => setRightMode("structured")}
                className={`px-2 py-1 ${
                  rightMode === "structured"
                    ? "bg-foreground text-background"
                    : "text-secondary hover:text-foreground"
                }`}
              >
                Structured Editor
              </button>
              <button
                type="button"
                disabled={!document.pdf_url}
                onClick={() => setRightMode("pdf")}
                className={`px-2 py-1 disabled:opacity-40 ${
                  rightMode === "pdf"
                    ? "bg-foreground text-background"
                    : "text-secondary hover:text-foreground"
                }`}
              >
                Compiled PDF
              </button>
            </div>
          </div>

          <div className="flex-1 overflow-auto p-6 flex justify-center items-start">
            {rightMode === "pdf" ? (
              typesetPdfUrl ? (
                <iframe
                  src={typesetPdfUrl}
                  title="Typeset PDF Preview"
                  className="w-full h-full min-h-[500px] border border-border bg-background"
                />
              ) : (
                <div className="flex items-center justify-center h-full text-xs text-secondary">
                  Loading compiled Typst PDF...
                </div>
              )
            ) : (
              <div
                style={{ width: `${zoomWidthPx}px` }}
                className="max-w-full bg-background border border-border shadow-sm rounded-sm p-8 md:p-10 min-h-[640px] transition-[width] duration-150"
              >
                <div className="flex items-center justify-between pb-3 mb-6 border-b border-border text-[10px] uppercase tracking-widest text-secondary">
                  <span>Page {currentPage}</span>
                  <span>Click any block to edit</span>
                </div>

                {activePageData?.status === "failed" ? (
                  <div className="p-4 border border-red-500/30 bg-red-500/5 text-xs text-red-600">
                    <p className="font-bold mb-1">Page {currentPage} failed AI analysis</p>
                    <p>{activePageData.error || "Unknown error occurred on this page."}</p>
                  </div>
                ) : currentBlocks.length > 0 ? (
                  currentBlocks.map((block, idx) => (
                    <RenderedBlock
                      key={block.id || `${currentPage}-${idx}`}
                      block={block}
                      highlightLowConfidence={highlightLowConfidence}
                      editing={editingIdx === idx}
                      draftText={draftText}
                      onStartEdit={() => handleStartEdit(idx, block)}
                      onDraftChange={setDraftText}
                      onSaveEdit={handleSaveEdit}
                      onCancelEdit={() => setEditingIdx(null)}
                      saving={savingBlock}
                    />
                  ))
                ) : (
                  <div className="py-16 text-center text-secondary">
                    <p className="text-sm font-bold text-foreground mb-2">
                      No content on page {currentPage}
                    </p>
                    <p className="text-xs">
                      This page appears blank or has not produced structured blocks yet.
                    </p>
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      </div>

      <ViewerToolbar
        pages={totalPages}
        currentPage={currentPage}
        zoom={zoom}
        onPrev={() => {
          setEditingIdx(null);
          setCurrentPage((p) => Math.max(1, p - 1));
        }}
        onNext={() => {
          setEditingIdx(null);
          setCurrentPage((p) => Math.min(totalPages, p + 1));
        }}
        onZoomIn={() => setZoom((z) => Math.min(200, z + 15))}
        onZoomOut={() => setZoom((z) => Math.max(50, z - 15))}
        onZoomReset={() => setZoom(100)}
      />
    </div>
  );
}
