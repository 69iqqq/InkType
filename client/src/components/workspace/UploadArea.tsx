"use client";

import React, { useState, useRef, useEffect } from "react";
import type { DocumentTemplate } from "../../lib/preferences";

const TEMPLATES: DocumentTemplate[] = ["book", "academic", "minimal", "modern"];

function formatFileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function UploadArea({
  defaultTemplate,
  externalError,
  onUpload,
}: {
  defaultTemplate: DocumentTemplate;
  externalError?: string | null;
  onUpload: (file: File, template: DocumentTemplate) => void;
}) {
  const [isDragging, setIsDragging] = useState(false);
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [templateOverride, setTemplateOverride] = useState<DocumentTemplate | null>(null);
  const [uploadError, setUploadError] = useState<string | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const template = templateOverride ?? defaultTemplate;

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "u") {
        e.preventDefault();
        fileInputRef.current?.click();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  const handleFileSelection = (file: File) => {
    setUploadError(null);
    if (file.size === 0) {
      setUploadError("The selected file is empty.");
      return;
    }
    if (file.size > 50 * 1024 * 1024) {
      setUploadError("File exceeds the 50 MB limit.");
      return;
    }
    if (file.type === "application/pdf" || file.name.toLowerCase().endsWith(".pdf")) {
      setSelectedFile(file);
    } else {
      setUploadError("Only PDF files are supported.");
    }
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    setIsDragging(true);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setIsDragging(false);
    if (e.dataTransfer.files?.[0]) {
      handleFileSelection(e.dataTransfer.files[0]);
    }
  };

  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    if (e.target.files?.[0]) {
      handleFileSelection(e.target.files[0]);
    }
    e.target.value = "";
  };

  const displayError = uploadError || externalError;

  if (selectedFile) {
    return (
      <div className="flex flex-col items-center gap-5 mt-8 w-full max-w-md">
        <div className="w-full p-5 border-2 border-foreground bg-sidebar text-left">
          <div className="flex items-start justify-between gap-3">
            <div className="min-w-0">
              <p className="text-foreground text-sm font-bold truncate">{selectedFile.name}</p>
              <p className="text-secondary text-xs mt-1">
                {formatFileSize(selectedFile.size)} &bull; PDF Document
              </p>
            </div>
            <button
              type="button"
              onClick={() => {
                setSelectedFile(null);
                setUploadError(null);
              }}
              className="text-xs text-secondary hover:text-foreground underline flex-shrink-0"
            >
              Change
            </button>
          </div>

          <div className="mt-4 pt-4 border-t border-border">
            <label className="block text-[10px] font-bold uppercase tracking-widest text-secondary mb-2">
              Typeset Template
            </label>
            <div className="grid grid-cols-4 gap-1.5">
              {TEMPLATES.map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setTemplateOverride(t)}
                  className={`py-1.5 text-xs font-bold capitalize border transition-colors ${
                    template === t
                      ? "bg-foreground text-background border-foreground"
                      : "bg-background text-secondary border-border hover:border-foreground"
                  }`}
                >
                  {t}
                </button>
              ))}
            </div>
            {template === "book" && (
              <p className="text-[10px] text-secondary mt-2 leading-relaxed">
                Book mode structures your notes into numbered chapters, polished prose, Table of
                Contents, callout boxes, and classic serif typography.
              </p>
            )}
          </div>
        </div>

        {displayError && (
          <p className="text-xs font-bold text-red-600 text-center">{displayError}</p>
        )}

        <button
          type="button"
          onClick={() => onUpload(selectedFile, template)}
          className="w-full px-6 py-3.5 bg-foreground text-background text-xs font-bold uppercase tracking-widest hover:opacity-90 transition-opacity"
        >
          Process Document -&gt;
        </button>
      </div>
    );
  }

  return (
    <div className="mt-8 flex flex-col items-center w-full">
      <div
        onClick={() => fileInputRef.current?.click()}
        onDragOver={handleDragOver}
        onDragLeave={() => setIsDragging(false)}
        onDrop={handleDrop}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            fileInputRef.current?.click();
          }
        }}
        className={`w-full max-w-lg p-12 md:p-16 border-2 flex flex-col items-center justify-center gap-4 cursor-pointer transition-colors ${
          isDragging
            ? "border-foreground bg-sidebar border-solid"
            : "border-border border-dashed hover:border-foreground hover:bg-sidebar"
        }`}
      >
        <div className="text-center">
          <p className="font-bold text-xl mb-3">Drop PDF here</p>
          <p className="text-xs text-secondary uppercase tracking-widest">
            <span className="underline">or browse files</span> &nbsp; [ ⌘ U ]
          </p>
        </div>
        <input
          type="file"
          ref={fileInputRef}
          onChange={handleChange}
          accept="application/pdf,.pdf"
          className="hidden"
        />
      </div>
      {displayError && (
        <div className="mt-4 px-4 py-2 border border-red-500/40 bg-red-500/5 text-xs font-bold text-red-600 max-w-lg w-full text-center">
          {displayError}
        </div>
      )}
      <p className="text-[11px] font-bold text-secondary mt-5 uppercase tracking-widest">
        PDF up to 50 MB &bull; Up to 50 pages
      </p>
    </div>
  );
}

export function EmptyState({
  defaultTemplate,
  uploadError,
  onUpload,
  onOpenMobileMenu,
}: {
  defaultTemplate: DocumentTemplate;
  uploadError?: string | null;
  onUpload: (file: File, template: DocumentTemplate) => void;
  onOpenMobileMenu?: () => void;
}) {
  return (
    <div className="flex-1 flex flex-col h-full bg-background">
      <div className="md:hidden px-4 py-3 border-b border-border flex items-center justify-between">
        <button
          type="button"
          onClick={onOpenMobileMenu}
          className="px-2.5 py-1.5 text-xs font-bold uppercase tracking-wider border border-border"
        >
          Menu
        </button>
        <span className="text-xs font-bold uppercase tracking-widest">InkType</span>
      </div>
      <div className="flex-1 flex flex-col items-center justify-center p-6 md:p-8">
        <div className="max-w-xl w-full flex flex-col items-center text-center">
          <h2 className="text-3xl md:text-4xl font-bold tracking-tight mb-4">
            Turn handwriting
            <br />
            into something clean.
          </h2>
          <p className="text-secondary text-sm md:text-base mb-6 max-w-sm">
            Upload a handwritten PDF and we&apos;ll turn it into beautiful, typeset notes.
          </p>

          <UploadArea
            defaultTemplate={defaultTemplate}
            externalError={uploadError}
            onUpload={onUpload}
          />
        </div>
      </div>
    </div>
  );
}
