"use client";

import React, { useState, useEffect, useCallback } from "react";
import Image from "next/image";
import Link from "next/link";
import { useAuth, UserButton } from "@clerk/nextjs";
import { DocumentRecord, deleteDocument, listDocuments } from "../lib/api";

function formatRelativeTime(isoDate?: string): string {
  if (!isoDate) return "";
  const diffMs = Date.now() - new Date(isoDate).getTime();
  if (Number.isNaN(diffMs)) return "";
  const mins = Math.floor(diffMs / 60000);
  if (mins < 1) return "Just now";
  if (mins < 60) return `${mins}m ago`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs}h ago`;
  const days = Math.floor(hrs / 24);
  if (days < 7) return `${days}d ago`;
  return new Date(isoDate).toLocaleDateString();
}

function StatusDot({ status }: { status: string }) {
  switch (status) {
    case "completed":
      return <span title="Completed" className="w-2 h-2 rounded-full bg-emerald-500 flex-shrink-0" />;
    case "processing":
      return (
        <span
          title="Processing"
          className="w-2 h-2 rounded-full bg-amber-500 animate-pulse flex-shrink-0"
        />
      );
    case "failed":
      return <span title="Failed" className="w-2 h-2 rounded-full bg-red-500 flex-shrink-0" />;
    default:
      return <span title="Uploaded" className="w-2 h-2 rounded-full bg-neutral-400 flex-shrink-0" />;
  }
}

export function NewDocumentButton({ onClick }: { onClick?: () => void }) {
  return (
    <button
      onClick={onClick}
      className="w-full text-left py-2.5 px-3 text-sm font-bold text-foreground bg-background hover:bg-hover rounded-none transition-colors border border-border hover:border-foreground flex items-center justify-between"
    >
      <span>+ New document</span>
      <span className="text-[10px] text-secondary font-normal">⌘U</span>
    </button>
  );
}

export function HistoryItem({
  doc,
  active,
  confirmingDelete,
  deleting,
  onClick,
  onRequestDelete,
  onConfirmDelete,
  onCancelDelete,
}: {
  doc: DocumentRecord;
  active?: boolean;
  confirmingDelete?: boolean;
  deleting?: boolean;
  onClick?: () => void;
  onRequestDelete?: () => void;
  onConfirmDelete?: () => void;
  onCancelDelete?: () => void;
}) {
  if (confirmingDelete) {
    return (
      <div className="py-2 px-3 bg-red-500/5 border border-red-500/30 rounded-sm text-xs flex flex-col gap-2">
        <span className="text-foreground font-medium truncate">
          Delete &ldquo;{doc.original_filename || "Untitled"}&rdquo;?
        </span>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={deleting}
            onClick={onConfirmDelete}
            className="px-2 py-1 bg-red-600 text-white font-bold hover:bg-red-700 disabled:opacity-50"
          >
            {deleting ? "Deleting..." : "Delete"}
          </button>
          <button
            type="button"
            disabled={deleting}
            onClick={onCancelDelete}
            className="px-2 py-1 border border-border text-secondary hover:text-foreground"
          >
            Cancel
          </button>
        </div>
      </div>
    );
  }

  return (
    <div
      onClick={onClick}
      role="button"
      tabIndex={0}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onClick?.();
        }
      }}
      className={`group flex items-start justify-between py-2 px-3 cursor-pointer rounded-sm text-sm transition-colors ${
        active
          ? "bg-hover font-medium text-foreground border-l-2 border-foreground"
          : "text-secondary hover:bg-hover hover:text-foreground border-l-2 border-transparent"
      }`}
    >
      <div className="min-w-0 flex-1 pr-2">
        <div className="flex items-center gap-2">
          <StatusDot status={doc.status} />
          <span className="truncate text-xs font-medium text-foreground">
            {doc.original_filename || "Untitled"}
          </span>
        </div>
        <div className="flex items-center gap-2 mt-1 pl-4 text-[10px] text-secondary">
          {doc.page_count ? <span>{doc.page_count}p</span> : null}
          {doc.template ? <span className="capitalize">{doc.template}</span> : null}
          <span>{formatRelativeTime(doc.created_at)}</span>
        </div>
      </div>
      {onRequestDelete && (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onRequestDelete();
          }}
          title="Delete document"
          aria-label={`Delete ${doc.original_filename}`}
          className="opacity-0 group-hover:opacity-100 focus:opacity-100 hover:text-red-600 hover:bg-red-500/10 rounded px-1.5 py-0.5 text-xs transition-all text-secondary"
        >
          ✕
        </button>
      )}
    </div>
  );
}

export function HistoryList({
  selectedDocId,
  onSelectDocument,
  onDeleteDocument,
  refreshTrigger,
  searchQuery,
}: {
  selectedDocId?: string | null;
  onSelectDocument?: (id: string) => void;
  onDeleteDocument?: (id: string) => void;
  refreshTrigger?: number;
  searchQuery?: string;
}) {
  const { isLoaded, isSignedIn, getToken } = useAuth();
  const [docs, setDocs] = useState<DocumentRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [confirmId, setConfirmId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const fetchDocs = useCallback(async () => {
    if (!isLoaded || !isSignedIn) return;
    setError(null);
    try {
      const token = await getToken();
      if (!token) return;
      const data = await listDocuments(searchQuery || "", token);
      setDocs(data);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load documents");
    } finally {
      setLoading(false);
    }
  }, [isLoaded, isSignedIn, getToken, searchQuery]);

  useEffect(() => {
    if (!isLoaded || !isSignedIn) return;
    const timer = setTimeout(() => {
      fetchDocs();
    }, searchQuery ? 200 : 0);
    return () => clearTimeout(timer);
  }, [isLoaded, isSignedIn, refreshTrigger, searchQuery, fetchDocs]);

  const handleConfirmDelete = async (id: string) => {
    setDeletingId(id);
    try {
      const success = await deleteDocument(id);
      if (success) {
        setDocs((prev) => prev.filter((d) => d.id !== id));
        setConfirmId(null);
        onDeleteDocument?.(id);
      } else {
        setError("Failed to delete document. Please try again.");
      }
    } catch {
      setError("Network error while deleting document.");
    } finally {
      setDeletingId(null);
    }
  };

  if (loading) {
    return (
      <div className="space-y-2 px-2">
        {[0, 1, 2].map((i) => (
          <div key={i} className="h-10 bg-hover/70 animate-pulse rounded-sm" />
        ))}
      </div>
    );
  }

  if (error) {
    return (
      <div className="px-3 py-3 text-xs text-red-600 space-y-2">
        <p>{error}</p>
        <button
          type="button"
          onClick={fetchDocs}
          className="underline font-bold text-foreground"
        >
          Retry
        </button>
      </div>
    );
  }

  if (docs.length === 0) {
    return (
      <div className="px-3 py-4 text-xs text-secondary">
        {searchQuery ? "No matching documents" : "No documents yet"}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-1">
      {docs.map((doc) => (
        <HistoryItem
          key={doc.id}
          doc={doc}
          active={doc.id === selectedDocId}
          confirmingDelete={confirmId === doc.id}
          deleting={deletingId === doc.id}
          onClick={() => onSelectDocument?.(doc.id)}
          onRequestDelete={() => setConfirmId(doc.id)}
          onConfirmDelete={() => handleConfirmDelete(doc.id)}
          onCancelDelete={() => setConfirmId(null)}
        />
      ))}
    </div>
  );
}

export function SettingsButton({ onClick }: { onClick?: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="w-full text-left py-2 px-3 text-xs font-bold uppercase tracking-wider text-secondary hover:text-foreground hover:bg-hover rounded-sm transition-colors mb-1"
    >
      Settings
    </button>
  );
}

export function UserMenu() {
  return (
    <div className="flex items-center justify-between py-2 px-3 text-xs font-medium text-foreground hover:bg-hover rounded-sm transition-colors">
      <div className="flex items-center gap-2.5">
        <UserButton />
        <span className="text-secondary font-medium">Account</span>
      </div>
    </div>
  );
}

interface SidebarProps {
  selectedDocId?: string | null;
  onSelectDocument?: (id: string) => void;
  onDeleteDocument?: (id: string) => void;
  onNewDocument?: () => void;
  onOpenSettings?: () => void;
  refreshTrigger?: number;
  mobileOpen?: boolean;
  onCloseMobile?: () => void;
}

export function Sidebar({
  selectedDocId,
  onSelectDocument,
  onDeleteDocument,
  onNewDocument,
  onOpenSettings,
  refreshTrigger,
  mobileOpen = false,
  onCloseMobile,
}: SidebarProps) {
  const [searchQuery, setSearchQuery] = useState("");

  useEffect(() => {
    if (!mobileOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onCloseMobile?.();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [mobileOpen, onCloseMobile]);

  const handleSelect = (id: string) => {
    onSelectDocument?.(id);
    onCloseMobile?.();
  };

  const handleNew = () => {
    onNewDocument?.();
    onCloseMobile?.();
  };

  const sidebarContent = (
    <div className="flex flex-col w-[270px] h-full bg-sidebar border-r border-border p-3 flex-shrink-0">
      <div className="px-2 py-2.5 mb-4 flex items-center justify-between">
        <Link href="/" className="hover:opacity-80 transition-opacity">
          <Image
            src="/InkTypeLogo-v2.png"
            alt="InkType"
            width={120}
            height={40}
            className="h-7 w-auto object-contain"
            priority
          />
        </Link>
        {mobileOpen && (
          <button
            type="button"
            onClick={onCloseMobile}
            aria-label="Close navigation menu"
            className="md:hidden px-2 py-1 text-xs font-bold text-secondary hover:text-foreground"
          >
            ✕
          </button>
        )}
      </div>

      <NewDocumentButton onClick={handleNew} />

      <div className="mt-4">
        <input
          type="search"
          value={searchQuery}
          onChange={(e) => setSearchQuery(e.target.value)}
          placeholder="Filter history..."
          aria-label="Filter documents"
          className="w-full px-3 py-1.5 text-xs bg-background border border-border focus:border-foreground focus:outline-none transition-colors"
        />
      </div>

      <div className="flex-1 overflow-y-auto mt-5 scrollbar-hide">
        <div className="text-[11px] font-bold text-secondary mb-2 px-3 uppercase tracking-wider">
          History
        </div>
        <HistoryList
          selectedDocId={selectedDocId}
          onSelectDocument={handleSelect}
          onDeleteDocument={onDeleteDocument}
          refreshTrigger={refreshTrigger}
          searchQuery={searchQuery}
        />
      </div>

      <div className="pt-3 border-t border-border mt-auto">
        <SettingsButton
          onClick={() => {
            onCloseMobile?.();
            onOpenSettings?.();
          }}
        />
        <UserMenu />
      </div>
    </div>
  );

  return (
    <>
      <aside className="hidden md:flex h-full flex-shrink-0">{sidebarContent}</aside>

      {mobileOpen && (
        <div
          className="fixed inset-0 z-40 flex md:hidden bg-black/40 backdrop-blur-[1px]"
          onClick={onCloseMobile}
        >
          <div onClick={(e) => e.stopPropagation()} className="h-full shadow-2xl">
            {sidebarContent}
          </div>
        </div>
      )}
    </>
  );
}
