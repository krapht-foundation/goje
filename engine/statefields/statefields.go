// Package statefields lets a game describe its simulation state once and get four
// things from that one description: a 64-bit state hash for engine.Hasher, a field
// list for engine.Describer, a versioned binary snapshot for engine.Snapshotter,
// and the matching restore. The byte layout and the hash are defined in
// specs/statefields-v1.md.
//
// A type implements Fielder: its Fields method calls Int, Bool, or Len for each piece
// of state, always in the same order, and Enter and Leave around a group. The same
// method then runs in four modes, so a field that is hashed cannot be forgotten by
// the save, and the other way round. Fields added in a later snapshot version are
// guarded with Visitor.Since, which is the whole migration mechanism.
//
// Restoring runs Fields on the value it fills, so a failed restore leaves that value
// half written. Restore into a fresh value and keep it only when Restore returns nil.
package statefields

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
)

// MaxDepth is the deepest nesting of Enter that a Visitor tracks.
const MaxDepth = 16

// Errors a Visitor reports. A message wraps one of them and names the field.
var (
	// ErrVersion means the snapshot has no version, version 0, or a version newer than
	// the reader's current one.
	ErrVersion = errors.New("statefields: unsupported snapshot version")
	// ErrTruncated means the snapshot ended inside a value.
	ErrTruncated = errors.New("statefields: truncated snapshot")
	// ErrMalformed means a value is not the shortest encoding of a 64-bit integer.
	ErrMalformed = errors.New("statefields: malformed value")
	// ErrRange means a value does not fit its field, or is not 0 or 1 for a Bool.
	ErrRange = errors.New("statefields: value out of range")
	// ErrLength means a Len outside 0 through its limit.
	ErrLength = errors.New("statefields: length out of range")
	// ErrTrailing means bytes remain after the last field.
	ErrTrailing = errors.New("statefields: trailing bytes after the snapshot")
	// ErrDepth means Enter nested deeper than MaxDepth.
	ErrDepth = errors.New("statefields: groups nested too deeply")
)

// Fielder is a type that describes its state to a Visitor.
type Fielder interface {
	Fields(v *Visitor)
}

type mode uint8

const (
	hashing mode = iota
	describing
	writing
	reading
)

// Visitor runs one pass over a game's state. Create it with Hasher, Describer,
// Writer, or Reader, and use it for one pass. The hash path allocates nothing per
// field.
type Visitor struct {
	mode    mode
	version int
	hash    uint64
	visit   func(path string, value uint64)
	out     []byte
	in      []byte
	err     error
	depth   int
	stack   [MaxDepth]frame
	buf     []byte // The path under construction, reused between fields.
}

type frame struct {
	name  string
	index int
}

const (
	fnvOffset = 14695981039346656037
	fnvPrime  = 1099511628211
)

// Hasher returns a visitor that folds every value into an FNV-1a hash.
func Hasher() *Visitor { return &Visitor{mode: hashing, hash: fnvOffset} }

// Describer returns a visitor that calls visit with the path and value of every
// field, as engine.Describer wants. Paths look like "plot[3].days". It allocates one
// string for each field, which suits a diagnostic and not a hot path.
func Describer(visit func(path string, value uint64)) *Visitor {
	return &Visitor{mode: describing, visit: visit}
}

// Writer returns a visitor that appends a snapshot at the given format version,
// which must be at least 1. Fields guarded by Since for a later version are left out.
func Writer(version int) *Visitor {
	v := &Visitor{mode: writing, version: version}
	if version < 1 {
		v.err = fmt.Errorf("%w: cannot write version %d", ErrVersion, version)
		return v
	}
	v.out = binary.AppendUvarint(nil, uint64(version))
	return v
}

// Reader returns a visitor that reads a snapshot. The version in its header must be
// from 1 through current, the newest version the game can read, so a save from a
// newer game is refused and never misread.
func Reader(data []byte, current int) (*Visitor, error) {
	ver, n := binary.Uvarint(data)
	switch {
	case n <= 0:
		return nil, fmt.Errorf("%w: no version header", ErrVersion)
	case ver == 0 || ver > uint64(max(current, 0)):
		return nil, fmt.Errorf("%w: %d, this game reads 1 through %d", ErrVersion, ver, current)
	case n != uvarintLen(ver):
		return nil, fmt.Errorf("%w: version is not minimal", ErrMalformed)
	}
	return &Visitor{
		mode:    reading,
		version: int(ver),
		in:      data[n:],
	}, nil // #nosec G115 -- ver <= current.
}

// Version is the format version being written or read, and 0 for the hash and the
// description.
func (v *Visitor) Version() int { return v.version }

// Since reports whether the snapshot format has the fields introduced in version n.
// In the hash and describe modes it is always true. A field guarded by Since keeps
// the value the type already has when an older snapshot is read.
func (v *Visitor) Since(n int) bool {
	return v.mode == hashing || v.mode == describing || v.version >= n
}

// Enter starts a named group, such as one element of a slice, and Leave ends it.
// Index is the element number, or -1 for a group that is not an element. Names
// nest at most MaxDepth deep; deeper nesting sets Err to ErrDepth.
func (v *Visitor) Enter(name string, index int) {
	if v.depth < MaxDepth {
		v.stack[v.depth] = frame{name, index}
	} else {
		v.fail(ErrDepth, name)
	}
	v.depth++
}

