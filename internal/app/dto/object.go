package dto

import (
	"io"

	"github.com/nikimonax/go-smart-meets/internal/domain"
)

type ObjectUploadParams struct {
	Key           domain.ObjectKey
	ContentStream io.Reader
	ContentType   string
}

type ObjectUploadResult struct {
	Key    domain.ObjectKey
	Size   int64
	SHA256 string
}

type ObjectDownloadParams struct {
	Key domain.ObjectKey
}

type ObjectDownloadResult struct {
	Body io.ReadCloser
}
