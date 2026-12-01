-- Production enhancements: document templates, file size metadata, and job deduplication

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS template VARCHAR(50) NOT NULL DEFAULT 'minimal',
    ADD COLUMN IF NOT EXISTS file_size BIGINT;

-- Prevent duplicate active DOCUMENT_PROCESS or DOCUMENT_RECONCILE jobs for the same document
CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_unique_active_doc_job
    ON jobs (document_id, type)
    WHERE status IN ('pending', 'processing')
      AND type IN ('DOCUMENT_PROCESS', 'DOCUMENT_RECONCILE');

---- create above / drop below ----

DROP INDEX IF EXISTS idx_jobs_unique_active_doc_job;
ALTER TABLE documents
    DROP COLUMN IF EXISTS file_size,
    DROP COLUMN IF EXISTS template;
