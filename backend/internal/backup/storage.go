package backup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/hikiuzrx/saga/internal/platform/sigs"
)

var (
	ErrNotFound      = errors.New("backup: file not found")
	ErrQuotaExceeded = errors.New("backup: owner quota exceeded")
)

type Stored struct {
	Kind    Kind
	Name    string
	Size    int64
	Sidecar sigs.Sidecar
}

type Storage interface {
	Put(owner string, kind Kind, name string, data io.Reader, size int64, sc sigs.Sidecar) error
	Get(owner string, kind Kind, name string) (io.ReadCloser, sigs.Sidecar, error)
	List(owner string) ([]Stored, error)
	Delete(owner string, kind Kind, name string) error
	Stat(owner string, kind Kind, name string) (Stored, error)
	Used(owner string) (int64, error)
	Owners() ([]string, error)
}

type FS struct {
	Root  string
	Quota int64
	mu    sync.Mutex
}

func (f *FS) dir(owner string, kind Kind) string { return filepath.Join(f.Root, owner, string(kind)) }

func (f *FS) Put(owner string, kind Kind, name string, data io.Reader, size int64, sc sigs.Sidecar) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Quota > 0 {
		used, err := f.used(owner)
		if err != nil {
			return err
		}
		if old, err := os.Stat(filepath.Join(f.dir(owner, kind), name+CipherExt)); err == nil {
			used -= old.Size()
		}
		if used+size > f.Quota {
			return fmt.Errorf("%w: %s uses %d of %d bytes, %s needs %d", ErrQuotaExceeded, owner, used, f.Quota, name, size)
		}
	}
	dir := f.dir(owner, kind)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".put-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, data); err != nil {
		tmp.Close()
		return err
	}
	if err := syncClose(tmp); err != nil {
		return err
	}
	if err := writeSidecar(filepath.Join(dir, name+SidecarExt), sc); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, name+CipherExt)); err != nil {
		return err
	}
	return syncDir(dir)
}

func (f *FS) Get(owner string, kind Kind, name string) (io.ReadCloser, sigs.Sidecar, error) {
	dir := f.dir(owner, kind)
	sc, err := readSidecar(filepath.Join(dir, name+SidecarExt))
	if errors.Is(err, os.ErrNotExist) {
		return nil, sc, ErrNotFound
	}
	if err != nil {
		return nil, sc, err
	}
	r, err := os.Open(filepath.Join(dir, name+CipherExt))
	if errors.Is(err, os.ErrNotExist) {
		return nil, sc, ErrNotFound
	}
	return r, sc, err
}

func (f *FS) Stat(owner string, kind Kind, name string) (Stored, error) {
	dir := f.dir(owner, kind)
	fi, err := os.Stat(filepath.Join(dir, name+CipherExt))
	if errors.Is(err, os.ErrNotExist) {
		return Stored{}, ErrNotFound
	}
	if err != nil {
		return Stored{}, err
	}
	sc, err := readSidecar(filepath.Join(dir, name+SidecarExt))
	if err != nil {
		return Stored{}, ErrNotFound
	}
	return Stored{Kind: kind, Name: name, Size: fi.Size(), Sidecar: sc}, nil
}

func (f *FS) List(owner string) ([]Stored, error) {
	var out []Stored
	for _, k := range []Kind{KindBase, KindWAL} {
		entries, err := os.ReadDir(f.dir(owner, k))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), CipherExt)
			if !ok {
				continue
			}
			if s, err := f.Stat(owner, k, name); err == nil {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

func (f *FS) Delete(owner string, kind Kind, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	dir := f.dir(owner, kind)
	for _, p := range []string{name + CipherExt, name + SidecarExt} {
		if err := os.Remove(filepath.Join(dir, p)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return syncDir(dir)
}

func (f *FS) Used(owner string) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.used(owner)
}

func (f *FS) used(owner string) (int64, error) {
	var n int64
	err := filepath.WalkDir(filepath.Join(f.Root, owner), func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), CipherExt) {
			info, err := d.Info()
			if err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n, err
}

func (f *FS) Owners() ([]string, error) {
	entries, err := os.ReadDir(f.Root)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out, nil
}
