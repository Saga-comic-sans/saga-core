package hlc

import (
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeWall struct {
	mu sync.Mutex
	t  time.Time
}

func (f *fakeWall) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *fakeWall) set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = t
}

var t0 = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

func TestNow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		steps []time.Time
		want  []int64
	}{
		{
			name:  "wall clock moves forward",
			steps: []time.Time{t0, t0.Add(time.Millisecond)},
			want:  []int64{Pack(t0, 0), Pack(t0.Add(time.Millisecond), 0)},
		},
		{
			name:  "same millisecond increments the logical counter",
			steps: []time.Time{t0, t0, t0},
			want:  []int64{Pack(t0, 0), Pack(t0, 1), Pack(t0, 2)},
		},
		{
			name:  "wall clock goes backwards",
			steps: []time.Time{t0, t0.Add(-time.Hour), t0.Add(-time.Second)},
			want:  []int64{Pack(t0, 0), Pack(t0, 1), Pack(t0, 2)},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := &fakeWall{t: tc.steps[0]}
			c := New(w.now, 0)
			for i, at := range tc.steps {
				w.set(at)
				if got := c.Now(); got != tc.want[i] {
					t.Fatalf("step %d: got %d (%s+%d), want %d", i, got, Physical(got), Logical(got), tc.want[i])
				}
			}
		})
	}
}

func TestNewSeededFromLast(t *testing.T) {
	t.Parallel()
	stored := Pack(t0.Add(time.Hour), 7)
	c := New(func() time.Time { return t0 }, stored)
	if got := c.Now(); got <= stored {
		t.Fatalf("got %d, want > stored %d", got, stored)
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		last    int64
		remote  int64
		want    int64
		wantErr error
	}{
		{name: "larger remote wins and ticks", last: Pack(t0, 3), remote: Pack(t0.Add(10*time.Second), 5), want: Pack(t0.Add(10*time.Second), 6)},
		{name: "smaller remote keeps local order", last: Pack(t0, 3), remote: Pack(t0.Add(-time.Second), 9), want: Pack(t0, 4)},
		{name: "same millisecond takes the larger counter", last: Pack(t0, 3), remote: Pack(t0, 8), want: Pack(t0, 9)},
		{name: "within max drift", last: 0, remote: Pack(t0.Add(59*time.Second), 0), want: Pack(t0.Add(59*time.Second), 1)},
		{name: "beyond max drift", last: Pack(t0, 3), remote: Pack(t0.Add(61*time.Second), 0), wantErr: ErrDrift},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := New(func() time.Time { return t0 }, tc.last)
			got, err := c.Update(tc.remote)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil {
				if c.Last() != tc.last {
					t.Fatalf("rejected update moved the clock to %d", c.Last())
				}
				return
			}
			if got != tc.want {
				t.Fatalf("got %s+%d, want %s+%d", Physical(got), Logical(got), Physical(tc.want), Logical(tc.want))
			}
			if next := c.Now(); next <= got {
				t.Fatalf("Now after Update = %d, want > %d", next, got)
			}
		})
	}
}

func TestMaxDriftOption(t *testing.T) {
	t.Parallel()
	c := New(func() time.Time { return t0 }, 0, WithMaxDrift(time.Second))
	if _, err := c.Update(Pack(t0.Add(2*time.Second), 0)); !errors.Is(err, ErrDrift) {
		t.Fatalf("err = %v, want ErrDrift", err)
	}
}

func TestLogicalOverflowCarries(t *testing.T) {
	t.Parallel()
	c := New(func() time.Time { return t0 }, Pack(t0, 0xFFFF))
	got := c.Now()
	if !Physical(got).Equal(t0.Add(time.Millisecond)) || Logical(got) != 0 {
		t.Fatalf("got %s+%d, want the next millisecond", Physical(got), Logical(got))
	}
}

func TestConcurrentTimestampsAreUnique(t *testing.T) {
	t.Parallel()
	w := &fakeWall{t: t0}
	c := New(w.now, 0)
	const workers, each = 8, 500
	out := make(chan int64, workers*each)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range each {
				if (i+j)%50 == 0 {
					w.set(t0.Add(time.Duration(j%3-1) * time.Millisecond))
				}
				if j%2 == 0 {
					out <- c.Now()
				} else {
					ts, err := c.Update(Pack(t0, uint16(j)))
					if err != nil {
						t.Error(err)
						return
					}
					out <- ts
				}
			}
		}()
	}
	wg.Wait()
	close(out)
	seen := map[int64]bool{}
	for ts := range out {
		if seen[ts] {
			t.Fatalf("timestamp %d issued twice", ts)
		}
		seen[ts] = true
	}
	if len(seen) != workers*each {
		t.Fatalf("got %d timestamps, want %d", len(seen), workers*each)
	}
}
