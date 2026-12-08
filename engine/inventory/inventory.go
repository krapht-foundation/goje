// Package inventory is a fixed row of item slots whose first few are a hotbar.
//
// An item is a small integer that the game defines. Goje carries no item table: names, icons,
// stack limits, and what an item does belong to the game, which passes an item's stack limit to
// Add. A Bag holds only plain integers, so it can be hashed, saved, and replayed. The guide is
// docs/lifesim.md and the contract is specs/inventory-v1.md.
package inventory

import (
	"encoding/binary"
	"errors"
	"math"
)

// Item identifies a kind of item. None is the empty slot, and the game numbers its items from 1.
type Item uint16

// None is the item of an empty slot.
const None Item = 0

const (
	// MaxStack is the largest number of items one slot holds.
	MaxStack = math.MaxUint16
	// MaxSlots is the most slots a Bag has.
	MaxSlots = 1024
)

// ErrBag reports a size that no Bag has, and bytes that do not encode a Bag.
var ErrBag = errors.New("inventory: invalid bag")

// Slot holds Count items of one kind. An empty slot is the zero Slot: Item None and Count 0.
// Every other slot holds an item and a Count of at least 1.
type Slot struct {
	Item  Item
	Count uint16
}

// Bag is a row of slots whose first Hotbar slots are the hotbar, and the selected hotbar index.
// The fields are plain data, so a game can read the slots, hash the bag with Hash, and save it
// with AppendBinary. Change the slots with Add and Take so that no slot holds more than the
// item's stack limit or an item with a count of 0.
type Bag struct {
	Slots    []Slot
	Hotbar   int // The first Hotbar slots are the hotbar.
	Selected int // The selected hotbar slot, from 0 to Hotbar-1.
}

// New returns an empty bag of slots slots whose first hotbar slots are the hotbar, with slot 0
// selected. It returns ErrBag for a slot count outside 0 to MaxSlots and for a hotbar that is
// negative or larger than the bag.
func New(slots, hotbar int) (*Bag, error) {
	if slots < 0 || slots > MaxSlots || hotbar < 0 || hotbar > slots {
		return nil, ErrBag
	}
	return &Bag{Slots: make([]Slot, slots), Hotbar: hotbar}, nil
}

// Add puts n items on stacks of at most stack and returns how many did not fit. It fills the
// stacks of the same item first, in slot order, and then the empty slots, and it never touches a
// slot before index from, so a game that picks things up into the backpack passes the size of
// the hotbar and a game that fills any slot passes 0. A stack limit is limited to 1 through
// MaxStack. Nothing is added, and n comes back, for the item None, for a count of 0 or less (0
// comes back), and for a from at or beyond the end.
func (b *Bag) Add(item Item, n, stack, from int) (left int) {
	if item == None || n <= 0 {
		return max(n, 0)
	}
	stack = min(max(stack, 1), MaxStack)
	from = max(from, 0)
	for i := from; i < len(b.Slots) && n > 0; i++ {
		if s := &b.Slots[i]; s.Item == item && int(s.Count) < stack {
			put := min(n, stack-int(s.Count))
			s.Count += uint16(put) // #nosec G115 -- The count stays at or below stack, at most MaxStack.
			n -= put
		}
	}
	for i := from; i < len(b.Slots) && n > 0; i++ {
		if s := &b.Slots[i]; s.Item == None {
			put := min(n, stack)
			*s = Slot{Item: item, Count: uint16(put)} // #nosec G115 -- put is at most stack.
			n -= put
		}
	}
	return n
}

// Count is how many of an item the bag holds. The count of None is 0.
func (b *Bag) Count(item Item) (n int) {
	if item == None {
		return 0
	}
	for _, s := range b.Slots {
		if s.Item == item {
			n += int(s.Count)
		}
	}
	return n
}

// Take removes n of an item, from the last slots first so that the hotbar empties last, and
// reports true. It changes nothing and reports false when the bag holds fewer than n, or n is
// negative. A Take of 0 reports true and changes nothing.
func (b *Bag) Take(item Item, n int) bool {
	if n < 0 || b.Count(item) < n {
		return false
	}
	for i := len(b.Slots) - 1; i >= 0 && n > 0; i-- {
		if s := &b.Slots[i]; s.Item == item {
			take := min(n, int(s.Count))
			s.Count -= uint16(take) // #nosec G115 -- take is at most the count.
			n -= take
			if s.Count == 0 {
				*s = Slot{}
			}
		}
	}
	return true
}

