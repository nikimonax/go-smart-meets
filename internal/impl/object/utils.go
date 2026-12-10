package object

import (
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
	_, err := reader.hash.Write(p)

	if err != nil {
		return 0, err
	}

	return reader.wrapped.Read(p)
}

func (reader *checksumReader) Sum(b []byte) []byte {
	return reader.hash.Sum(b)
}
