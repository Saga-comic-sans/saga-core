package platform_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/node/domain/platform"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type fakeTx struct{ committed int }

func (f *fakeTx) InTx(ctx context.Context, fn func(ctx context.Context, tx domain.Tx) error) error {
	if err := fn(ctx, "tx"); err != nil {
		return err
	}
	f.committed++
	return nil
}

type fakeAudit struct{ actions []string }

func (f *fakeAudit) Record(_ context.Context, tx domain.Tx, e domain.AuditEntry) error {
	if tx == nil {
		return errors.New("audit outside a transaction")
	}
	f.actions = append(f.actions, e.Action+" "+e.Target)
	return nil
}

type fakeEmitter struct {
	got []domain.PeerEvent
	err error
}

func (f *fakeEmitter) Emit(_ context.Context, tx domain.Tx, e domain.PeerEvent) (domain.EmittedEvent, error) {
	if tx == nil {
		return domain.EmittedEvent{}, errors.New("emit outside a transaction")
	}
	if f.err != nil {
		return domain.EmittedEvent{}, f.err
	}
	f.got = append(f.got, e)
	return domain.EmittedEvent{ID: uuid.New(), Subjects: []string{"saga.node-a.to." + e.To[0] + ".ping"}}, nil
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) }

func TestPing(t *testing.T) {
	t.Parallel()
	adminCtx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: "Admin", Admin: true})
	staffCtx := domain.WithActor(context.Background(), domain.Actor{StaffID: uuid.New(), Name: "Nurse"})
	tests := []struct {
		name      string
		ctx       context.Context
		enabled   bool
		to        string
		emitErr   error
		wantErr   error
		wantAudit []string
		wantEmits int
	}{
		{name: "no session", ctx: context.Background(), enabled: true, to: "node-b", wantErr: domain.ErrUnauthenticated},
		{name: "dev endpoints off", ctx: adminCtx, enabled: false, to: "node-b", wantErr: domain.ErrNotFound},
		{name: "not an admin", ctx: staffCtx, enabled: true, to: "node-b", wantErr: domain.ErrForbidden, wantAudit: []string{"deny ping a peer"}},
		{name: "empty target", ctx: adminCtx, enabled: true, to: "  ", wantErr: domain.ErrValidation},
		{name: "emitter refuses", ctx: adminCtx, enabled: true, to: "node-z", emitErr: domain.Invalid("to", "unknown node"), wantErr: domain.ErrValidation},
		{name: "emits and audits", ctx: adminCtx, enabled: true, to: "node-b", wantAudit: []string{"pinged node-b"}, wantEmits: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			txr, audit, em := &fakeTx{}, &fakeAudit{}, &fakeEmitter{err: tc.emitErr}
			svc := platform.NewService(txr, nil, audit, fixedClock{}, platform.Config{DevEndpoints: tc.enabled, Events: em})
			ev, err := svc.Ping(tc.ctx, tc.to)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if len(em.got) != tc.wantEmits || len(audit.actions) != len(tc.wantAudit) {
				t.Fatalf("emits %v, audit %v", em.got, audit.actions)
			}
			for i, a := range tc.wantAudit {
				if audit.actions[i] != a {
					t.Fatalf("audit = %v, want %v", audit.actions, tc.wantAudit)
				}
			}
			if tc.wantEmits == 1 {
				e := em.got[0]
				if e.Type != domain.EventTypePing || len(e.To) != 1 || e.To[0] != tc.to || ev.ID == uuid.Nil {
					t.Fatalf("emitted %+v, returned %+v", e, ev)
				}
			}
		})
	}
}
