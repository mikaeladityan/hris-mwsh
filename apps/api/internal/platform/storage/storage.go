// Package storage is the object storage of the API: one S3-compatible client (AWS S3, Cloudflare R2,
// MinIO). It satisfies deps.Storage, the interface that the modules take. A module test passes a fake
// of that interface, so no test calls the network.
//
// The database holds only the key of an object. A download goes through a short-lived signed URL
// (PresignGet), never through the API.
package storage

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// awsEndpoint is the host of AWS S3. An empty endpoint in the config means it.
const awsEndpoint = "s3.amazonaws.com"

// Config is what the S3 client needs. It comes from S3_* in internal/platform/config.
type Config struct {
	// Endpoint is the URL of a non-AWS service (R2, MinIO, Spaces). Empty means AWS S3.
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
}

// S3 is the S3-compatible object storage. The zero value is not usable: build one with New.
type S3 struct {
	client *minio.Client
	bucket string
}

// New returns an S3 client. It makes no network call: the region is set, so the client never looks
// up the bucket location.
func New(cfg Config) (*S3, error) {
	if cfg.Bucket == "" {
		return nil, fmt.Errorf("storage: the bucket name is empty")
	}
	host, secure, err := parseEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	client, err := minio.New(host, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure: secure,
		Region: cfg.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("storage: build client: %w", err)
	}
	return &S3{client: client, bucket: cfg.Bucket}, nil
}

// parseEndpoint reads S3_ENDPOINT: a URL such as https://acct.r2.cloudflarestorage.com or
// http://127.0.0.1:9000. A bare host:port counts as https. Empty means AWS S3.
func parseEndpoint(raw string) (host string, secure bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return awsEndpoint, true, nil
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false, fmt.Errorf("storage: S3_ENDPOINT must be an http or https URL")
	}
	return u.Host, u.Scheme == "https", nil
}

// GenerateKey returns a random key: <module>/<entityID>/<uuid>.<ext>. A leading dot of ext is dropped.
// The name is random, so a guess cannot reach another object and a replaced file never reuses a key.
func GenerateKey(module, entityID, ext string) string {
	return fmt.Sprintf("%s/%s/%s.%s", module, entityID, uuid.NewString(), strings.TrimPrefix(ext, "."))
}

// Put stores the bytes under the key with the content type.
func (s *S3) Put(ctx context.Context, key string, body []byte, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(body), int64(len(body)), minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("storage: put %q: %w", key, err)
	}
	return nil
}

// Delete removes the object under the key. S3 answers success for a key that is not there.
func (s *S3) Delete(ctx context.Context, key string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("storage: delete %q: %w", key, err)
	}
	return nil
}

// PresignGet returns a signed download URL of the key that is valid for ttl. It is a local
// computation: it makes no network call.
func (s *S3) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	u, err := s.client.PresignedGetObject(ctx, s.bucket, key, ttl, nil)
	if err != nil {
		return "", fmt.Errorf("storage: presign %q: %w", key, err)
	}
	return u.String(), nil
}
