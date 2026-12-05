-- Live pipeline execution logs per document for real-time console streaming

CREATE TABLE IF NOT EXISTS document_logs (
    id BIGSERIAL PRIMARY KEY,
    document_id UUID NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    level VARCHAR(16) NOT NULL DEFAULT 'info',
    stage VARCHAR(32) NOT NULL DEFAULT 'pipeline',
    message TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_document_logs_doc_id ON document_logs (document_id, id ASC);

---- create above / drop below ----

DROP INDEX IF EXISTS idx_document_logs_doc_id;
DROP TABLE IF EXISTS document_logs;
