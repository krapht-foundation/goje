package statefields

import (
	"encoding/binary"
	"strconv"
)

// Packed runs. A game whose state holds a grid or a table of thousands of small
// numbers would need a field for each one, and the field list of engine.Describer
// is bounded (desync.MaxFields is 8192). Bytes, Uint16s, and Int32s visit a whole
// slice as one length and as words of 8 bytes, so the field list has one entry for
// every 8 bytes, 4 uint16 values, or 2 int32 values. See specs/statefields-v1.md.

// PackedBytes is the number of bytes that one word of a packed run holds.
const PackedBytes = 8

type packable interface{ ~uint8 | ~uint16 | ~int32 }

// Bytes visits a byte slice of at most limit elements as a packed run. The hash and
// the description see the length and then the bytes as words, the first byte being
// the least significant, with the last word padded with zeros. A snapshot holds the
// length as Len does and then the raw bytes. Reading refuses a length above limit
// and replaces the slice with a new one, or with its empty slice when the length
// is 0. Reading leaves it unchanged after an error.
//
// The description names the length "name.len" and word i "name.w1[i]", so a
// difference reported by desync can be located to a byte.
func Bytes[T ~uint8](v *Visitor, name string, p *[]T, limit int) {
	packed(v, name, "w1", 1, p, limit)
}

// Uint16s is Bytes for a slice of 16-bit values, 4 to a word, each stored least
// significant byte first. The words are named "name.w2[i]".
func Uint16s[T ~uint16](v *Visitor, name string, p *[]T, limit int) {
	packed(v, name, "w2", 2, p, limit)
}

// Int32s is Bytes for a slice of 32-bit values, 2 to a word, each stored as its
// two's complement least significant byte first. The words are named "name.w4[i]".
func Int32s[T ~int32](v *Visitor, name string, p *[]T, limit int) {
	packed(v, name, "w4", 4, p, limit)
}

func packed[T packable](v *Visitor, name, word string, width int, p *[]T, limit int) {
	v.Enter(name, -1)
	defer v.Leave()
	s := *p
	n := Len(v, "len", len(s), limit)
	per := PackedBytes / width
	mask := uint64(1)<<(8*width) - 1
	switch v.mode {
	case hashing, describing:
		var idx []byte
		for w := 0; w*per < n; w++ {
			var x uint64
			for k := 0; k < per && w*per+k < n; k++ {
				x |= (uint64(s[w*per+k]) & mask) << (8 * width * k)
			}
			if v.mode == hashing {
				for range 8 {
					v.hash = (v.hash ^ (x & 0xff)) * fnvPrime
					x >>= 8
				}
				continue
			}
			idx = append(strconv.AppendInt(append(idx[:0], '['), int64(w), 10), ']')
			v.visit(v.path(word)+string(idx), x)
		}
	case writing:
		if v.err != nil {
			return
		}
		for _, e := range s {
			x := uint64(e) & mask
			for range width {
				v.out = append(v.out, byte(x))
				x >>= 8
			}
		}
	case reading:
		if v.err != nil {
			return
		}
		if len(v.in)/width < n { // Checked before allocating, so a damaged length costs nothing.
			v.fail(ErrTruncated, word)
			return
		}
		if n == 0 {
			*p = s[:0]
			return
		}
		out := make([]T, n)
		for i := range out {
			var x uint64
			switch width {
			case 1:
				x = uint64(v.in[i])
			case 2:
				x = uint64(binary.LittleEndian.Uint16(v.in[2*i:]))
			default:
				x = uint64(binary.LittleEndian.Uint32(v.in[4*i:]))
			}
			out[i] = T(x) // #nosec G115 -- truncation to the element width is the defined decoding.
		}
		v.in = v.in[n*width:]
		*p = out
	}
}
