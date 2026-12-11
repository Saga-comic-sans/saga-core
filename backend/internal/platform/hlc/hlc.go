package hlc

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

const logicalBits = 16

// DefaultMaxDrift is how far ahead of the local clock a remote timestamp may be.
const DefaultMaxDrift = time.Minute

// ErrDrift reports a remote timestamp too far in the future to be trusted.
var ErrDrift = errors.New("hlc: remote timestamp beyond max drift")

// Clock issues hybrid logical timestamps. It is safe for concurrent use.
type Clock struct {
	mu       sync.Mutex
	now      func() time.Time
	last     int64
	maxDrift time.Duration
}

// Option configures a Clock.
type Option func(*Clock)

// WithMaxDrift sets how far ahead of the local clock Update accepts a remote timestamp.
func WithMaxDrift(d time.Duration) Option { return func(c *Clock) { c.maxDrift = d } }

// New returns a clock reading wall time from now that never issues a timestamp
// at or below last (the highest one already stored, so a restart never goes back).
func New(now func() time.Time, last int64, opts ...Option) *Clock {
	c := &Clock{now: now, last: last, maxDrift: DefaultMaxDrift}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Pack builds a timestamp from a physical time and a logical counter.
func Pack(t time.Time, logical uint16) int64 { return t.UnixMilli()<<logicalBits | int64(logical) }

// Physical is the wall time part of ts.
func Physical(ts int64) time.Time { return time.UnixMilli(ts >> logicalBits) }

// Logical is the counter part of ts.
func Logical(ts int64) uint16 { return uint16(ts & (1<<logicalBits - 1)) }

// Now issues a timestamp for a local event.
func (c *Clock) Now() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.advance(c.last)
}

// Update merges a timestamp received from another node and issues one after both.
func (c *Clock) Update(remote int64) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if limit := c.now().Add(c.maxDrift); Physical(remote).After(limit) {
		return 0, fmt.Errorf("%w: %s is after %s", ErrDrift, Physical(remote).UTC().Format(time.RFC3339Nano), limit.UTC().Format(time.RFC3339Nano))
	}
	return c.advance(max(c.last, remote)), nil
}

// Last is the highest timestamp issued or seen so far.
func (c *Clock) Last() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last
}

func (c *Clock) advance(floor int64) int64 {
	if wall := c.now().UnixMilli() << logicalBits; wall > floor {
		c.last = wall
	} else {
		c.last = floor + 1
	}
	return c.last
}
