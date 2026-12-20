package object

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/nikimonax/go-smart-meets/internal/app/dto"
	"github.com/nikimonax/go-smart-meets/internal/app/interfaces"
	"github.com/nikimonax/go-smart-meets/internal/domain"

	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

type S3ObjectStorageConfig struct {
	Bucket string
}

type S3ObjectStorage struct {
	config  S3ObjectStorageConfig
	client  *s3.Client
	manager *transfermanager.Client
}

// Upload implements [interfaces.ObjectStorage].
func (storage *S3ObjectStorage) Upload(
	ctx context.Context,
	params *dto.ObjectUploadParams,
) (*dto.ObjectUploadResult, error) {
	sr := &sizeReader{wrapped: params.ContentStream}
	cr := &checksumReader{wrapped: sr, hash: sha256.New()}

	out, err := storage.manager.UploadObject(ctx, &transfermanager.UploadObjectInput{
		Bucket:      &storage.config.Bucket,
		Key:         (*string)(&params.Key),
		Body:        cr,
		ContentType: &params.ContentType,
	})

	if err != nil {
		return nil, err
	}

	return &dto.ObjectUploadResult{
		Key:    domain.ObjectKey(*out.Key),
		Size:   sr.size,
		SHA256: hex.EncodeToString(cr.Sum(nil)),
	}, nil
}

// Download implements [interfaces.ObjectStorage].
func (storage *S3ObjectStorage) Download(
	ctx context.Context,
	params *dto.ObjectDownloadParams,
) (*dto.ObjectDownloadResult, error) {
	out, err := storage.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: &storage.config.Bucket,
		Key:    (*string)(&params.Key),
	})

	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) &&
			(apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound") {
			return nil, interfaces.ErrNotFound
		}

		return nil, err
	}

	return &dto.ObjectDownloadResult{
		Body: out.Body,
	}, nil
}

// Delete implements [interfaces.ObjectStorage].
func (storage *S3ObjectStorage) Delete(
	ctx context.Context,
	key domain.ObjectKey,
) error {
	_, err := storage.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: &storage.config.Bucket,
		Key:    (*string)(&key),
	})

	return err
}

func (storage *S3ObjectStorage) EnsureBucketExists(ctx context.Context) error {
	_, err := storage.client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: &storage.config.Bucket,
	})

	if err == nil {
		return nil
	}

	var notFound *types.NotFound
	if !errors.As(err, &notFound) {
		return err
	}

	_, err = storage.client.CreateBucket(ctx, &s3.CreateBucketInput{
		Bucket: &storage.config.Bucket,
	})

	return err
}

var _ interfaces.ObjectStorage = (*S3ObjectStorage)(nil)

func NewS3ObjectStorage(client *s3.Client, config S3ObjectStorageConfig) *S3ObjectStorage {
	return &S3ObjectStorage{
		config:  config,
		client:  client,
		manager: transfermanager.New(client),
	}
}
