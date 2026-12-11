package backup

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Queue struct{ Root string }

func (q Queue) incoming() string { return filepath.Join(q.Root, "outgoing", "incoming") }
func (q Queue) ready() string    { return filepath.Join(q.Root, "outgoing", "ready") }
func (q Queue) Peers() string    { return filepath.Join(q.Root, "peers") }

func (q Queue) Init() error {
	for _, d := range []string{q.incoming(), q.ready(), q.Peers()} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			return err
		}
	}
	return nil
}

func (q Queue) Push(src, name string) error {
	if _, err := KindOf(name); err != nil {
		return err
	}
	if err := q.Init(); err != nil {
		return err
	}
	dst := filepath.Join(q.incoming(), name)
	if fi, err := os.Stat(dst); err == nil {
		if si, err := os.Stat(src); err == nil && si.Size() == fi.Size() {
			return nil
		}
	}
	if _, err := os.Stat(filepath.Join(q.ready(), name+CipherExt)); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(q.incoming(), ".push-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, in); err != nil {
		tmp.Close()
		return err
	}
	if err := syncClose(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return err
	}
	return syncDir(q.incoming())
}

func (q Queue) PushReader(r io.Reader, name string) error {
	if err := q.Init(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(q.incoming(), ".push-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return err
	}
	if err := syncClose(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(q.incoming(), name)); err != nil {
		return err
	}
	return syncDir(q.incoming())
}

func (q Queue) ProtectPending(p Protector) (int, error) {
	entries, err := os.ReadDir(q.incoming())
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || e.IsDir() {
			continue
		}
		if _, err := KindOf(name); err != nil {
			continue
		}
		if _, err := p.Protect(filepath.Join(q.incoming(), name), q.ready(), name); err != nil {
			return n, fmt.Errorf("protect %s: %w", name, err)
		}
		if err := os.Remove(filepath.Join(q.incoming(), name)); err != nil {
			return n, err
		}
		n++
	}
	return n, syncDir(q.incoming())
}

type ReadyFile struct {
	Name    string
	Kind    Kind
	Size    int64
	ModTime time.Time
}

func (q Queue) Ready() ([]ReadyFile, error) {
	entries, err := os.ReadDir(q.ready())
	if err != nil {
		return nil, err
	}
	var out []ReadyFile
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), CipherExt)
		if !ok {
			continue
		}
		k, err := KindOf(name)
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(q.ready(), name+SidecarExt)); err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, ReadyFile{Name: name, Kind: k, Size: info.Size(), ModTime: info.ModTime()})
	}
	SortFiles(out)
	return out, nil
}

func (q Queue) Pending() (int, error) {
	entries, err := os.ReadDir(q.incoming())
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			n++
		}
	}
	return n, nil
}

func (q Queue) ReadyPaths(name string) (cipher, sidecar string) {
	return filepath.Join(q.ready(), name+CipherExt), filepath.Join(q.ready(), name+SidecarExt)
}

func (q Queue) RemoveReady(name string) error {
	c, s := q.ReadyPaths(name)
	for _, p := range []string{c, s} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return syncDir(q.ready())
}

func sortKey(name string) string {
	if strings.HasPrefix(name, "base-") {
		return BaseStart(name) + "0" + name
	}
	return name + "1"
}

func SortFiles(fs []ReadyFile) {
	sort.Slice(fs, func(i, j int) bool { return sortKey(fs[i].Name) < sortKey(fs[j].Name) })
}
