package object

import (
	"errors"
	"hash"
	"io"
)

type sizeReader struct {
	wrapped io.Reader
	size    int64
}

func (reader *sizeReader) Read(p []byte) (int, error) {
	n, err := reader.wrapped.Read(p)
	reader.size += int64(n)
	return n, err
}

type checksumReader struct {
	wrapped io.Reader
	hash    hash.Hash
}

func (reader *checksumReader) Read(p []byte) (int, error) {
	n, err := reader.wrapped.Read(p)

	if n > 0 {
		if _, writeErr := reader.hash.Write(p[:n]); writeErr != nil {
			return n, errors.Join(err, writeErr)
		}
	}

	return n, err
}

func (reader *checksumReader) Sum(b []byte) []byte {
	return reader.hash.Sum(b)
}
