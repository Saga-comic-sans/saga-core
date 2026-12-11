package platform_test

import (
	"context"
	"testing"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

// chainRepo serves an audit chain from memory.
type chainRepo struct {
	platform.Repo
	rows []platform.AuditRow
}

func (r *chainRepo) AuditChain(_ context.Context, _ domain.Tx, after uuid.UUID, limit int) ([]platform.AuditRow, error) {
	var out []platform.AuditRow
	for _, row := range r.rows {
		if row.ID.String() > after.String() && len(out) < limit {
			out = append(out, row)
		}
	}
	return out, nil
}

func chain(n int) []platform.AuditRow {
	var prev []byte
	rows := make([]platform.AuditRow, n)
	for i := range rows {
		id := uuid.New()
		h := domain.AuditHash(prev, id, nil, "edited", "x", "node-03")
		rows[i] = platform.AuditRow{ID: id, Action: "edited", Target: "x", Node: "node-03", PrevHash: prev, Hash: h}
		prev = h
	}
	return rows
}

func TestVerifyChain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	repo := &chainRepo{rows: chain(1200)} // spans several pages
	if broken, err := platform.VerifyChain(ctx, repo); err != nil || broken != nil {
		t.Fatalf("intact chain: broken %v, err %v", broken, err)
	}
	repo.rows[700].Target = "tampered"
	if broken, _ := platform.VerifyChain(ctx, repo); broken == nil || *broken != repo.rows[700].ID {
		t.Fatalf("tampered target: broken %v, want %v", broken, repo.rows[700].ID)
	}
	repo = &chainRepo{rows: chain(5)}
	repo.rows = append(repo.rows[:2], repo.rows[3:]...) // a deleted row breaks the next link
	if broken, _ := platform.VerifyChain(ctx, repo); broken == nil || *broken != repo.rows[2].ID {
		t.Fatalf("deleted row: broken %v, want %v", broken, repo.rows[2].ID)
	}
}
