package outbox

import (
	"context"
	"log/slog"
	"sync"
)

// Publisher sends one message; msgID lets the receiving side drop duplicates.
type Publisher interface {
	Publish(ctx context.Context, subject, msgID string, data []byte) error
}

type SeqPublisher interface {
	PublishSeq(ctx context.Context, subject, msgID string, data []byte) (uint64, error)
}

// Message is one publish recorded by MemoryPublisher.
type Message struct {
	Subject string
	MsgID   string
	Data    []byte
}

// MemoryPublisher records messages in memory; Fail, when set, decides which publishes fail.
type MemoryPublisher struct {
	mu   sync.Mutex
	msgs []Message
	Fail func(m Message) error
	// Published, when set, is called after a message is recorded.
	Published func(m Message)
}

func (p *MemoryPublisher) Publish(_ context.Context, subject, msgID string, data []byte) error {
	m := Message{Subject: subject, MsgID: msgID, Data: append([]byte(nil), data...)}
	p.mu.Lock()
	fail := p.Fail
	p.mu.Unlock()
	if fail != nil {
		if err := fail(m); err != nil {
			return err
		}
	}
	p.mu.Lock()
	p.msgs = append(p.msgs, m)
	hook := p.Published
	p.mu.Unlock()
	if hook != nil {
		hook(m)
	}
	return nil
}

// SetFail replaces the failure rule.
func (p *MemoryPublisher) SetFail(fail func(m Message) error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Fail = fail
}

// Messages returns a copy of what was published, in order.
func (p *MemoryPublisher) Messages() []Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Message(nil), p.msgs...)
}

// LogPublisher only logs; it stands in until the NATS publisher exists.
type LogPublisher struct{ Log *slog.Logger }

func (p LogPublisher) Publish(ctx context.Context, subject, msgID string, data []byte) error {
	p.Log.DebugContext(ctx, "outbox publish (no-op)", "subject", subject, "msg_id", msgID, "bytes", len(data))
	return nil
}
