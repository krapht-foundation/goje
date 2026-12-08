// Package ring is a fixed-capacity ring buffer that keeps the newest values:
// pushing onto a full ring drops the oldest. It suits a fading trail, a strip
// chart, and the recent history of a simulation.
//
// A Ring allocates once, in New. Push, the accessors, and the iterators never
// allocate, hold no clock and no random numbers, and give the same sequence on
// every desktop and browser target. The ring keeps its values in a plain slice
// with a start index, and the start index is not state: two rings that hold the
// same values from oldest to newest are equal for a game, whatever their
// storage offsets. To put a Ring in a hash or a save, describe its values in
// that order with engine/statefields, as docs/simulation.md shows.
//
// A Ring is not safe for concurrent use. Copying a Ring value copies the slice
// header and not the storage, so the copy and the original overwrite each
// other: keep a Ring behind the pointer that New returns.
package ring

import "iter"

// Ring holds up to Cap values and, when full, overwrites the oldest on Push.
// The zero value is an empty ring of capacity 0: Push on it drops the value and
// every accessor reports an empty ring. Make a ring with room using New.
type Ring[T any] struct {
	items []T
	start int // Index in items of the oldest value.
	n     int
}

// New returns an empty ring that holds up to capacity values. It panics when
// capacity is negative, which is a programming error. A capacity of 0 is valid
// and gives a ring that drops every push.
func New[T any](capacity int) *Ring[T] {
	if capacity < 0 {
		panic("ring: negative capacity") //nolint:forbidigo // A programming error.
	}
	return &Ring[T]{items: make([]T, capacity)}
}

// Push adds v as the newest value and drops the oldest when the ring is full.
// On a ring of capacity 0 it does nothing.
func (r *Ring[T]) Push(v T) {
	c := len(r.items)
	if c == 0 {
		return
	}
	if r.n < c {
		r.items[r.index(r.n)] = v
		r.n++
		return
	}
	r.items[r.start] = v
	r.start = r.index(1)
}

// Len returns how many values the ring holds.
func (r *Ring[T]) Len() int { return r.n }

// Cap returns how many values the ring holds when full.
func (r *Ring[T]) Cap() int { return len(r.items) }

// Reset empties the ring and keeps its storage. Values pushed earlier stay in
// the storage until they are overwritten, so a T that holds pointers keeps
// them alive until then.
func (r *Ring[T]) Reset() { r.start, r.n = 0, 0 }

// At returns the i-th value counting from the oldest: At(0) is the oldest and
// At(Len()-1) the newest. It panics when i is outside [0, Len()).
func (r *Ring[T]) At(i int) T { return *r.Ref(i) }

// Back returns the i-th value counting from the newest: Back(0) is the newest
// and Back(Len()-1) the oldest. It panics when i is outside [0, Len()).
func (r *Ring[T]) Back(i int) T { return r.At(r.n - 1 - i) }

// Ref returns a pointer to the value At returns, so a caller can change it in
// place, as a statefields reader does. The pointer stays valid until a Push
// overwrites that slot, and a Push on a full ring overwrites the oldest value.
// It panics when i is outside [0, Len()).
func (r *Ring[T]) Ref(i int) *T {
	if uint(i) >= uint(r.n) {
		panic("ring: index out of range") //nolint:forbidigo // A programming error.
	}
	return &r.items[r.index(i)]
}

// Oldest returns the oldest value, or false when the ring is empty.
func (r *Ring[T]) Oldest() (v T, ok bool) {
	if r.n == 0 {
		return v, false
	}
	return r.items[r.start], true
}

// Newest returns the newest value, or false when the ring is empty.
func (r *Ring[T]) Newest() (v T, ok bool) {
	if r.n == 0 {
		return v, false
	}
	return r.items[r.index(r.n-1)], true
}

// All returns an iterator over the values from the oldest to the newest. The
// index it yields is the argument that At takes. Pushing while iterating is
// allowed and does not allocate, but then the sequence is unspecified.
func (r *Ring[T]) All() iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i := 0; i < r.n; i++ {
			if !yield(i, r.items[r.index(i)]) {
				return
			}
		}
	}
}

// Backward returns an iterator over the values from the newest to the oldest.
// The index it yields is the argument that Back takes, so 0 is the newest
// value, which suits a trail whose alpha falls with age.
func (r *Ring[T]) Backward() iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i := 0; i < r.n; i++ {
			if !yield(i, r.items[r.index(r.n-1-i)]) {
				return
			}
		}
	}
}

// index maps a position counted from the oldest value to a slot. The sum stays
// below 2*len(items), so one conditional subtraction replaces a modulo.
func (r *Ring[T]) index(i int) int {
	i += r.start
	if c := len(r.items); i >= c {
		i -= c
	}
	return i
}
