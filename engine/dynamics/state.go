package dynamics

import (
	"encoding/binary"
	"fmt"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/fixed"
)

const (
	stateMagic   = "GDYN"
	stateVersion = 2
	bodySize     = 8 + 1 + 4 + 4 + 4 + 4 + 4 + 8*3 + 8*3 + 8*3 + 8*4 + 2 + 1 + 1 + 2
)

// AppendState appends the complete state of the space in the layout of
// specs/dynamics-m35.md, with the bodies in ascending ID order, and returns the result.
func (s *Space) AppendState(dst []byte) []byte {
	c := s.cfg
	dst = append(dst, stateMagic...)
	dst = put(dst, stateVersion, 2)
	dst = put(dst, int64(c.Gravity), 8)
	dst = put(dst, int64(c.Floor), 4)
	dst = put(dst, int64(c.PixelsPerTile), 4)
	dst = put(dst, int64(c.Substeps), 4)
	dst = put(dst, int64(c.Iterations), 4)
	dst = put(dst, int64(c.StepHeight), 4)
	dst = put(dst, int64(c.SleepTicks), 2)
	dst = put(dst, 0, 2)
	dst = put(dst, int64(c.Slop), 4)
	dst = put(dst, int64(c.RestSpeed), 8)
	dst = put(dst, int64(c.SleepSpeed), 8)
	dst = put(dst, int64(c.EventImpulse), 8)
	dst = put(dst, int64(len(s.list)), 4)
	dst = binary.LittleEndian.AppendUint64(dst, s.tick)
	dst = put(dst, 0, 4)
	for i := range s.list {
		b := &s.list[i]
		dst = binary.LittleEndian.AppendUint64(dst, b.ID)
		dst = put(dst, int64(b.Shape.Kind), 1)
		dst = put(dst, int64(b.Shape.Layer), 4)
		dst = put(dst, int64(b.Shape.Mask), 4)
		dst = put(dst, int64(b.size.X), 4)
		dst = put(dst, int64(b.size.Y), 4)
		dst = put(dst, int64(b.Height), 4)
		for _, f := range [...]fixed.Fine{
			b.Position.X, b.Position.Y, b.Z,
			b.Velocity.X, b.Velocity.Y, b.Velocity.Z,
			b.Force.X, b.Force.Y, b.Force.Z,
			b.InverseMass, b.Damping, b.Friction, b.Restitution,
		} {
			dst = put(dst, int64(f), 8)
		}
		dst = put(dst, int64(b.Calm), 2)
		dst = put(dst, int64(boolInt(b.Asleep)), 1)
		dst = put(dst, int64(boolInt(b.Supported)), 1)
		dst = put(dst, int64(b.DropTicks), 2)
	}
	return dst
}

// put appends the low size bytes of v, little-endian.
func put(dst []byte, v int64, size int) []byte {
	var word [8]byte
	binary.LittleEndian.PutUint64(
		word[:],
		uint64(v),
	) // #nosec G115 -- the two's complement bits are the point.
	return append(dst, word[:size]...)
}

// Hash returns the FNV-1a hash of the space's state. It reuses an internal buffer.
func (s *Space) Hash() uint64 {
	s.scratch = s.AppendState(s.scratch[:0])
	h := uint64(14695981039346656037)
	for _, c := range s.scratch {
		h = (h ^ uint64(c)) * 1099511628211
	}
	return h
}

// reader is a cursor over a snapshot that reports running out of data once.
type reader struct {
	data []byte
	bad  bool
}

func (r *reader) take(n int) []byte {
	if len(r.data) < n {
		r.bad = true
		r.data = nil
		return make([]byte, n)
	}
	out := r.data[:n]
	r.data = r.data[n:]
	return out
}

func (r *reader) u8() byte    { return r.take(1)[0] }
func (r *reader) u16() uint16 { return binary.LittleEndian.Uint16(r.take(2)) }
func (r *reader) u32() uint32 { return binary.LittleEndian.Uint32(r.take(4)) }
func (r *reader) u64() uint64 { return binary.LittleEndian.Uint64(r.take(8)) }

func (r *reader) fine() fixed.Fine { return fixed.Fine(r.u64()) }       // #nosec G115 -- a two's complement reinterpretation.
func (r *reader) num() fixed.Num   { return fixed.Num(int32(r.u32())) } // #nosec G115 -- likewise.

