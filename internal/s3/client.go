package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var ErrBucketNotFound = errors.New("storage bucket not found")

type Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	UseSSL          bool
}

type Client struct {
	s3     *minio.Client
	bucket string
}

func NewClient(config Config) (*Client, error) {
	s3Client, err := minio.New(
		config.Endpoint,
		&minio.Options{
			Creds: credentials.NewStaticV4(
				config.AccessKeyID,
				config.SecretAccessKey,
				"",
			),
			Secure:       config.UseSSL,
			Region:       config.Region,
			BucketLookup: minio.BucketLookupPath,
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"create S3 client: %w",
			err,
		)
	}

	return &Client{
		s3:     s3Client,
		bucket: config.Bucket,
	}, nil
}

func (c *Client) CheckBucket(ctx context.Context) error {
	exists, err := c.s3.BucketExists(ctx, c.bucket)
	if err != nil {
		return fmt.Errorf("check storage bucket: %w", err)
	}
	if !exists {
		return ErrBucketNotFound
	}

	return nil
}

func (c *Client) Upload(ctx context.Context, objectKey string, reader io.Reader, size int64, contentType string) error {
	_, err := c.s3.PutObject(ctx, c.bucket, objectKey, reader, size, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("upload object: %w", err)
	}

	return nil
}

func (c *Client) PresignedGetURL(ctx context.Context, objectKey string, expires time.Duration) (string, error) {
	objectURL, err := c.s3.PresignedGetObject(ctx, c.bucket, objectKey, expires, nil)
	if err != nil {
		return "", fmt.Errorf("create presigned object URL: %w", err)
	}

	return objectURL.String(), nil
}

func (c *Client) DeleteObject(ctx context.Context, objectKey string) error {
	err := c.s3.RemoveObject(ctx, c.bucket, objectKey, minio.RemoveObjectOptions{})
	if err != nil {
		return fmt.Errorf("delete object: %w", err)
	}

	return nil
}

func (c *Client) PurgeObjectVersions(ctx context.Context, key string, matchPrefix bool) error {
	if key == "" || (matchPrefix && !strings.HasSuffix(key, "/")) {
		return errors.New("invalid storage cleanup target")
	}

	listCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var versions, markers []minio.ObjectInfo
	for object := range c.s3.ListObjects(listCtx, c.bucket, minio.ListObjectsOptions{
		Prefix: key, Recursive: true, WithVersions: true,
	}) {
		if object.Err != nil {
			return fmt.Errorf("list storage versions: %s", minio.ToErrorResponse(object.Err).Code)
		}
		if !strings.HasPrefix(object.Key, key) || (!matchPrefix && object.Key != key) {
			continue
		}
		if object.VersionID == "" {
			return errors.New("storage did not return a version ID")
		}
		if object.IsDeleteMarker {
			markers = append(markers, object)
		} else {
			versions = append(versions, object)
		}
	}

	// Remove older versions first and keep delete markers until all data is gone.
	for _, objects := range [][]minio.ObjectInfo{versions, markers} {
		for i := len(objects) - 1; i >= 0; i-- {
			object := objects[i]
			err := c.s3.RemoveObject(ctx, c.bucket, object.Key, minio.RemoveObjectOptions{VersionID: object.VersionID})
			if err != nil {
				code := minio.ToErrorResponse(err).Code
				if code != "NoSuchVersion" && code != "NoSuchKey" {
					return fmt.Errorf("delete storage version: %s", code)
				}
			}
		}
	}
	return ctx.Err()
}
