// Package rng provides a small deterministic random number generator for simulation code.
//
// A simulation that replays, saves, or runs online must draw the same numbers on every
// machine and in every run. The generator here is PCG-XSH-RR with 64 bits of state, which uses
// only integer arithmetic, so a seed gives the same stream on every desktop and browser
// target, and the whole state is one number that a save or a state hash can hold. Do not use
// it for anything that must be unpredictable, such as a secret.
//
// The standard library's generators are not a substitute here. The global functions of
// math/rand and math/rand/v2 are seeded randomly, and the seeded sources document no promise
// that the stream of their derived methods stays the same from one Go release to the next.
package rng

import (
	"math"
	"math/bits"

	"github.com/krapht-foundation/goje/engine/fixed"
)

const (
	multiplier = 6364136223846793005
	increment  = 1442695040888963407
)

// Rand is a generator. Its state is a single 64-bit number, so a Rand is a small value:
// copy it to fork the stream, and keep it in a pointer or a struct field to share one. A Rand
// must not be used by several goroutines at once. The zero value is a valid generator, but
// every zero value draws the same stream, so use New to seed one.
type Rand struct{ state uint64 }

// New returns a generator for the seed. Different seeds give unrelated streams, including
// seeds that differ by one.
func New(seed uint64) Rand {
	r := Rand{}
	r.step()
	r.state += seed
	r.step()
	return r
}

// FromState returns the generator whose State is state, so that it continues a stream where
// State left it.
func FromState(state uint64) Rand { return Rand{state} }

// State returns the whole state of the generator. A game keeps it in a save or a snapshot
// and folds it into the hash of its state, so that a replay that has lost track of a draw is
// caught on the tick where it happens.
func (r *Rand) State() uint64 { return r.state }

func (r *Rand) step() uint64 {
	old := r.state
	r.state = old*multiplier + increment
	return old
}

// Uint32 returns a uniform number in [0, 2³²).
func (r *Rand) Uint32() uint32 {
	old := r.step()
	xorshifted := uint32(((old >> 18) ^ old) >> 27) // #nosec G115 -- PCG keeps the low 32 bits.
	return bits.RotateLeft32(xorshifted, -int(old>>59))
}

// Uint64 returns a uniform number in [0, 2⁶⁴). It takes two draws, the high half first.
func (r *Rand) Uint64() uint64 {
	hi := uint64(r.Uint32())
	return hi<<32 | uint64(r.Uint32())
}

// uintN returns a uniform number in [0, n) without bias, for n above zero. It multiplies a
// draw by n and keeps the high word, and redraws the few draws that would make some results
// more likely than others (Lemire's method).
func (r *Rand) uintN(n uint64) uint64 {
	if n <= math.MaxUint32 {
		m := uint64(r.Uint32()) * n
		if low := uint32(m); uint64(low) < n { // #nosec G115 -- the low word is wanted.
			threshold := uint32(-n) % uint32(n) // #nosec G115 -- n fits in 32 bits here.
			for low < threshold {
				m = uint64(r.Uint32()) * n
				low = uint32(m) // #nosec G115 -- the low word is wanted.
			}
		}
		return m >> 32
	}
	hi, lo := bits.Mul64(r.Uint64(), n)
	if lo < n {
		threshold := -n % n
		for lo < threshold {
			hi, lo = bits.Mul64(r.Uint64(), n)
		}
	}
	return hi
}

// IntN returns a uniform number in [0, n), and 0 without a draw when n is not positive, so
// the result is always defined.
func (r *Rand) IntN(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.uintN(uint64(n))) // #nosec G115 -- n is positive, and the result is below n.
}

// Range returns a uniform number in [low, high), and low without a draw when high is not
// greater than low.
func (r *Rand) Range(low, high int) int {
	if high <= low {
		return low
	}
	// The difference is exact in 64 unsigned bits even when it overflows an int.
	return int(
		uint64(low) + r.uintN(uint64(high)-uint64(low)),
	) // #nosec G115 -- the sum wraps back into [low, high).
}

// Num returns a uniform Num in [low, high), counting every 1/256 unit as one outcome. It
// returns low when high is not greater than low.
func (r *Rand) Num(low, high fixed.Num) fixed.Num {
	if high <= low {
		return low
	}
	return fixed.Num(
		int64(low) + int64(r.uintN(uint64(int64(high)-int64(low)))),
	) // #nosec G115 -- the sum lies in [low, high).
}

// Angle returns a uniform direction.
func (r *Rand) Angle() fixed.Angle { return fixed.Angle(r.Uint32()) }

// Bool returns true or false with equal probability. It uses the high bit of a draw, which is
// the strongest.
func (r *Rand) Bool() bool { return r.Uint32()>>31 == 1 }

// Chance returns true with probability num/den. A num of at least den is always true, and a
// num of zero or less is never true. A den that is not positive is never true and draws nothing.
func (r *Rand) Chance(num, den int) bool { return den > 0 && r.IntN(den) < num }

// Shuffle puts n items in a uniformly random order. It calls swap to exchange the items at two
// indexes, as the Fisher-Yates algorithm does, and draws n−1 numbers.
func (r *Rand) Shuffle(n int, swap func(i, j int)) {
	for i := n - 1; i > 0; i-- {
		swap(i, r.IntN(i+1))
	}
}

// Perm returns a uniformly random permutation of 0 through n−1, and an empty slice when n is not
// positive. It is PermInto on a new slice.
func (r *Rand) Perm(n int) []int {
	p := make([]int, max(n, 0))
	r.PermInto(p)
	return p
}

// PermInto sets p to a uniformly random permutation of 0 through len(p)−1 without allocating.
// It fills p with the identity and calls Shuffle on it, so the stream and the result are those
// of the Fisher-Yates algorithm of Shuffle (i from len(p)−1 down to 1, swapping p[i] with
// p[IntN(i+1)]), and it draws len(p)−1 numbers. A test pins the result for a seed.
func (r *Rand) PermInto(p []int) {
	for i := range p {
		p[i] = i
	}
	r.Shuffle(len(p), func(i, j int) { p[i], p[j] = p[j], p[i] })
}

// Split returns a generator seeded from the next draws of r, so that a system with its own
// stream, such as loot or spawns, is not disturbed when another system draws more or fewer
// numbers. Splitting itself spends two draws from r.
func (r *Rand) Split() Rand { return New(r.Uint64()) }

// Pick returns a uniformly chosen element of items, or the zero value without a draw when items
// is empty.
func Pick[T any](r *Rand, items []T) T {
	var zero T
	if len(items) == 0 {
		return zero
	}
	return items[r.IntN(len(items))]
}
