import type { DocumentTemplate } from "./preferences";

export type DocumentStatus = "uploaded" | "processing" | "completed" | "failed";

export interface GraphNodeData {
  id: string;
  label?: string;
}

export interface GraphEdgeData {
  from: string;
  to: string;
  label?: string;
  directed?: boolean;
}

export interface DocumentBlockContent {
  text?: string;
  typst?: string;
  svg?: string;
  level?: number;
  language?: string;
  kind?: string;
  title?: string;
  boxed?: boolean;
  ordered?: boolean;
  directed?: boolean;
  nodes?: (GraphNodeData | string)[];
  edges?: GraphEdgeData[];
  steps?: string[];
  items?: string[];
  headers?: string[];
  rows?: string[][];
  [key: string]: unknown;
}

export interface DocumentBlock {
  id: string;
  type: string;
  confidence?: number;
  content?: DocumentBlockContent;
}

export interface DocumentPage {
  page_number: number;
  status: string;
  error?: string;
  image_url?: string;
  blocks: DocumentBlock[];
}

export interface DocumentRecord {
  id: string;
  clerk_user_id?: string;
  original_filename: string;
  input_object_key?: string;
  output_object_key?: string | null;
  page_count?: number | null;
  status: DocumentStatus | string;
  template?: DocumentTemplate | string;
  file_size?: number | null;
  error?: string | null;
  created_at: string;
  updated_at?: string;
}

export interface DocumentLogEntry {
  id: number | string;
  level: "info" | "warn" | "error" | string;
  stage: string;
  message: string;
  created_at: string;
}

export interface DocumentDetail extends DocumentRecord {
  pages: DocumentPage[];
  logs?: DocumentLogEntry[];
  pdf_url?: string;
  markdown_url?: string;
  original_url?: string;
}

