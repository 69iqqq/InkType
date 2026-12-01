"use client";

import { useState, useCallback } from "react";
import { Sidebar } from "@/components/Sidebar";
import { Workspace } from "@/components/Workspace";
import { SettingsModal } from "@/components/SettingsModal";

export default function AppPage() {
  const [selectedDocId, setSelectedDocId] = useState<string | null>(null);
  const [newDocCounter, setNewDocCounter] = useState<number>(0);
  const [refreshTrigger, setRefreshTrigger] = useState<number>(0);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);

  const handleDelete = useCallback((id: string) => {
    setSelectedDocId((prev) => {
      if (prev === id) {
        setNewDocCounter((c) => c + 1);
        return null;
      }
      return prev;
    });
    setRefreshTrigger((prev) => prev + 1);
  }, []);

  const handleNewDocument = useCallback(() => {
    setSelectedDocId(null);
    setNewDocCounter((c) => c + 1);
  }, []);

  const handleDocumentChanged = useCallback((docId?: string) => {
    if (docId) {
      setSelectedDocId(docId);
    }
    setRefreshTrigger((prev) => prev + 1);
  }, []);

  return (
    <main className="flex h-full w-full overflow-hidden">
      <Sidebar
        selectedDocId={selectedDocId}
        onSelectDocument={(id) => setSelectedDocId(id)}
        onDeleteDocument={handleDelete}
        onNewDocument={handleNewDocument}
        onOpenSettings={() => setSettingsOpen(true)}
        refreshTrigger={refreshTrigger}
        mobileOpen={mobileMenuOpen}
        onCloseMobile={() => setMobileMenuOpen(false)}
      />
      <Workspace
        key={newDocCounter}
        selectedDocId={selectedDocId}
        onResetSelected={handleNewDocument}
        onDeleteDocument={handleDelete}
        onDocumentChanged={handleDocumentChanged}
        onOpenMobileMenu={() => setMobileMenuOpen(true)}
      />
      <SettingsModal open={settingsOpen} onClose={() => setSettingsOpen(false)} />
    </main>
  );
}
