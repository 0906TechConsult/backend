// Package s3 provides S3/MinIO object storage presigned URLs and lifecycle helpers.
package s3

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
)

// MaxUploadBytes caps presigned attachment uploads at 25 MiB.
const MaxUploadBytes int64 = 25 * 1024 * 1024 // 25 MiB

var allowedContentTypes = map[string]struct{}{
	"application/pdf": {},
	"image/png":       {},
	"image/jpeg":      {},
	"image/webp":      {},
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": {},
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   {},
}

// PresignResult holds the presigned upload URL and metadata returned to the frontend.
type PresignResult struct {
	URL       string    `json:"upload_url"`
	S3Key     string    `json:"s3_key"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Client wraps AWS S3 v2 for presigned uploads/downloads (AWS S3, R2, MinIO).
type Client struct {
	s3Client   *s3.Client
	presigner  *s3.PresignClient
	bucket     string
	presignTTL time.Duration
}

// NewClient creates an S3 client configured for production S3 or local MinIO.
func NewClient(ctx context.Context, cfg config.S3Config) (*Client, error) {
	opts := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.Region),
	}
	if cfg.AccessKey != "" && cfg.SecretKey != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, ""),
		))
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if cfg.Endpoint != "" {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
		}
		o.UsePathStyle = cfg.UsePathStyle
	})

	return &Client{
		s3Client:   client,
		presigner:  s3.NewPresignClient(client),
		bucket:     cfg.Bucket,
		presignTTL: cfg.PresignTTL,
	}, nil
}

// Ping checks connectivity and bucket availability for readiness probes.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.s3Client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(c.bucket),
	})
	return err
}

// EnsureBucket verifies the configured S3 bucket exists and creates it if missing (useful for MinIO/local dev).
func (c *Client) EnsureBucket(ctx context.Context) error {
	_, err := c.s3Client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(c.bucket),
	})
	if err == nil {
		return nil
	}
	_, createErr := c.s3Client.CreateBucket(ctx, &s3.CreateBucketInput{
		Bucket: aws.String(c.bucket),
	})
	return createErr
}

// PresignPut generates a short-lived presigned PUT URL for inquiry attachments.
func (c *Client) PresignPut(ctx context.Context, filename, contentType string, sizeBytes int64) (*PresignResult, error) {
	return c.PresignAssetPut(ctx, "inquiries", filename, contentType, sizeBytes)
}

// PresignAssetPut generates a short-lived presigned PUT URL under a specific S3 key prefix.
func (c *Client) PresignAssetPut(ctx context.Context, prefix, filename, contentType string, sizeBytes int64) (*PresignResult, error) {
	if sizeBytes <= 0 || sizeBytes > MaxUploadBytes {
		return nil, domain.NewValidationError("file size out of bounds", map[string]string{
			"size_bytes": fmt.Sprintf("must be between 1 and %d bytes", MaxUploadBytes),
		})
	}

	ct := strings.ToLower(strings.TrimSpace(contentType))
	if _, ok := allowedContentTypes[ct]; !ok {
		return nil, domain.NewValidationError("unsupported content type", map[string]string{
			"content_type": "allowed types: pdf, png, jpeg, webp, docx, pptx",
		})
	}

	cleanExt := strings.ToLower(filepath.Ext(filepath.Base(filename)))
	key := fmt.Sprintf("%s/%s/%s%s", strings.Trim(prefix, "/"), time.Now().UTC().Format("2006/01/02"), uuid.NewString(), cleanExt)

	out, err := c.presigner.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(ct),
		ContentLength: aws.Int64(sizeBytes),
	}, s3.WithPresignExpires(c.presignTTL))
	if err != nil {
		return nil, fmt.Errorf("presign put object: %w", err)
	}

	return &PresignResult{
		URL:       out.URL,
		S3Key:     key,
		ExpiresAt: time.Now().UTC().Add(c.presignTTL),
	}, nil
}

// ObjectExists verifies that an uploaded object actually exists in S3 before linking it to an inquiry.
func (c *Client) ObjectExists(ctx context.Context, s3Key string) (bool, error) {
	_, err := c.s3Client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(s3Key),
	})
	if err != nil {
		return false, nil
	}
	return true, nil
}

// DeleteObject removes an object from S3 (used by background cleanup for stale pending uploads).
func (c *Client) DeleteObject(ctx context.Context, s3Key string) error {
	_, err := c.s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(s3Key),
	})
	return err
}

// PresignGet generates a short-lived presigned GET URL with forced attachment disposition to prevent inline XSS.
func (c *Client) PresignGet(ctx context.Context, s3Key, filename string) (string, error) {
	safeName := filepath.Base(strings.TrimSpace(filename))
	if safeName == "" || safeName == "." || safeName == ".." {
		safeName = "attachment"
	}
	out, err := c.presigner.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket:                     aws.String(c.bucket),
		Key:                        aws.String(s3Key),
		ResponseContentDisposition: aws.String(fmt.Sprintf("attachment; filename=%q", safeName)),
	}, s3.WithPresignExpires(c.presignTTL))
	if err != nil {
		return "", fmt.Errorf("presign get object: %w", err)
	}
	return out.URL, nil
}

// PutObjectBytes uploads raw bytes (such as generated PDF reports) directly to S3/MinIO.
func (c *Client) PutObjectBytes(ctx context.Context, s3Key, contentType string, data []byte) error {
	_, err := c.s3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(s3Key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(int64(len(data))),
		Body:          bytes.NewReader(data),
	})
	if err != nil {
		return fmt.Errorf("put object bytes: %w", err)
	}
	return nil
}
