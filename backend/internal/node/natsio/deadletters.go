package natsio

import (
	"context"
	"time"

	"github.com/hikiuzrx/saga/internal/database/sqlc"
	"github.com/hikiuzrx/saga/pkg/uuid"
)

type PgDeadLetters struct {
	DB  sqlc.DBTX
	Now func() time.Time
}

func (p PgDeadLetters) RecordDeadLetter(ctx context.Context, d DeadLetter) error {
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	return sqlc.New(p.DB).InsertDeadLetter(ctx, sqlc.InsertDeadLetterParams{
		ID: uuid.New(), OriginNode: d.Origin, Subject: d.Subject, StreamSeq: int64(d.StreamSeq),
		Deliveries: int32(d.Deliveries), Reason: d.Reason, Data: d.Data, FailedAt: now(),
	})
}