// Cycle moves the selection by d slots around the hotbar, forward for a positive d. It does
// nothing when the bag has no hotbar.
func (b *Bag) Cycle(d int) {
	if b.Hotbar < 1 {
		return
	}
	b.Selected = ((b.Selected+d%b.Hotbar)%b.Hotbar + b.Hotbar) % b.Hotbar
}

// Select selects hotbar slot i and ignores an index outside the hotbar.
func (b *Bag) Select(i int) {
	if i >= 0 && i < b.Hotbar {
		b.Selected = i
	}
}

// Current is the selected slot, or the empty slot when the bag has no hotbar.
func (b *Bag) Current() Slot {
	if b.Hotbar < 1 || b.Selected < 0 || b.Selected >= len(b.Slots) {
		return Slot{}
	}
	return b.Slots[b.Selected]
}

// header returns the slot count, the hotbar size, or the selected index as the 16 bits that the
// encoding and the hash use. The fields are in range for a bag made by New and changed by this
// package's methods, and a bag edited into another shape encodes the low 16 bits.
func (b *Bag) header(i int) uint16 {
	v := [...]int{len(b.Slots), b.Hotbar, b.Selected}[i]
	return uint16(v) // #nosec G115 -- See above.
}

// headerSize is the length of the part of the encoding before the slots.
const headerSize = 3 * 2

// AppendBinary appends the encoding of the bag to b: the slot count, the hotbar size, and the
// selected index as little-endian uint16, and then for each slot its item and its count as
// little-endian uint16. The encoding is stable: specs/inventory-v1.md pins it. It never fails
// and implements encoding.BinaryAppender.
func (b *Bag) AppendBinary(dst []byte) ([]byte, error) {
	dst = binary.LittleEndian.AppendUint16(dst, b.header(0))
	dst = binary.LittleEndian.AppendUint16(dst, b.header(1))
	dst = binary.LittleEndian.AppendUint16(dst, b.header(2))
	for _, s := range b.Slots {
		dst = binary.LittleEndian.AppendUint16(dst, uint16(s.Item))
		dst = binary.LittleEndian.AppendUint16(dst, s.Count)
	}
	return dst, nil
}

// UnmarshalBinary replaces the bag with the one that data encodes, reusing the slot storage
// when it is large enough. It returns ErrBag, and leaves the bag unchanged, for data of the
// wrong length, a size that New would refuse, a selection outside the hotbar, a slot with an
// item and a count of 0, and a slot with no item and a count above 0. It implements
// encoding.BinaryUnmarshaler.
func (b *Bag) UnmarshalBinary(data []byte) error {
	if len(data) < headerSize {
		return ErrBag
	}
	n := int(binary.LittleEndian.Uint16(data))
	hotbar := int(binary.LittleEndian.Uint16(data[2:]))
	selected := int(binary.LittleEndian.Uint16(data[4:]))
	if n > MaxSlots || hotbar > n || len(data) != headerSize+4*n || selected >= max(hotbar, 1) {
		return ErrBag
	}
	for i := range n {
		item := binary.LittleEndian.Uint16(data[headerSize+4*i:])
		count := binary.LittleEndian.Uint16(data[headerSize+4*i+2:])
		if (item == 0) != (count == 0) {
			return ErrBag
		}
	}
	slots := b.Slots[:0]
	if cap(slots) < n {
		slots = make([]Slot, 0, n)
	}
	for i := range n {
		slots = append(slots, Slot{
			Item:  Item(binary.LittleEndian.Uint16(data[headerSize+4*i:])),
			Count: binary.LittleEndian.Uint16(data[headerSize+4*i+2:]),
		})
	}
	b.Slots, b.Hotbar, b.Selected = slots, hotbar, selected
	return nil
}

// Hash returns a 64-bit FNV-1a digest of the encoding of the bag, for a scene's StateHash. It
// allocates nothing.
func (b *Bag) Hash() uint64 {
	h := uint64(14695981039346656037)
	put := func(v uint16) {
		h = (h ^ uint64(v&0xff)) * 1099511628211
		h = (h ^ uint64(v>>8)) * 1099511628211
	}
	put(b.header(0))
	put(b.header(1))
	put(b.header(2))
	for _, s := range b.Slots {
		put(uint16(s.Item))
		put(s.Count)
	}
	return h
}
