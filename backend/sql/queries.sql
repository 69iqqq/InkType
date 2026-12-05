-- name: CreateDocument :one
INSERT INTO documents (
    clerk_user_id, original_filename, input_object_key, status, template, file_size
) VALUES (
    $1, $2, $3, 'uploaded', $4, $5
)
RETURNING id, clerk_user_id, original_filename, input_object_key, output_object_key, page_count, status, template, file_size, error, created_at, updated_at;

-- name: GetDocument :one
SELECT id, clerk_user_id, original_filename, input_object_key, output_object_key, page_count, status, template, file_size, error, created_at, updated_at
FROM documents
WHERE id = $1 AND clerk_user_id = $2;

-- name: ListDocuments :many
SELECT id, clerk_user_id, original_filename, input_object_key, output_object_key, page_count, status, template, file_size, error, created_at, updated_at
FROM documents
WHERE clerk_user_id = $1
  AND ($2::text = '' OR original_filename ILIKE '%' || $2::text || '%')
ORDER BY created_at DESC
LIMIT $3 OFFSET $4;

-- name: DeleteDocument :exec
DELETE FROM documents
WHERE id = $1 AND clerk_user_id = $2;

-- name: GetDocumentByID :one
SELECT id, clerk_user_id, original_filename, input_object_key, output_object_key, page_count, status, template, file_size, error, created_at, updated_at
FROM documents
WHERE id = $1;

-- name: UpdateDocumentStatus :exec
UPDATE documents
SET status = $2,
    page_count = COALESCE(NULLIF($3::integer, 0), page_count),
    error = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: UpdateDocumentTemplate :exec
UPDATE documents
SET template = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND clerk_user_id = $3;

-- name: ResetDocumentForRetry :exec
UPDATE documents
SET status = 'processing',
    error = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND clerk_user_id = $2;

-- name: CompleteDocument :exec
UPDATE documents
SET status = 'completed',
    output_object_key = $2,
    error = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: FailDocument :exec
UPDATE documents
SET status = 'failed',
    error = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: EnqueueJob :one
INSERT INTO jobs (
    document_id, document_page_id, type, status
) VALUES (
    $1, $2, $3, 'pending'
)
RETURNING id, document_id, document_page_id, type, status, created_at;

-- name: EnqueueUniqueDocumentJob :exec
INSERT INTO jobs (
    document_id, document_page_id, type, status
) VALUES (
    $1, NULL, $2, 'pending'
)
ON CONFLICT DO NOTHING;

-- name: ClaimJob :one
UPDATE jobs
SET status = 'processing',
    attempts = attempts + 1,
    started_at = CURRENT_TIMESTAMP,
    available_at = CURRENT_TIMESTAMP + ($1::integer * interval '1 second')
WHERE id = (
    SELECT id
    FROM jobs
    WHERE (status = 'pending' AND available_at <= CURRENT_TIMESTAMP)
       OR (status = 'processing' AND available_at < CURRENT_TIMESTAMP)
    ORDER BY created_at ASC
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
RETURNING id, document_id, document_page_id, type, status, attempts, available_at, started_at, completed_at, error, created_at, updated_at;

-- name: ExtendJobLease :exec
UPDATE jobs
SET available_at = CURRENT_TIMESTAMP + ($2::integer * interval '1 second'),
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1 AND status = 'processing';

-- name: ResetJobForRetry :exec
UPDATE jobs
SET status = 'pending',
    available_at = CURRENT_TIMESTAMP + ($2::integer * interval '1 second'),
    error = $3,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: CompleteJob :exec
UPDATE jobs
SET status = 'completed',
    completed_at = CURRENT_TIMESTAMP,
    error = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: FailJob :exec
UPDATE jobs
SET status = 'failed',
    error = $2,
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: CreateDocumentPage :one
INSERT INTO document_pages (
    document_id, page_number, image_object_key, embedded_text, status
) VALUES (
    $1, $2, $3, $4, 'pending'
) RETURNING id, document_id, page_number, image_object_key, extracted_json, ocr_result, embedded_text, status, error, created_at, updated_at;

-- name: GetDocumentPage :one
SELECT id, document_id, page_number, image_object_key, extracted_json, ocr_result, embedded_text, status, error, created_at, updated_at
FROM document_pages
WHERE id = $1;

-- name: GetDocumentPageByNumber :one
SELECT id, document_id, page_number, image_object_key, extracted_json, ocr_result, embedded_text, status, error, created_at, updated_at
FROM document_pages
WHERE document_id = $1 AND page_number = $2;

-- name: GetPendingDocumentPages :many
SELECT id, document_id, page_number, image_object_key, extracted_json, ocr_result, embedded_text, status, error, created_at, updated_at
FROM document_pages
WHERE document_id = $1 AND status = 'pending'
ORDER BY page_number ASC;

-- name: GetDocumentPages :many
SELECT id, document_id, page_number, image_object_key, extracted_json, ocr_result, embedded_text, status, error, created_at, updated_at
FROM document_pages
WHERE document_id = $1
ORDER BY page_number ASC;

-- name: DeleteDocumentPages :exec
DELETE FROM document_pages
WHERE document_id = $1;

-- name: CountUnfinishedPages :one
SELECT COUNT(*)::integer AS count
FROM document_pages
WHERE document_id = $1 AND status NOT IN ('completed', 'failed');

-- name: UpdateDocumentPageStatus :exec
UPDATE document_pages
SET status = $2,
    extracted_json = COALESCE($3, extracted_json),
    ocr_result = COALESCE($4, ocr_result),
    embedded_text = COALESCE($5, embedded_text),
    error = COALESCE($6, error),
    updated_at = CURRENT_TIMESTAMP
WHERE id = $1;

-- name: UpdateDocumentPageExtractedJSON :exec
UPDATE document_pages
SET extracted_json = $2::jsonb,
    status = 'completed',
    error = NULL,
    updated_at = CURRENT_TIMESTAMP
WHERE document_id = $1 AND page_number = $3;

-- name: AppendDocumentLog :exec
INSERT INTO document_logs (document_id, level, stage, message)
VALUES ($1, $2, $3, $4);

-- name: GetDocumentLogs :many
SELECT id, document_id, level, stage, message, created_at
FROM document_logs
WHERE document_id = $1 AND id > $2
ORDER BY id ASC
LIMIT 200;
