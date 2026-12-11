package store

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/hikiuzrx/saga/internal/node/domain"
)

type Files struct {
	Dir string
	IDs domain.IDs
}

func (f Files) Save(_ context.Context, r io.Reader, max int64) (string, int64, []byte, error) {
	if err := os.MkdirAll(f.Dir, 0o750); err != nil {
		return "", 0, nil, err
	}
	path := filepath.Join(f.Dir, f.IDs.New().String())
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return "", 0, nil, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(r, max+1))
	err = errors.Join(err, out.Close())
	if err == nil && n > max {
		err = domain.Invalid("file", "Attach files of 20 MiB at most")
	}
	if err != nil {
		return "", 0, nil, errors.Join(err, os.Remove(path))
	}
	return path, n, h.Sum(nil), nil
}

func (f Files) Open(_ context.Context, path string) (io.ReadCloser, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, domain.ErrNotFound
	}
	return file, err
}

func (f Files) Remove(_ context.Context, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
