"use client";

import React, { useEffect, useState } from "react";
import {
  DocumentTemplate,
  UserPreferences,
  loadPreferences,
  savePreferences,
} from "../lib/preferences";
import { checkBackendHealth } from "../lib/api";

interface SettingsModalProps {
  open: boolean;
  onClose: () => void;
}

const TEMPLATE_OPTIONS: { id: DocumentTemplate; label: string; desc: string }[] = [
  {
    id: "book",
    label: "Book (Recommended)",
    desc: "AI textbook editor + Table of Contents, numbered chapters, serif typography & callout boxes",
  },
  { id: "academic", label: "Academic", desc: "Numbered sections, justified serif body, US Letter" },
  { id: "minimal", label: "Minimal", desc: "Balanced editorial spacing with clean margins" },
  { id: "modern", label: "Modern", desc: "Contemporary headings, styled code cards, A4" },
];

function SettingsModalBody({ onClose }: { onClose: () => void }) {
  const [prefs, setPrefs] = useState<UserPreferences>(loadPreferences);
  const [health, setHealth] = useState<"checking" | "healthy" | "degraded" | "offline">("checking");

  useEffect(() => {
    let cancelled = false;
    checkBackendHealth()
      .then((res) => {
        if (cancelled) return;
        if (res.status === "healthy") setHealth("healthy");
        else if (res.status === "degraded") setHealth("degraded");
        else setHealth("offline");
      })
      .catch(() => {
        if (!cancelled) setHealth("offline");
      });

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      cancelled = true;
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [onClose]);

  const updatePref = (partial: Partial<UserPreferences>) => {
    const updated = savePreferences(partial);
    setPrefs(updated);
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-[2px] p-4"
      onClick={onClose}
    >
      <div
        className="w-full max-w-lg bg-background border-2 border-foreground shadow-2xl p-6 md:p-8"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Workspace Settings"
      >
        <div className="flex items-center justify-between pb-4 border-b border-border mb-6">
          <div>
            <h2 className="text-base font-bold uppercase tracking-wider">Settings</h2>
            <p className="text-xs text-secondary mt-1">
              Typesetting defaults &amp; workspace preferences
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close settings"
            className="px-2.5 py-1 text-xs font-bold text-secondary hover:text-foreground hover:bg-hover rounded transition-colors"
          >
            ESC
          </button>
        </div>

        <div className="space-y-6">
          <div>
            <label className="block text-xs font-bold uppercase tracking-wider text-secondary mb-3">
              Default Typeset Template
            </label>
            <div className="grid grid-cols-1 gap-2">
              {TEMPLATE_OPTIONS.map((t) => {
                const active = prefs.defaultTemplate === t.id;
                return (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => updatePref({ defaultTemplate: t.id })}
                    className={`w-full text-left p-3 border transition-colors flex items-center justify-between ${
                      active
                        ? "border-foreground bg-sidebar"
                        : "border-border hover:border-foreground/50"
                    }`}
                  >
                    <div>
                      <div className="text-sm font-bold">{t.label}</div>
                      <div className="text-xs text-secondary mt-0.5">{t.desc}</div>
                    </div>
                    <span className="text-xs font-bold uppercase tracking-widest">
                      {active ? "[ ACTIVE ]" : ""}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>

          <div className="flex items-center justify-between py-3 border-y border-border">
            <div className="pr-4">
              <div className="text-sm font-bold">Highlight Low-Confidence Blocks</div>
              <div className="text-xs text-secondary mt-0.5">
                Visually flag handwriting blocks below 80% AI confidence for quick review.
              </div>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={prefs.highlightLowConfidence}
              onClick={() =>
                updatePref({ highlightLowConfidence: !prefs.highlightLowConfidence })
              }
              className={`px-3 py-1.5 text-xs font-bold border transition-colors flex-shrink-0 ${
                prefs.highlightLowConfidence
                  ? "bg-foreground text-background border-foreground"
                  : "bg-background text-secondary border-border"
              }`}
            >
              {prefs.highlightLowConfidence ? "ON" : "OFF"}
            </button>
          </div>

          <div>
            <div className="text-xs font-bold uppercase tracking-wider text-secondary mb-2">
              Keyboard Shortcuts
            </div>
            <div className="grid grid-cols-2 gap-2 text-xs">
              <div className="flex justify-between bg-sidebar px-3 py-2 border border-border">
                <span className="text-secondary">Upload PDF</span>
                <kbd className="font-bold">⌘ / Ctrl + U</kbd>
              </div>
              <div className="flex justify-between bg-sidebar px-3 py-2 border border-border">
                <span className="text-secondary">Navigate Pages</span>
                <kbd className="font-bold">← / →</kbd>
              </div>
            </div>
          </div>

          <div className="flex items-center justify-between text-xs pt-2">
            <span className="text-secondary uppercase tracking-wider font-bold">API Status</span>
            <span className="flex items-center gap-2 font-bold">
              <span
                className={`inline-block w-2 h-2 rounded-full ${
                  health === "healthy"
                    ? "bg-emerald-500"
                    : health === "degraded"
                    ? "bg-amber-500"
                    : health === "checking"
                    ? "bg-neutral-400 animate-pulse"
                    : "bg-red-500"
                }`}
              />
              {health === "healthy"
                ? "Connected"
                : health === "degraded"
                ? "Connected (Degraded)"
                : health === "checking"
                ? "Checking..."
                : "Offline"}
            </span>
          </div>
        </div>

        <div className="mt-6 pt-4 border-t border-border flex justify-end">
          <button
            type="button"
            onClick={onClose}
            className="px-5 py-2 text-xs font-bold uppercase tracking-widest bg-foreground text-background hover:opacity-90 transition-opacity"
          >
            Done
          </button>
        </div>
      </div>
    </div>
  );
}

export function SettingsModal({ open, onClose }: SettingsModalProps) {
  if (!open) return null;
  return <SettingsModalBody onClose={onClose} />;
}
