package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

type Options struct {
	AccountID       string
	AccessKeyID     string
	SecretAccessKey string
	BucketName      string
	LocalBaseDir    string
	PublicBaseURL   string
	SigningSecret   string
}

type Client struct {
	s3Client      *s3.Client
	presign       *s3.PresignClient
	bucketName    string
	isLocal       bool
	baseDir       string
	publicBaseURL string
	signingSecret string
}

func NewClient(ctx context.Context, accountID, accessKeyID, secretAccessKey, bucketName string) (*Client, error) {
	return NewClientWithOptions(ctx, Options{
		AccountID:       accountID,
		AccessKeyID:     accessKeyID,
		SecretAccessKey: secretAccessKey,
		BucketName:      bucketName,
	})
}

func NewClientWithOptions(ctx context.Context, opts Options) (*Client, error) {
	if opts.AccountID == "local" {
		baseDir := opts.LocalBaseDir
		if baseDir == "" {
			baseDir = "./uploads"
		}
		absBaseDir, err := filepath.Abs(baseDir)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve local storage path: %w", err)
		}
		if err := os.MkdirAll(absBaseDir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create local storage directory: %w", err)
		}

		publicBaseURL := strings.TrimRight(opts.PublicBaseURL, "/")
		if publicBaseURL == "" {
			publicBaseURL = "http://localhost:8080"
		}

		signingSecret := opts.SigningSecret
		if signingSecret == "" {
			signingSecret = "inktype-local-dev-signing-secret"
		}

		return &Client{
			isLocal:       true,
			baseDir:       absBaseDir,
			publicBaseURL: publicBaseURL,
			signingSecret: signingSecret,
		}, nil
	}

	if opts.AccountID == "" || opts.AccessKeyID == "" || opts.SecretAccessKey == "" || opts.BucketName == "" {
		return nil, fmt.Errorf("missing required R2 configuration")
	}

	endpoint := fmt.Sprintf("https://%s.r2.cloudflarestorage.com", opts.AccountID)
	if strings.HasPrefix(opts.AccountID, "http://") || strings.HasPrefix(opts.AccountID, "https://") {
		endpoint = opts.AccountID
	}

	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(opts.AccessKeyID, opts.SecretAccessKey, "")),
		config.WithRegion("auto"),
	)
	if err != nil {
		return nil, fmt.Errorf("unable to load AWS config: %w", err)
	}

	s3c := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})
	presignClient := s3.NewPresignClient(s3c)

	return &Client{
		s3Client:   s3c,
		presign:    presignClient,
		bucketName: opts.BucketName,
	}, nil
}

func (c *Client) IsLocal() bool {
	return c.isLocal
}

// GeneratePresignedUploadURL creates an expiring presigned PUT URL for S3/R2
// or an HMAC-signed expiring URL for local disk mode.
func (c *Client) GeneratePresignedUploadURL(ctx context.Context, objectKey string, lifetime time.Duration) (string, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return "", err
	}

	if c.isLocal {
		expires := time.Now().UTC().Add(lifetime).Unix()
		sig := c.signLocalUpload(objectKey, expires)
		q := url.Values{}
		q.Set("key", objectKey)
		q.Set("expires", strconv.FormatInt(expires, 10))
		q.Set("sig", sig)
		return fmt.Sprintf("%s/api/v1/local-upload?%s", c.publicBaseURL, q.Encode()), nil
	}

	req, err := c.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.bucketName),
		Key:    aws.String(objectKey),
	}, s3.WithPresignExpires(lifetime))
	if err != nil {
		return "", fmt.Errorf("failed to generate presigned url: %w", err)
	}
	return req.URL, nil
}

