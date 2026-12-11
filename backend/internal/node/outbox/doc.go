// Package outbox writes events to other nodes in the sender's business
// transaction and relays committed rows to a Publisher (docs/events.md).
//
// Domain code never writes the outbox on its own. It emits inside the same
// transaction as the business write, so a rolled-back write sends nothing:
//
//	err := db.InTx(ctx, func(ctx context.Context, tx domain.Tx) error {
//		// business write through the store, using tx...
//		_, err := events.Emit(ctx, tx, domain.PeerEvent{Type: "ping", To: []string{"node-b"}, Aggregate: "node"})
//		return err
//	})
//
// events is the domain.Emitter that store builds on top of Emitter. The Relay
// then publishes each row once per target, in (created_at, event_id) order,
// with the event id as the message id, and marks it published.
package outbox