// Restore replaces the state of the space with a snapshot from AppendState of a space
// with the same configuration over the same world. It returns ErrInvalid and changes
// nothing if the data is truncated, has trailing bytes, or describes bodies that the
// space would not accept.
func (s *Space) Restore(data []byte) error {
	r := &reader{data: data}
	if string(r.take(4)) != stateMagic || r.u16() != stateVersion {
		return fmt.Errorf("%w: bad magic or version", ErrInvalid)
	}
	var c Config
	c.Gravity = r.fine()
	c.Floor = int32(r.u32())         // #nosec G115 -- reinterpretation.
	c.PixelsPerTile = int32(r.u32()) // #nosec G115 -- reinterpretation.
	c.Substeps = int(r.u32())
	c.Iterations = int(r.u32())
	c.StepHeight = int32(r.u32()) // #nosec G115 -- reinterpretation.
	c.SleepTicks = int(r.u16())
	_ = r.u16()
	c.Slop = r.num()
	c.RestSpeed = r.fine()
	c.SleepSpeed = r.fine()
	c.EventImpulse = r.fine()
	count := r.u32()
	tick := r.u64()
	_ = r.u32()
	if r.bad || c != s.cfg {
		return fmt.Errorf("%w: truncated, or made with another configuration", ErrInvalid)
	}
	if count > MaxBodies || uint64(len(r.data)) != uint64(count)*bodySize {
		return fmt.Errorf("%w: the body count does not match the data", ErrInvalid)
	}
	list := make([]Body, 0, count)
	bodies, err := collide.NewBodies(s.width, s.height)
	if err != nil {
		return fmt.Errorf("dynamics: %w", err)
	}
	for range count {
		b := Body{ID: r.u64()}
		b.Shape.ID = b.ID
		b.Shape.Kind = collide.Kind(r.u8())
		b.Shape.Layer, b.Shape.Mask = r.u32(), r.u32()
		size := fixed.Vec2{X: r.num(), Y: r.num()}
		b.Height = int32(r.u32()) // #nosec G115 -- reinterpretation.
		b.Position = fixed.FineVec2{X: r.fine(), Y: r.fine()}
		b.Z = r.fine()
		b.Velocity = Vec3{r.fine(), r.fine(), r.fine()}
		b.Force = Vec3{r.fine(), r.fine(), r.fine()}
		b.InverseMass, b.Damping, b.Friction, b.Restitution = r.fine(), r.fine(), r.fine(), r.fine()
		b.Calm = r.u16()
		switch flag := r.u8(); flag {
		case 0:
		case 1:
			b.Asleep = true
		default:
			return fmt.Errorf("%w: body %d: bad sleep flag", ErrInvalid, b.ID)
		}
		switch flag := r.u8(); flag {
		case 0:
		case 1:
			b.Supported = true
		default:
			return fmt.Errorf("%w: body %d: bad supported flag", ErrInvalid, b.ID)
		}
		b.DropTicks = r.u16()
		if len(list) > 0 && b.ID <= list[len(list)-1].ID || b.ID == 0 {
			return fmt.Errorf("%w: body IDs must be nonzero and ascending", ErrInvalid)
		}
		if err := s.validateRestored(&b, size); err != nil {
			return err
		}
		if err := bodies.Set(b.Shape); err != nil {
			return fmt.Errorf("%w: body %d: %w", ErrInvalid, b.ID, err)
		}
		list = append(list, b)
	}
	s.list, s.bodies, s.tick = list, bodies, tick
	s.events, s.dropped = s.events[:0], 0
	return nil
}

// validateRestored applies to a decoded body the rules Add applies to a new one.
func (s *Space) validateRestored(b *Body, size fixed.Vec2) error {
	if b.Shape.Kind > collide.Capsule || b.InverseMass < 0 || b.InverseMass > 256*fixed.FineOne ||
		b.Damping < 0 || b.Damping >= fixed.FineOne || b.Friction < 0 || b.Friction > fixed.FineFromInt(maxFriction) ||
		b.Restitution < 0 || b.Restitution > fixed.FineOne || int(b.Calm) > s.cfg.SleepTicks ||
		(b.Asleep && b.InverseMass == 0) || size.X <= 0 || size.Y <= 0 || b.Height < 1 {
		return fmt.Errorf("%w: body %d has a parameter out of range", ErrInvalid, b.ID)
	}
	b.setSize(size)
	b.sync()
	if !wellFormed(b.Shape) {
		return fmt.Errorf("%w: body %d is malformed", ErrInvalid, b.ID)
	}
	if !s.inside(b) {
		return fmt.Errorf("%w: body %d", ErrOutside, b.ID)
	}
	if s.touchesSolid(b) {
		return fmt.Errorf("%w: body %d", ErrEmbedded, b.ID)
	}
	return nil
}
