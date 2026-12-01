package storage

import (
	"context"
	"io"
	"net/url"
	"strconv"
	"testing"
	"time"
)

func TestLocalStorageLifecycleAndSecurity(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()

	client, err := NewClientWithOptions(ctx, Options{
		AccountID:     "local",
		LocalBaseDir:  tmpDir,
		PublicBaseURL: "http://localhost:8080",
		SigningSecret: "test-hmac-secret",
	})
	if err != nil {
		t.Fatalf("failed to create local storage client: %v", err)
	}
	if !client.IsLocal() {
		t.Fatal("expected IsLocal() == true")
	}

	key := "uploads/user_123/doc_456/notes.pdf"
	payload := []byte("%PDF-1.7 sample content")

	// Exists before upload should be false
	exists, err := client.Exists(ctx, key)
	if err != nil || exists {
		t.Fatalf("expected exists=false, got exists=%v err=%v", exists, err)
	}

	// Upload
	if err := client.Upload(ctx, key, payload); err != nil {
		t.Fatalf("upload failed: %v", err)
	}

	// Exists after upload
	exists, err = client.Exists(ctx, key)
	if err != nil || !exists {
		t.Fatalf("expected exists=true, got exists=%v err=%v", exists, err)
	}

	// Read back
	r, err := client.GetFile(ctx, key)
	if err != nil {
		t.Fatalf("get file failed: %v", err)
	}
	gotBytes, _ := io.ReadAll(r)
	_ = r.Close()
	if string(gotBytes) != string(payload) {
		t.Fatalf("got %q, want %q", string(gotBytes), string(payload))
	}

	// Presigned upload URL verification
	presigned, err := client.GeneratePresignedUploadURL(ctx, key, 5*time.Minute)
	if err != nil {
		t.Fatalf("presign failed: %v", err)
	}
	parsed, err := url.Parse(presigned)
	if err != nil {
		t.Fatalf("invalid presigned url: %v", err)
	}
	q := parsed.Query()
	exp, err := strconv.ParseInt(q.Get("expires"), 10, 64)
	if err != nil {
		t.Fatalf("missing expires param: %v", err)
	}
	if err := client.VerifyLocalUploadSignature(q.Get("key"), exp, q.Get("sig")); err != nil {
		t.Fatalf("expected valid signature, got error: %v", err)
	}
	if err := client.VerifyLocalUploadSignature(q.Get("key"), exp, "tampered-sig"); err == nil {
		t.Fatal("expected error for tampered signature")
	}
	if err := client.VerifyLocalUploadSignature(q.Get("key"), time.Now().Add(-10*time.Second).Unix(), q.Get("sig")); err == nil {
		t.Fatal("expected error for expired signature")
	}

	// Path traversal prevention
	for _, badKey := range []string{"../etc/passwd", "/absolute/path", `..\..\secret`, "uploads/../../escape.pdf"} {
		if err := client.Upload(ctx, badKey, payload); err == nil {
			t.Errorf("expected path traversal rejection for %q", badKey)
		}
	}

	// Delete
	if err := client.DeleteFile(ctx, key); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	exists, _ = client.Exists(ctx, key)
	if exists {
		t.Fatal("expected file to be deleted")
	}
}
