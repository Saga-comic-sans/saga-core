package seed

import "math"

// rng is web/src/mocks/rng.ts: mulberry32 on uint32, so a seed gives the same
// numbers as the mocks (uint32 wrap-around matches Math.imul and >>> 0).
type rng struct{ a uint32 }

func newRng(seed uint32) *rng { return &rng{a: seed} }

func (r *rng) next() float64 {
	r.a += 0x6d2b79f5
	t := r.a
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + (t^(t>>7))*(t|61)
	return float64(t^(t>>14)) / 4294967296
}

// intn returns an integer in [lo, hi], like rng.int.
func (r *rng) intn(lo, hi int) int { return int(math.Floor(r.next()*float64(hi-lo+1))) + lo }

func pick[T any](r *rng, xs []T) T { return xs[int(math.Floor(r.next()*float64(len(xs))))] }

func (r *rng) chance(p float64) bool { return r.next() < p }
