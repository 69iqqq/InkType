"use client";

import React, { useState, useEffect, useCallback } from "react";
import {
  DocumentBlock,
  DocumentDetail,
  DocumentRecord,
  WSProgressMessage,
  deleteDocument,
  getApiBase,
  getAuthToken,
  getDocument,
  recompileDocument,
  retryDocumentConversion,
  updatePageBlocks,
  uploadDocument,
} from "../lib/api";
import { DocumentTemplate, UserPreferences, loadPreferences } from "../lib/preferences";
import { DocumentHeader } from "./workspace/DocumentHeader";
import { SplitDocumentViewer } from "./workspace/SplitDocumentViewer";
import { EmptyState } from "./workspace/UploadArea";
import { FailedView, ProcessingView } from "./workspace/StatusViews";

export type AppState = "empty" | "loading" | "processing" | "result" | "failed";

export function Workspace({
  selectedDocId,
  onResetSelected,
  onDeleteDocument,
  onDocumentChanged,
  onOpenMobileMenu,
}: {
  selectedDocId?: string | null;
  onResetSelected?: () => void;
  onDeleteDocument?: (id: string) => void;
  onDocumentChanged?: (docId?: string) => void;
  onOpenMobileMenu?: () => void;
} = {}) {
  const [appState, setAppState] = useState<AppState>("empty");
  const [documentInfo, setDocumentInfo] = useState<DocumentDetail | null>(null);
  const [progressMsg, setProgressMsg] = useState("");
  const [pagesCompleted, setPagesCompleted] = useState(0);
  const [pagesTotal, setPagesTotal] = useState(0);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [retrying, setRetrying] = useState(false);
  const [recompiling, setRecompiling] = useState(false);
  const [prefs, setPrefs] = useState<UserPreferences>(loadPreferences);
  const [toast, setToast] = useState<{ message: string; type: "info" | "error" } | null>(null);

  const showToast = useCallback((message: string, type: "info" | "error" = "info") => {
    setToast({ message, type });
  }, []);

  useEffect(() => {
    if (!toast) return;
    const t = setTimeout(() => setToast(null), 4000);
    return () => clearTimeout(t);
  }, [toast]);

  useEffect(() => {
    const handler = (e: Event) => {
      const custom = e as CustomEvent<UserPreferences>;
      setPrefs(custom.detail ?? loadPreferences());
    };
    window.addEventListener("inktype:preferences-updated", handler);
    return () => window.removeEventListener("inktype:preferences-updated", handler);
  }, []);

  useEffect(() => {
    if (!selectedDocId) return;
    if (documentInfo?.id === selectedDocId && appState === "processing") {
      return;
    }

    let cancelled = false;
    getDocument(selectedDocId)
      .then((doc) => {
        if (cancelled) return;
        setDocumentInfo(doc);
        setUploadError(null);
        if (doc.status === "completed") {
          setAppState("result");
        } else if (doc.status === "failed") {
          setAppState("failed");
        } else {
          setPagesTotal(doc.page_count || doc.pages?.length || 0);
          setPagesCompleted(doc.pages?.filter((p) => p.status === "completed").length || 0);
          setAppState("processing");
        }
      })
      .catch((err) => {
        if (cancelled) return;
        showToast(err instanceof Error ? err.message : "Failed to load document", "error");
        setAppState("empty");
      });

    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedDocId]);

  const handleUpload = async (file: File, template: DocumentTemplate) => {
    setUploadError(null);
    setAppState("processing");
    setPagesCompleted(0);
    setPagesTotal(0);
    setProgressMsg("Initializing upload...");
    try {
      const doc: DocumentRecord = await uploadDocument(file, {
        template,
        onStageChange: (stage) => setProgressMsg(stage),
      });
      setDocumentInfo({ ...doc, pages: [] });
      onDocumentChanged?.(doc.id);
    } catch (e) {
      const msg = e instanceof Error ? e.message : "Upload failed. Please try again.";
      setUploadError(msg);
      showToast(msg, "error");
      setAppState("empty");
    }
  };

  useEffect(() => {
    const activeDocId = documentInfo?.id;
    if (appState !== "processing" || !activeDocId) return;

    let cancelled = false;
    let ws: WebSocket | null = null;
    let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
    let retryCount = 0;

    const finalizeDocument = async (targetState: "result" | "failed", fallbackErr?: string) => {
      try {
        const finalDoc = await getDocument(activeDocId);
        if (!cancelled) {
          setDocumentInfo(finalDoc);
          setAppState(finalDoc.status === "failed" ? "failed" : "result");
          onDocumentChanged?.(activeDocId);
        }
      } catch {
        if (!cancelled) {
          setDocumentInfo((prev) =>
            prev
              ? {
                  ...prev,
                  status: targetState === "failed" ? "failed" : "completed",
                  error: fallbackErr || prev.error,
                }
              : prev
          );
          setAppState(targetState);
          onDocumentChanged?.(activeDocId);
        }
      }
    };

    const connectWs = async () => {
      if (cancelled) return;
      try {
        const token = await getAuthToken();
        if (!token || cancelled) return;

        const wsBase = getApiBase().replace(/^http/, "ws");
        ws = new WebSocket(
          `${wsBase}/documents/${activeDocId}/ws?token=${encodeURIComponent(token)}`
        );

        ws.onmessage = (event) => {
          try {
            const data = JSON.parse(event.data) as WSProgressMessage;
            if (data.status === "completed") {
              finalizeDocument("result");
            } else if (data.status === "failed") {
              finalizeDocument("failed", data.error);
            } else if (data.error && !data.status) {
              showToast(data.error, "error");
            } else {
              const total = data.pages_total || 0;
              const completed = data.pages_completed || 0;
              setPagesTotal(total);
              setPagesCompleted(completed);
              if (total > 0) {
                setProgressMsg(
                  completed >= total
                    ? "Compiling final Typst PDF & Markdown..."
                    : `Analyzing page ${completed} of ${total}...`
                );
              } else {
                setProgressMsg("Splitting PDF pages...");
              }
            }
          } catch {
            // ignore malformed frame
          }
        };

        ws.onclose = () => {
          if (!cancelled && retryCount < 5) {
            retryCount++;
            reconnectTimer = setTimeout(connectWs, 1500 * retryCount);
          }
        };
      } catch {
        // polling fallback handles progress
      }
    };

    connectWs();

    const pollInterval = setInterval(async () => {
      if (cancelled) return;
      try {
        const latest = await getDocument(activeDocId);
        if (cancelled) return;
        if (latest.status === "completed") {
          setDocumentInfo(latest);
          setAppState("result");
          onDocumentChanged?.(activeDocId);
        } else if (latest.status === "failed") {
          setDocumentInfo(latest);
          setAppState("failed");
          onDocumentChanged?.(activeDocId);
        } else if (latest.page_count) {
          setPagesTotal(latest.page_count);
          setPagesCompleted(latest.pages?.filter((p) => p.status === "completed").length || 0);
        }
      } catch {
        // transient poll failure
      }
    }, 4000);

    return () => {
      cancelled = true;
      if (ws) ws.close();
      if (reconnectTimer) clearTimeout(reconnectTimer);
      clearInterval(pollInterval);
    };
  }, [appState, documentInfo?.id, onDocumentChanged, showToast]);

  const handleReset = () => {
    setAppState("empty");
    setDocumentInfo(null);
    setProgressMsg("");
    setUploadError(null);
    onResetSelected?.();
  };

  const handleDeleteCurrent = async () => {
    if (!documentInfo?.id) return;
    try {
      const success = await deleteDocument(documentInfo.id);
      if (success) {
        const deletedId = documentInfo.id;
        handleReset();
        onDeleteDocument?.(deletedId);
        showToast("Document deleted.");
      } else {
        showToast("Failed to delete document.", "error");
      }
    } catch {
      showToast("Network error while deleting document.", "error");
    }
  };

  const handleRetryConversion = async () => {
    if (!documentInfo?.id) return;
    setRetrying(true);
    try {
      await retryDocumentConversion(documentInfo.id);
      setPagesCompleted(0);
      setPagesTotal(0);
      setProgressMsg("Re-queuing conversion...");
      setDocumentInfo((prev) => (prev ? { ...prev, status: "processing", error: null } : prev));
      setAppState("processing");
      onDocumentChanged?.(documentInfo.id);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed to retry conversion", "error");
    } finally {
      setRetrying(false);
    }
  };

  const handleChangeTemplate = async (template: DocumentTemplate) => {
    if (!documentInfo?.id) return;
    setRecompiling(true);
    try {
      await recompileDocument(documentInfo.id, template);
      setProgressMsg(`Recompiling with ${template} template...`);
      setDocumentInfo((prev) => (prev ? { ...prev, template, status: "processing" } : prev));
      setAppState("processing");
      onDocumentChanged?.(documentInfo.id);
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed to switch template", "error");
    } finally {
      setRecompiling(false);
    }
  };

  const handleSavePageBlocks = async (pageNumber: number, blocks: DocumentBlock[]) => {
    if (!documentInfo?.id) return;
    try {
      await updatePageBlocks(documentInfo.id, pageNumber, blocks, true);
      setDocumentInfo((prev) => {
        if (!prev) return prev;
        return {
          ...prev,
          status: "processing",
          pages: prev.pages.map((p) => (p.page_number === pageNumber ? { ...p, blocks } : p)),
        };
      });
      setProgressMsg("Recompiling PDF with your edits...");
      setAppState("processing");
      showToast("Saved edits — recompiling PDF...");
    } catch (e) {
      showToast(e instanceof Error ? e.message : "Failed to save edits", "error");
    }
  };

  const toastNode = toast ? (
    <div
      role="status"
      className={`fixed bottom-5 right-5 z-50 px-4 py-2.5 text-xs font-bold border-2 shadow-lg flex items-center gap-3 ${
        toast.type === "error"
          ? "bg-background border-red-600 text-red-600"
          : "bg-foreground border-foreground text-background"
      }`}
    >
      <span>{toast.message}</span>
      <button type="button" onClick={() => setToast(null)} className="opacity-70 hover:opacity-100">
        ✕
      </button>
    </div>
  ) : null;

  const isFetchingSelected = Boolean(
    selectedDocId && documentInfo?.id !== selectedDocId && appState !== "processing"
  );

  if (appState === "loading" || isFetchingSelected) {
    return (
      <div className="flex-1 flex items-center justify-center bg-background">
        <div className="flex flex-col items-center gap-3">
          <div className="w-8 h-8 rounded-full border-2 border-border border-t-foreground animate-spin" />
          <span className="text-xs text-secondary uppercase tracking-widest">Loading document...</span>
        </div>
        {toastNode}
      </div>
    );
  }

  if (appState === "empty") {
    return (
      <>
        <EmptyState
          defaultTemplate={prefs.defaultTemplate}
          uploadError={uploadError}
          onUpload={handleUpload}
          onOpenMobileMenu={onOpenMobileMenu}
        />
        {toastNode}
      </>
    );
  }

  if (appState === "processing") {
    return (
      <>
        <ProcessingView
          filename={documentInfo?.original_filename}
          message={progressMsg}
          pagesCompleted={pagesCompleted}
          pagesTotal={pagesTotal}
          onOpenMobileMenu={onOpenMobileMenu}
        />
        {toastNode}
      </>
    );
  }

  if (appState === "failed" && documentInfo) {
    return (
      <>
        <FailedView
          documentInfo={documentInfo}
          retrying={retrying}
          onRetry={handleRetryConversion}
          onDelete={handleDeleteCurrent}
          onReset={handleReset}
          onOpenMobileMenu={onOpenMobileMenu}
        />
        {toastNode}
      </>
    );
  }

  return (
    <div className="flex-1 flex flex-col h-full overflow-hidden bg-background">
      <DocumentHeader
        title={documentInfo?.original_filename || "Untitled Document"}
        documentInfo={documentInfo}
        onReset={handleReset}
        onDelete={handleDeleteCurrent}
        onOpenMobileMenu={onOpenMobileMenu}
        onChangeTemplate={handleChangeTemplate}
        recompiling={recompiling}
        onToast={showToast}
      />
      {documentInfo && (
        <SplitDocumentViewer
          key={`${documentInfo.id}-${documentInfo.updated_at || ""}`}
          document={documentInfo}
          highlightLowConfidence={prefs.highlightLowConfidence}
          onSavePageBlocks={handleSavePageBlocks}
        />
      )}
      {toastNode}
    </div>
  );
}
