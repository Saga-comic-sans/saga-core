package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
)

type notificationSeed struct {
	mockID, kind, title, body, href string
	at                              func(*Env) time.Time
	read                            bool
}

// mockNotifications is notifications of web/src/mocks/seed/insights.ts.
var mockNotifications = []notificationSeed{
	{"n1", "request", "CHU Oran needs 4 units of O−", "Critical blood transfer request. Answer within 10 minutes.", "/workflows",
		func(e *Env) time.Time { return e.minutesAgo(2) }, false},
	{"n2", "alert", "Blood bank below safety stock", "O− packed red cells: 8 units (threshold 10).", "/resources",
		func(e *Env) time.Time { return e.minutesAgo(20) }, false},
	{"n3", "record", "Dr. Nadir Saidi commented on Amina Belkacem", "“Can we adjust the treatment tonight if the 18:00 ECG is clean?”", "/patients/p-0042-7781",
		func(e *Env) time.Time { return e.minutesAgo(9) }, false},
	{"n4", "sync", "CHU Annaba went offline", "Last seen 3 h ago. Requests to it are queued and will sync when it is back.", "/network",
		func(e *Env) time.Time { return e.minutesAgo(184) }, true},
	{"n5", "request", "CHU Constantine answered your request", "Second opinion on imaging for MRN 0042-7781 was accepted.", "/workflows",
		func(e *Env) time.Time { return e.daysAgo(1, 12) }, true},
	{"n6", "system", "node-03 updated", "SAGA node 1.8.2 installed. Local data was migrated with no downtime.", "",
		func(e *Env) time.Time { return e.daysAgo(2, 3) }, true},
}

// SeedNotifications inserts the mock notifications, node-wide, read state kept
// (a read one was read when it arrived).
func SeedNotifications(ctx context.Context, q *sqlc.Queries, env *Env) error {
	for _, n := range mockNotifications {
		at := n.at(env)
		p := sqlc.InsertNotificationParams{ID: env.id(n.mockID), Kind: n.kind, Title: n.title, Body: n.body, At: at}
		if n.href != "" {
			href := n.href
			p.Href = &href
		}
		if n.read {
			p.ReadAt = pgtype.Timestamptz{Time: at, Valid: true}
		}
		if err := q.InsertNotification(ctx, p); err != nil {
			return fmt.Errorf("notification %s: %w", n.mockID, err)
		}
	}
	return nil
}
