package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/zondaf12/daily-newspaper/internal/env"
)

var ErrNotFound = errors.New("object not found")

// Bucket is a Cloudflare R2 bucket, reached through R2's S3-compatible API.
type Bucket struct {
	client *s3.Client
	name   string
}

func Open() (*Bucket, error) {
	name := env.String("R2_BUCKET", "")
	accessKeyID := env.String("R2_ACCESS_KEY_ID", "")
	secretAccessKey := env.String("R2_SECRET_ACCESS_KEY", "")
	if name == "" || accessKeyID == "" || secretAccessKey == "" {
		return nil, errors.New("R2_BUCKET, R2_ACCESS_KEY_ID and R2_SECRET_ACCESS_KEY must all be set")
	}
	endpoint, err := endpointFromEnv()
	if err != nil {
		return nil, err
	}

	client := s3.New(s3.Options{
		Region:       "auto",
		BaseEndpoint: aws.String(endpoint),
		Credentials:  credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, ""),
		UsePathStyle: true,
	})
	return &Bucket{client: client, name: name}, nil
}

func endpointFromEnv() (string, error) {
	if endpoint := env.String("R2_ENDPOINT", ""); endpoint != "" {
		return endpoint, nil
	}
	accountID := env.String("R2_ACCOUNT_ID", "")
	if accountID == "" {
		return "", errors.New("set R2_ACCOUNT_ID, or R2_ENDPOINT for a local MinIO")
	}
	return fmt.Sprintf("https://%s.r2.cloudflarestorage.com", accountID), nil
}

func (b *Bucket) Put(ctx context.Context, key, contentType string, body []byte) error {
	_, err := b.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(b.name),
		Key:         aws.String(key),
		Body:        bytes.NewReader(body),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("upload %s: %w", key, err)
	}
	return nil
}

func (b *Bucket) Get(ctx context.Context, key string) ([]byte, error) {
	object, err := b.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(b.name),
		Key:    aws.String(key),
	})
	if err != nil {
		var noSuchKey *types.NoSuchKey
		if errors.As(err, &noSuchKey) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("download %s: %w", key, err)
	}
	defer object.Body.Close()
	return io.ReadAll(object.Body)
}