// Leave ends the latest group. An unmatched Leave does nothing.
func (v *Visitor) Leave() {
	if v.depth > 0 {
		v.depth--
	}
}

// Err is the first problem the visitor met: damaged data in a Reader, or misuse.
func (v *Visitor) Err() error { return v.err }

// Sum is the hash of a Hasher.
func (v *Visitor) Sum() uint64 { return v.hash }

// Bytes is the snapshot a Writer made. It is nil when Err is not nil.
func (v *Visitor) Bytes() []byte {
	if v.err != nil {
		return nil
	}
	return v.out
}

// Done returns the first error of a Reader, or ErrTrailing when bytes are left over.
func (v *Visitor) Done() error {
	if v.err == nil && len(v.in) != 0 {
		v.err = fmt.Errorf("%w: %d bytes", ErrTrailing, len(v.in))
	}
	return v.err
}

func (v *Visitor) fail(err error, name string) {
	if v.err == nil {
		v.err = fmt.Errorf("%w at %s", err, v.path(name))
	}
}

// Integer is every integer type a field may have.
type Integer interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64
}

// Int visits one integer field. A Reader stores the value, and refuses one that does
// not fit the field's type.
func Int[T Integer](v *Visitor, name string, p *T) {
	switch v.mode {
	case hashing:
		x := uint64(int64(*p)) // #nosec G115 -- two's complement is the defined hash input.
		for range 8 {
			v.hash = (v.hash ^ (x & 0xff)) * fnvPrime
			x >>= 8
		}
	case describing:
		v.visit(
			v.path(name),
			uint64(int64(*p)),
		) // #nosec G115 -- two's complement is the Describer's rule.
	case writing:
		if v.err == nil {
			v.out = binary.AppendVarint(v.out, int64(*p))
		}
	case reading:
		x, ok := v.readVarint(name)
		if !ok {
			return
		}
		if int64(T(x)) != x { // #nosec G115 -- the round trip is the range check.
			v.fail(ErrRange, name)
			return
		}
		*p = T(x) // #nosec G115 -- checked above.
	}
}

// Bool visits one boolean field. It is hashed, described, and written as 0 or 1, and a
// Reader refuses any other value.
func Bool(v *Visitor, name string, p *bool) {
	x := uint8(0)
	if *p {
		x = 1
	}
	Int(v, name, &x)
	if v.mode == reading && v.err == nil {
		if x > 1 {
			v.fail(ErrRange, name)
			return
		}
		*p = x == 1
	}
}

// Len visits the number n of elements of a variable-sized part of the state, and
// returns the number to visit. A Reader refuses a length below 0 or above limit and
// then returns 0, so a loop over the result ends, and a damaged length can never
// allocate more than limit elements. Every other mode returns n unchanged and
// ignores limit, so choose limit as the largest size the game can reach.
func Len(v *Visitor, name string, n, limit int) int {
	if v.mode != reading {
		x := int64(n)
		Int(v, name, &x)
		return n
	}
	x, ok := v.readVarint(name)
	if !ok {
		return 0
	}
	if x < 0 || x > int64(limit) {
		v.fail(ErrLength, name)
		return 0
	}
	return int(x)
}

// readVarint reads one canonical zigzag varint, or records the problem and reports false.
func (v *Visitor) readVarint(name string) (int64, bool) {
	if v.err != nil {
		return 0, false
	}
	u, n := binary.Uvarint(v.in)
	switch {
	case n == 0:
		v.fail(ErrTruncated, name)
		return 0, false
	case n < 0 || n != uvarintLen(u):
		v.fail(ErrMalformed, name)
		return 0, false
	}
	v.in = v.in[n:]
	return int64(u>>1) ^ -int64(u&1), true // #nosec G115 -- zigzag decoding.
}

func uvarintLen(u uint64) int {
	var b [binary.MaxVarintLen64]byte
	return binary.PutUvarint(b[:], u)
}

// path joins the open groups and name, such as "plot[3].days". It reuses one buffer.
func (v *Visitor) path(name string) string {
	b := v.buf[:0]
	for i := range min(v.depth, MaxDepth) {
		f := &v.stack[i]
		b = append(b, f.name...)
		if f.index >= 0 {
			b = append(b, '[')
			b = strconv.AppendInt(b, int64(f.index), 10)
			b = append(b, ']')
		}
		b = append(b, '.')
	}
	b = append(b, name...)
	v.buf = b
	return string(b)
}

// Hash returns the state hash of s.
func Hash(s Fielder) uint64 {
	h := Hasher()
	s.Fields(h)
	return h.Sum()
}

// Describe calls visit for every field of s, in the order of Fields.
func Describe(s Fielder, visit func(path string, value uint64)) {
	s.Fields(Describer(visit))
}

// Snapshot returns the snapshot of s at the given version.
func Snapshot(s Fielder, version int) ([]byte, error) {
	w := Writer(version)
	s.Fields(w)
	if err := w.Err(); err != nil {
		return nil, err
	}
	return w.Bytes(), nil
}

// Restore reads a snapshot into s. current is the newest version the game reads. See
// the package comment on restoring into a fresh value.
func Restore(s Fielder, data []byte, current int) error {
	r, err := Reader(data, current)
	if err != nil {
		return err
	}
	s.Fields(r)
	return r.Done()
}
