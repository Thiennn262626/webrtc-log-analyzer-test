package db

import (
	"context"
	"fmt"
	"io"
	"webrtc-log-analyzer/internal/config"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ObjectStorage defines S3/MinIO operations used across modules.
type ObjectStorage interface {
	EnsureBucket(ctx context.Context, bucketName string) error
	GetObjectStream(ctx context.Context, bucketName, objectName string) (io.ReadCloser, error)
}

type MinIOClient struct {
	raw *minio.Client
}

func NewMinIOClient(cfg *config.Config) (*MinIOClient, error) {
	c, err := minio.New(cfg.S3Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.S3AccessKey, cfg.S3SecretKey, ""),
		Secure: cfg.S3UseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize MinIO client: %w", err)
	}
	return &MinIOClient{raw: c}, nil
}

func (c *MinIOClient) EnsureBucket(ctx context.Context, bucketName string) error {
	exists, err := c.raw.BucketExists(ctx, bucketName)
	if err != nil {
		return fmt.Errorf("check bucket exists: %w", err)
	}
	if !exists {
		if err := c.raw.MakeBucket(ctx, bucketName, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("make bucket %s: %w", bucketName, err)
		}
	}
	return nil
}

func (c *MinIOClient) GetObjectStream(ctx context.Context, bucketName, objectName string) (io.ReadCloser, error) {
	obj, err := c.raw.GetObject(ctx, bucketName, objectName, minio.GetObjectOptions{})
	if err != nil {
		return nil, fmt.Errorf("get object %s: %w", objectName, err)
	}
	if _, err := obj.Stat(); err != nil {
		_ = obj.Close()
		return nil, fmt.Errorf("stat object %s: %w", objectName, err)
	}
	return obj, nil
}