// VerifyLocalUploadSignature verifies the HMAC signature and expiration timestamp for local uploads.
func (c *Client) VerifyLocalUploadSignature(objectKey string, expiresUnix int64, signature string) error {
	if !c.isLocal {
		return errors.New("local upload is disabled in cloud storage mode")
	}
	if err := validateObjectKey(objectKey); err != nil {
		return err
	}
	if expiresUnix <= 0 || time.Now().UTC().Unix() > expiresUnix {
		return errors.New("upload URL has expired")
	}
	expected := c.signLocalUpload(objectKey, expiresUnix)
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return errors.New("invalid upload signature")
	}
	return nil
}

func (c *Client) signLocalUpload(objectKey string, expiresUnix int64) string {
	mac := hmac.New(sha256.New, []byte(c.signingSecret))
	mac.Write([]byte(objectKey))
	mac.Write([]byte("|"))
	mac.Write([]byte(strconv.FormatInt(expiresUnix, 10)))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Client) Upload(ctx context.Context, objectKey string, data []byte) error {
	if err := validateObjectKey(objectKey); err != nil {
		return err
	}

	if c.isLocal {
		fullPath, err := c.safeLocalPath(objectKey)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return fmt.Errorf("failed to create local directories: %w", err)
		}
		return os.WriteFile(fullPath, data, 0644)
	}

	contentType := detectContentType(objectKey)
	_, err := c.s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(c.bucketName),
		Key:         aws.String(objectKey),
		Body:        bytes.NewReader(data),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("failed to upload object: %w", err)
	}
	return nil
}

func (c *Client) GetFile(ctx context.Context, objectKey string) (io.ReadCloser, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return nil, err
	}

	if c.isLocal {
		fullPath, err := c.safeLocalPath(objectKey)
		if err != nil {
			return nil, err
		}
		return os.Open(fullPath)
	}

	out, err := c.s3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucketName),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get object: %w", err)
	}
	return out.Body, nil
}

func (c *Client) Exists(ctx context.Context, objectKey string) (bool, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return false, err
	}

	if c.isLocal {
		fullPath, err := c.safeLocalPath(objectKey)
		if err != nil {
			return false, err
		}
		info, err := os.Stat(fullPath)
		if err != nil {
			if os.IsNotExist(err) {
				return false, nil
			}
			return false, err
		}
		return !info.IsDir(), nil
	}

	_, err := c.s3Client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucketName),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NotFound" || apiErr.ErrorCode() == "NoSuchKey") {
			return false, nil
		}
		return false, fmt.Errorf("failed to head object: %w", err)
	}
	return true, nil
}

func (c *Client) DeleteFile(ctx context.Context, objectKey string) error {
	if err := validateObjectKey(objectKey); err != nil {
		return err
	}

	if c.isLocal {
		fullPath, err := c.safeLocalPath(objectKey)
		if err != nil {
			return err
		}
		if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("failed to delete local object: %w", err)
		}
		return nil
	}

	_, err := c.s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucketName),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		return fmt.Errorf("failed to delete object: %w", err)
	}
	return nil
}

func validateObjectKey(objectKey string) error {
	if objectKey == "" {
		return errors.New("object key is empty")
	}
	if strings.Contains(objectKey, "\x00") {
		return errors.New("invalid object key")
	}
	cleaned := filepath.Clean(strings.ReplaceAll(objectKey, "\\", "/"))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "..") || filepath.IsAbs(cleaned) || strings.HasPrefix(objectKey, "/") || strings.HasPrefix(objectKey, "\\") {
		return errors.New("invalid object key path")
	}
	return nil
}

func (c *Client) safeLocalPath(objectKey string) (string, error) {
	if err := validateObjectKey(objectKey); err != nil {
		return "", err
	}
	relPath := filepath.FromSlash(objectKey)
	fullPath := filepath.Clean(filepath.Join(c.baseDir, relPath))
	rel, err := filepath.Rel(c.baseDir, fullPath)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", errors.New("object key escapes storage root")
	}
	return fullPath, nil
}

func detectContentType(objectKey string) string {
	switch strings.ToLower(filepath.Ext(objectKey)) {
	case ".pdf":
		return "application/pdf"
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".json":
		return "application/json"
	default:
		return "application/octet-stream"
	}
}