export interface WSProgressMessage {
  status?: DocumentStatus | string;
  pages_total?: number;
  pages_completed?: number;
  pages_failed?: number;
  template?: DocumentTemplate | string;
  logs?: DocumentLogEntry[];
  error?: string;
}

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(message: string, status: number, code = "API_ERROR") {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export function getApiBase(): string {
  return (process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080/api/v1").replace(/\/+$/, "");
}

export function getServerOrigin(): string {
  const apiBase = getApiBase();
  return apiBase.replace(/\/api\/v1$/, "");
}

export async function getAuthToken(): Promise<string> {
  if (typeof window === "undefined") return "";

  if (window.Clerk?.session) {
    const token = await window.Clerk.session.getToken();
    if (token) return token;
  }

  for (let i = 0; i < 30; i++) {
    await new Promise((resolve) => setTimeout(resolve, 100));
    if (window.Clerk?.session) {
      const token = await window.Clerk.session.getToken();
      if (token) return token;
    }
  }

  return "";
}

async function parseErrorResponse(res: Response, fallback: string): Promise<ApiError> {
  try {
    const data = (await res.json()) as { message?: string; code?: string };
    return new ApiError(data.message || fallback, res.status, data.code || "API_ERROR");
  } catch {
    return new ApiError(`${fallback} (${res.status} ${res.statusText})`, res.status);
  }
}

export async function listDocuments(query = "", tokenOverride?: string): Promise<DocumentRecord[]> {
  const token = tokenOverride || (await getAuthToken());
  if (!token) return [];

  const params = new URLSearchParams();
  if (query.trim()) params.set("q", query.trim());
  const qs = params.toString();

  const res = await fetch(`${getApiBase()}/documents${qs ? `?${qs}` : ""}`, {
    headers: { Authorization: `Bearer ${token}` },
  });

  if (!res.ok) {
    throw await parseErrorResponse(res, "Failed to load documents");
  }

  const data = (await res.json()) as DocumentRecord[] | null;
  return Array.isArray(data) ? data : [];
}

export async function getDocument(id: string, tokenOverride?: string): Promise<DocumentDetail> {
  const token = tokenOverride || (await getAuthToken());
  const res = await fetch(`${getApiBase()}/documents/${id}`, {
    headers: { Authorization: `Bearer ${token}` },
  });

  if (!res.ok) {
    throw await parseErrorResponse(res, "Failed to load document");
  }

  return (await res.json()) as DocumentDetail;
}

export async function uploadDocument(
  file: File,
  options?: {
    template?: DocumentTemplate;
    onStageChange?: (stage: string) => void;
  }
): Promise<DocumentRecord> {
  const token = await getAuthToken();
  if (!token) {
    throw new ApiError("Authentication session expired. Please sign in again.", 401, "UNAUTHORIZED");
  }

  const apiBase = getApiBase();

  options?.onStageChange?.("Creating document record...");
  const createRes = await fetch(`${apiBase}/documents`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({
      filename: file.name,
      template: options?.template || "minimal",
      file_size: file.size,
    }),
  });

  if (!createRes.ok) {
    throw await parseErrorResponse(createRes, "Failed to initialize document upload");
  }

  const createData = (await createRes.json()) as {
    upload_url: string;
    document: DocumentRecord;
  };

  options?.onStageChange?.("Uploading PDF to storage...");
  const uploadRes = await fetch(createData.upload_url, {
    method: "PUT",
    body: file,
    headers: {
      "Content-Type": file.type || "application/pdf",
    },
  });

  if (!uploadRes.ok) {
    throw await parseErrorResponse(uploadRes, "Failed to upload PDF file");
  }

  options?.onStageChange?.("Queuing AI transcription & typesetting...");
  const convertRes = await fetch(`${apiBase}/documents/${createData.document.id}/convert`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${token}`,
    },
  });

  if (!convertRes.ok) {
    throw await parseErrorResponse(convertRes, "Failed to start document conversion");
  }

  return { ...createData.document, status: "processing" };
}

export async function retryDocumentConversion(id: string, force = false): Promise<void> {
  const token = await getAuthToken();
  const res = await fetch(`${getApiBase()}/documents/${id}/convert${force ? "?force=true" : ""}`, {
    method: "POST",
    headers: { Authorization: `Bearer ${token}` },
  });

  if (!res.ok) {
    throw await parseErrorResponse(res, "Failed to retry conversion");
  }
}

export async function recompileDocument(id: string, template: DocumentTemplate): Promise<void> {
  const token = await getAuthToken();
  const res = await fetch(`${getApiBase()}/documents/${id}/recompile`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ template }),
  });

  if (!res.ok) {
    throw await parseErrorResponse(res, "Failed to recompile document");
  }
}

export async function updatePageBlocks(
  id: string,
  pageNumber: number,
  blocks: DocumentBlock[],
  recompile = true
): Promise<void> {
  const token = await getAuthToken();
  const res = await fetch(`${getApiBase()}/documents/${id}/pages/${pageNumber}`, {
    method: "PATCH",
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ blocks, recompile }),
  });

  if (!res.ok) {
    throw await parseErrorResponse(res, "Failed to save page edits");
  }
}

export async function deleteDocument(id: string): Promise<boolean> {
  const token = await getAuthToken();
  const res = await fetch(`${getApiBase()}/documents/${id}`, {
    method: "DELETE",
    headers: { Authorization: `Bearer ${token}` },
  });

  return res.ok;
}

export async function downloadDocumentFile(
  id: string,
  format: "pdf" | "md" | "original",
  originalFilename?: string
): Promise<void> {
  const token = await getAuthToken();
  const res = await fetch(`${getApiBase()}/documents/${id}/download?format=${format}`, {
    headers: { Authorization: `Bearer ${token}` },
  });

  if (!res.ok) {
    throw await parseErrorResponse(res, `Failed to download ${format.toUpperCase()} file`);
  }

  const blob = await res.blob();
  const stem = (originalFilename || "document").replace(/\.pdf$/i, "");
  const downloadName =
    format === "md"
      ? `${stem}.md`
      : format === "original"
      ? `${stem}.pdf`
      : `${stem}-typeset.pdf`;

  const objectUrl = URL.createObjectURL(blob);
  const a = window.document.createElement("a");
  a.href = objectUrl;
  a.download = downloadName;
  window.document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
}

export async function fetchMarkdownText(id: string): Promise<string> {
  const token = await getAuthToken();
  const res = await fetch(`${getApiBase()}/documents/${id}/download?format=md`, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) {
    throw await parseErrorResponse(res, "Failed to fetch Markdown");
  }
  return res.text();
}

export async function fetchProtectedBlobUrl(pathOrUrl: string): Promise<string> {
  const token = await getAuthToken();
  const fullUrl = pathOrUrl.startsWith("http") ? pathOrUrl : `${getServerOrigin()}${pathOrUrl}`;
  const res = await fetch(fullUrl, {
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) {
    throw await parseErrorResponse(res, "Failed to load resource");
  }
  const blob = await res.blob();
  return URL.createObjectURL(blob);
}

export async function checkBackendHealth(): Promise<{ status: string; environment?: string }> {
  const res = await fetch(`${getServerOrigin()}/status`);
  if (!res.ok) {
    throw new Error(`Status ${res.status}`);
  }
  return (await res.json()) as { status: string; environment?: string };
}
