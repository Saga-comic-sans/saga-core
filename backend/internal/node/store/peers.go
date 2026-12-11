package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/internal/node/domain"
	"github.com/hikiuzrx/saga/internal/platform/config"
)

// SyncPeers projects membership into peers at startup, in one transaction:
// this node's row (is_self, renamed if NODE_ID changed), every peer of PEERS
// (inserted or given its current addresses), and every other peer marked
// removed. Rows are never deleted: shares and history point at them.
func (s *Store) SyncPeers(ctx context.Context, self string, peers []config.Peer, now time.Time) error {
	return s.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
		q := s.Q(tx)
		n, err := q.RenameSelfPeer(ctx, sqlc.RenameSelfPeerParams{NodeID: self, UpdatedAt: now})
		if err != nil {
			return fmt.Errorf("self peer %s: %w", self, mapErr(err))
		}
		if n == 0 {
			err := q.InsertSelfPeer(ctx, sqlc.InsertSelfPeerParams{ID: s.ids.New(), NodeID: self, CreatedAt: now})
			if err != nil {
				return fmt.Errorf("self peer %s: %w", self, mapErr(err))
			}
		}
		keep := make([]string, 0, len(peers))
		for _, p := range peers {
			err := q.UpsertPeer(ctx, sqlc.UpsertPeerParams{
				ID: s.ids.New(), NodeID: p.NodeID, GrpcAddr: p.GRPCAddr, NatsUrl: p.NATSURL, CreatedAt: now,
			})
			if err != nil {
				return fmt.Errorf("peer %s: %w", p.NodeID, mapErr(err))
			}
			keep = append(keep, p.NodeID)
		}
		return mapErr(q.MarkMissingPeersRemoved(ctx, sqlc.MarkMissingPeersRemovedParams{
			At: pgtype.Timestamptz{Time: now, Valid: true}, Keep: keep,
		}))
	})
}
