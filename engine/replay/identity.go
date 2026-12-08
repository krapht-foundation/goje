package replay

import "encoding/binary"

// Identity returns a content value that also stands for the parts of a run's identity that are
// not game content, such as its seed or a table of key bindings. Store it in Meta.Content, so
// that a recording or save made with another seed or binding table is refused with
// ErrContentMismatch and never replayed from a different start.
//
// It is defined as ContentHash of the 8 bytes of content, least significant first, followed by
// the parts, so each part is length-prefixed and the same bytes in other parts give another
// value. Build a part from a number with binary.LittleEndian.AppendUint64 and from a
// binding table with a fixed order of its entries. The value is the same on every target.
func Identity(content uint64, parts ...[]byte) uint64 {
	all := make([][]byte, 0, len(parts)+1)
	all = append(all, binary.LittleEndian.AppendUint64(nil, content))
	return ContentHash(append(all, parts...)...)
}
