package backup

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"filippo.io/age"

	backupv1 "github.com/hikiuzrx/saga/gen/backup/v1"
	"github.com/hikiuzrx/saga/internal/platform/sigs"
	"github.com/hikiuzrx/saga/pkg/json"
)

func FetchTo(ctx context.Context, client backupv1.BackupServiceClient, owner string, kind Kind, name string, w io.Writer, roots *x509.CertPool) (sigs.Sidecar, error) {
	var sc sigs.Sidecar
	stream, err := client.Fetch(ctx, &backupv1.FetchRequest{Owner: owner, Kind: kindProto(kind), Name: name})
	if err != nil {
		return sc, err
	}
	h := sha256.New()
	out := io.MultiWriter(w, h)
	var size int64
	first := true
	for {
		r, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return sc, err
		}
		c := r.GetChunk()
		if first {
			if err := json.Unmarshal(c.GetSidecar(), &sc); err != nil {
				return sc, fmt.Errorf("sidecar: %w", err)
			}
			first = false
		}
		n, err := out.Write(c.GetData())
		if err != nil {
			return sc, err
		}
		size += int64(n)
	}
	digest := hex.EncodeToString(h.Sum(nil))
	if size != sc.Size || digest != sc.CipherSHA256 || sc.File != name {
		return sc, fmt.Errorf("%w: %s received %d bytes %s, sidecar says %d bytes %s", sigs.ErrInvalid, name, size, digest, sc.Size, sc.CipherSHA256)
	}
	return sc, sigs.Verify(sc, digest, roots, owner, nil)
}

type Source struct {
	Node   string
	Client backupv1.BackupServiceClient
}

type Rejected struct {
	Holder string `json:"holder"`
	File   string `json:"file"`
	Reason string `json:"reason"`
}

type Plan struct {
	Owner    string              `json:"owner"`
	Base     string              `json:"base"`
	BaseFrom string              `json:"base_from"`
	WAL      []string            `json:"wal"`
	Extra    []string            `json:"extra"`
	From     map[string][]string `json:"from"`
	LastWAL  string              `json:"last_wal"`
	Rejected []Rejected          `json:"rejected"`
	Holders  []string            `json:"holders"`
}

var ErrNoBase = errors.New("backup: no valid base backup on any holder")

func PlanRestore(ctx context.Context, owner string, sources []Source) (*Plan, error) {
	p := &Plan{Owner: owner, From: map[string][]string{}}
	where := map[string][]string{}
	for _, s := range sources {
		resp, err := s.Client.ListBackups(ctx, &backupv1.ListBackupsRequest{Owner: owner})
		if err != nil {
			p.Rejected = append(p.Rejected, Rejected{Holder: s.Node, Reason: "list failed: " + err.Error()})
			continue
		}
		p.Holders = append(p.Holders, s.Node)
		for _, e := range resp.GetEntries() {
			if !e.GetValid() {
				p.Rejected = append(p.Rejected, Rejected{Holder: s.Node, File: e.GetName(), Reason: "signature or checksum does not verify"})
				continue
			}
			where[e.GetName()] = append(where[e.GetName()], s.Node)
		}
	}
	var bases []string
	for name := range where {
		if k, _ := KindOf(name); k == KindBase {
			bases = append(bases, name)
		}
	}
	if len(bases) == 0 {
		return p, ErrNoBase
	}
	sort.Strings(bases)
	p.Base = bases[len(bases)-1]
	p.BaseFrom = where[p.Base][0]
	seg := BaseStart(p.Base)
	for len(where[seg]) > 0 {
		p.WAL = append(p.WAL, seg)
		p.From[seg] = where[seg]
		p.LastWAL = seg
		next, ok := nextSegment(seg)
		if !ok {
			break
		}
		seg = next
	}
	for name := range where {
		if k, _ := KindOf(name); k == KindWAL && !IsSegment(name) && (p.LastWAL == "" || name[:8] <= p.LastWAL[:8]) {
			p.Extra = append(p.Extra, name)
			p.From[name] = where[name]
		}
	}
	sort.Strings(p.Extra)
	return p, nil
}

func nextSegment(seg string) (string, bool) {
	var log, n uint64
	if _, err := fmt.Sscanf(seg[8:], "%08X%08X", &log, &n); err != nil {
		return "", false
	}
	if n == 0xFF {
		log, n = log+1, 0
	} else {
		n++
	}
	return fmt.Sprintf("%s%08X%08X", seg[:8], log, n), true
}

func Materialize(ctx context.Context, p *Plan, sources map[string]backupv1.BackupServiceClient, roots *x509.CertPool, identity age.Identity, dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "wal"), 0o700); err != nil {
		return err
	}
	get := func(kind Kind, name, dst string, holders []string) error {
		var last error
		for _, h := range holders {
			if err := fetchDecrypt(ctx, sources[h], p.Owner, kind, name, roots, identity, dst); err != nil {
				p.Rejected = append(p.Rejected, Rejected{Holder: h, File: name, Reason: err.Error()})
				last = err
				continue
			}
			return nil
		}
		return fmt.Errorf("%s: no holder delivered a valid copy: %w", name, last)
	}
	if err := get(KindBase, p.Base, filepath.Join(dir, "base.tar"), []string{p.BaseFrom}); err != nil {
		return err
	}
	for _, name := range append(append([]string(nil), p.WAL...), p.Extra...) {
		if err := get(KindWAL, name, filepath.Join(dir, "wal", name), p.From[name]); err != nil {
			return err
		}
	}
	return nil
}

func fetchDecrypt(ctx context.Context, client backupv1.BackupServiceClient, owner string, kind Kind, name string, roots *x509.CertPool, identity age.Identity, dst string) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".fetch-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := FetchTo(ctx, client, owner, kind, name, tmp, roots); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	r, err := age.Decrypt(tmp, identity)
	if err != nil {
		return fmt.Errorf("decrypt: %w", err)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, r); err != nil {
		out.Close()
		return err
	}
	return syncClose(out)
}
