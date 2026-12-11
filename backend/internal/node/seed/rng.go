package seed

import "math"

// rng is web/src/mocks/rng.ts (mulberry32), so the seeded data matches the mocks.
type rng struct{ a uint32 }

func newRng(seed uint32) *rng { return &rng{a: seed} }

func (r *rng) next() float64 {
	r.a += 0x6d2b79f5
	t := r.a
	t = (t ^ t>>15) * (t | 1)
	t ^= t + (t^t>>7)*(t|61)
	return float64(t^t>>14) / 4294967296
}

func (r *rng) int(lo, hi int) int { return int(math.Floor(r.next()*float64(hi-lo+1))) + lo }

func (r *rng) chance(p float64) bool { return r.next() < p }

func pick[T any](r *rng, list []T) T { return list[int(math.Floor(r.next()*float64(len(list))))] }

type weight[T any] struct {
	v T
	w float64
}

func weighted[T any](r *rng, items []weight[T]) T {
	total := 0.0
	for _, it := range items {
		total += it.w
	}
	x := r.next() * total
	for _, it := range items {
		if x -= it.w; x <= 0 {
			return it.v
		}
	}
	return items[len(items)-1].v
}
