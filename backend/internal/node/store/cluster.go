package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/cluster"
	"github.com/hikiuzrx/saga/internal/node/domain"
)

func (s *Store) EnsureSelfPeer(ctx context.Context, self string, now time.Time) error {
	return s.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		q := s.Q(tx)
		n, err := q.RenameSelfPeer(ctx, sqlc.RenameSelfPeerParams{NodeID: self, UpdatedAt: now})
		if err != nil {
			return fmt.Errorf("self peer %s: %w", self, mapErr(err))
		}
		if n == 0 {
			if err := q.InsertSelfPeer(ctx, sqlc.InsertSelfPeerParams{ID: s.ids.New(), NodeID: self, CreatedAt: now}); err != nil {
				return fmt.Errorf("self peer %s: %w", self, mapErr(err))
			}
		}
		return nil
	})
}

func (s *Store) ReconcilePeers(ctx context.Context, self string, members []cluster.Member, now time.Time) (int, error) {
	changed := 0
	err := s.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		q := s.Q(tx)
		for _, m := range members {
			if m.NodeID == self {
				continue
			}
			var n int64
			var err error
			if m.Active() {
				status := "online"
				if m.Down {
					status = "offline"
				}
				name := m.Profile.Name
				if name == "" {
					name = m.NodeID
				}
				p := sqlc.ReconcilePeerParams{
					ID: s.ids.New(), NodeID: m.NodeID, Name: name, City: m.Profile.City,
					GrpcAddr: m.GRPCAddr, NatsUrl: m.NATSURL, Status: status, At: now,
				}
				if m.Profile.Lat != 0 || m.Profile.Lng != 0 {
					lat, lng := m.Profile.Lat, m.Profile.Lng
					p.Lat, p.Lng = &lat, &lng
				}
				n, err = q.ReconcilePeer(ctx, p)
			} else {
				n, err = q.MarkPeerRemoved(ctx, sqlc.MarkPeerRemovedParams{At: pgtype.Timestamptz{Time: now, Valid: true}, NodeID: m.NodeID})
			}
			if err != nil {
				return fmt.Errorf("peer %s: %w", m.NodeID, mapErr(err))
			}
			changed += int(n)
		}
		return nil
	})
	return changed, err
}

func (s *Store) ApplyTransfer(ctx context.Context, t cluster.Transfer, now time.Time) (bool, int, error) {
	applied, moved := false, 0
	err := s.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		q := s.Q(tx)
		done, err := q.OwnershipTransferApplied(ctx, int64(t.Index))
		if err != nil {
			return mapErr(err)
		}
		if done {
			return nil
		}
		from, err := q.PeerIDByNode(ctx, t.From)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return mapErr(err)
		default:
			var to pgtype.UUID
			dest, err := q.PeerIDByNode(ctx, t.To)
			if err != nil {
				return fmt.Errorf("new owner %s: %w", t.To, mapErr(err))
			}
			if !dest.IsSelf {
				to = pgtype.UUID{Bytes: dest.ID, Valid: true}
			}
			n, err := q.MoveOrigin(ctx, sqlc.MoveOriginParams{ToPeer: to, FromPeer: from.ID})
			if err != nil {
				return mapErr(err)
			}
			moved = int(n)
		}
		if _, err := q.InsertOwnershipTransfer(ctx, sqlc.InsertOwnershipTransferParams{
			PdIndex: int64(t.Index), FromNode: t.From, ToNode: t.To, RowsMoved: int32(moved), AppliedAt: now,
		}); err != nil {
			return mapErr(err)
		}
		applied = true
		return s.Record(ctx, tx, domain.AuditEntry{
			ActorName: "System", Action: "transferred ownership",
			Target: fmt.Sprintf("%d records of %s to %s (PD index %d)", moved, t.From, t.To, t.Index),
			At:     now,
		})
	})
	return applied, moved, err
}

func (s *Store) MarkSendsExpired(ctx context.Context, peer string, from, to uint64, at time.Time) (int64, error) {
	n, err := s.Q(nil).MarkSendsExpired(ctx, sqlc.MarkSendsExpiredParams{Peer: peer, At: at, FromSeq: int64(from), ToSeq: int64(to)})
	return n, mapErr(err)
}
