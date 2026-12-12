package trainer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hikiuzrx/saga/internal/node/domain/federated"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

const (
	jobFile        = "job.json"
	resultFile     = "result.json"
	maxResultBytes = 8 << 20
)

// writeJob creates <jobsDir>/<id>/ with the job's files and job.json. Every
// write goes through an os.Root, so no path, link included, leaves the folder.
func writeJob(jobsDir string, job federated.Job) (string, error) {
	id := job.ID.String()
	if job.ID == uuid.Nil {
		return "", errors.New("trainer: job without id")
	}
	for name := range job.Files {
		if !filepath.IsLocal(name) {
			return "", fmt.Errorf("trainer job %s: file %q: path must be relative and stay inside the job folder", id, name)
		}
		if c := filepath.Clean(name); c == jobFile || c == resultFile {
			return "", fmt.Errorf("trainer job %s: file %q is reserved", id, name)
		}
	}
	jf, err := json.Marshal(job.File())
	if err != nil {
		return "", fmt.Errorf("trainer job %s: encode job.json: %w", id, err)
	}

	dir := filepath.Join(jobsDir, id)
	if err := os.MkdirAll(jobsDir, 0o755); err != nil {
		return "", fmt.Errorf("trainer job %s: %w", id, err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return "", fmt.Errorf("trainer job %s: %w", id, err)
	}
	if err := fillJob(dir, job.Files, jf); err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("trainer job %s: %w", id, err)
	}
	return dir, nil
}

func fillJob(dir string, files map[string][]byte, jobJSON []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for name, data := range files {
		name = filepath.Clean(name)
		if sub := filepath.Dir(name); sub != "." {
			if err := root.MkdirAll(sub, 0o755); err != nil {
				return err
			}
		}
		if err := root.WriteFile(name, data, 0o644); err != nil {
			return err
		}
	}
	return root.WriteFile(jobFile, jobJSON, 0o644)
}

// readResult returns result.json, or nil when the trainer wrote none. It is
// read through an os.Root: a link planted by the trainer cannot point the
// node at its own files.
func readResult(dir string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(resultFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open result.json: %w", err)
	}
	defer f.Close()
	out, err := io.ReadAll(io.LimitReader(f, maxResultBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read result.json: %w", err)
	}
	if len(out) > maxResultBytes {
		return nil, fmt.Errorf("result.json is larger than %d bytes", maxResultBytes)
	}
	return out, nil
}

func removeJob(jobsDir, id string) error {
	return os.RemoveAll(filepath.Join(jobsDir, id))
}

// removeLeftoverJobs deletes job folders left by a crash. Only names that are
// job ids are touched.
func removeLeftoverJobs(jobsDir string) error {
	entries, err := os.ReadDir(jobsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if _, err := uuid.Parse(e.Name()); err != nil || !e.IsDir() {
			continue
		}
		if err := removeJob(jobsDir, e.Name()); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
