package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"filippo.io/age"

	"github.com/hikiuzrx/saga/internal/platform/sigs"
	"github.com/hikiuzrx/saga/pkg/json"
)

type Kind string

const (
	KindWAL  Kind = "wal"
	KindBase Kind = "base"
)

const (
	CipherExt  = ".age"
	SidecarExt = ".sig.json"
)

var (
	walName  = regexp.MustCompile(`^([0-9A-F]{24}(\.[0-9A-F]{8}\.backup|\.partial)?|[0-9A-F]{8}\.history)$`)
	segName  = regexp.MustCompile(`^[0-9A-F]{24}$`)
	baseName = regexp.MustCompile(`^base-[0-9]{8}T[0-9]{6}Z-[0-9A-F]{24}$`)
)

var ErrBadName = errors.New("backup: invalid file name")

func KindOf(name string) (Kind, error) {
	switch {
	case walName.MatchString(name):
		return KindWAL, nil
	case baseName.MatchString(name):
		return KindBase, nil
	}
	return "", fmt.Errorf("%w: %q", ErrBadName, name)
}

func BaseName(at time.Time, startSegment string) string {
	return "base-" + at.UTC().Format("20060102T150405Z") + "-" + startSegment
}

func BaseStart(name string) string { return name[len(name)-24:] }

func Timeline(seg string) string { return seg[:8] }

func IsSegment(name string) bool { return segName.MatchString(name) }

func PrevSegment(seg string) (string, bool) {
	if !IsSegment(seg) {
		return "", false
	}
	log, err1 := strconv.ParseUint(seg[8:16], 16, 32)
	n, err2 := strconv.ParseUint(seg[16:24], 16, 32)
	if err1 != nil || err2 != nil {
		return "", false
	}
	switch {
	case n > 0:
		n--
	case log > 0:
		log, n = log-1, 0xFF
	default:
		return "", false
	}
	return fmt.Sprintf("%s%08X%08X", seg[:8], log, n), true
}

type Protector struct {
	Recipient age.Recipient
	Signer    *sigs.Signer
	Now       func() time.Time
}

func ParseRecipientFile(path string) (age.Recipient, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rs, err := age.ParseRecipients(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(rs) != 1 {
		return nil, fmt.Errorf("%s: want exactly one age recipient, found %d", path, len(rs))
	}
	return rs[0], nil
}

func (p Protector) Protect(src, dstDir, name string) (sigs.Sidecar, error) {
	in, err := os.Open(src)
	if err != nil {
		return sigs.Sidecar{}, err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(dstDir, ".protect-*")
	if err != nil {
		return sigs.Sidecar{}, err
	}
	defer os.Remove(tmp.Name())
	plain, cipher := sha256.New(), sha256.New()
	enc, err := age.Encrypt(io.MultiWriter(tmp, cipher), p.Recipient)
	if err != nil {
		tmp.Close()
		return sigs.Sidecar{}, err
	}
	if _, err := io.Copy(io.MultiWriter(enc, plain), in); err != nil {
		tmp.Close()
		return sigs.Sidecar{}, err
	}
	if err := enc.Close(); err != nil {
		tmp.Close()
		return sigs.Sidecar{}, err
	}
	size, _ := tmp.Seek(0, io.SeekCurrent)
	if err := syncClose(tmp); err != nil {
		return sigs.Sidecar{}, err
	}
	sc, err := p.Signer.Sign(sigs.Sidecar{
		File: name, PlaintextSHA256: hex.EncodeToString(plain.Sum(nil)), CipherSHA256: hex.EncodeToString(cipher.Sum(nil)), Size: size,
	}, p.Now())
	if err != nil {
		return sigs.Sidecar{}, err
	}
	if err := writeSidecar(filepath.Join(dstDir, name+SidecarExt), sc); err != nil {
		return sigs.Sidecar{}, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dstDir, name+CipherExt)); err != nil {
		return sigs.Sidecar{}, err
	}
	return sc, syncDir(dstDir)
}

func writeSidecar(path string, sc sigs.Sidecar) error {
	b, err := json.Marshal(sc)
	if err != nil {
		return err
	}
	return writeFileSync(path, b)
}

func readSidecar(path string) (sigs.Sidecar, error) {
	var sc sigs.Sidecar
	b, err := os.ReadFile(path)
	if err != nil {
		return sc, err
	}
	return sc, json.Unmarshal(b, &sc)
}

func writeFileSync(path string, b []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := syncClose(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func syncClose(f *os.File) error {
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func fileSHA256(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}
