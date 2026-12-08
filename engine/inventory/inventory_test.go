package inventory

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/rng"
)

func mustBag(tb testing.TB, slots, hotbar int) *Bag {
	tb.Helper()
	b, err := New(slots, hotbar)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func TestNewChecksSizes(t *testing.T) {
	for _, a := range [][2]int{{-1, 0}, {MaxSlots + 1, 0}, {4, -1}, {4, 5}} {
		if _, err := New(a[0], a[1]); !errors.Is(err, ErrBag) {
			t.Errorf("New(%d, %d) err = %v, want ErrBag", a[0], a[1], err)
		}
	}
	for _, a := range [][2]int{{0, 0}, {MaxSlots, MaxSlots}, {4, 0}, {4, 4}} {
		if _, err := New(a[0], a[1]); err != nil {
			t.Errorf("New(%d, %d): %v", a[0], a[1], err)
		}
	}
}

func TestAddStacksAndOverflow(t *testing.T) {
	b := mustBag(t, 12, 9)
	b.Slots[0] = Slot{Item: 1, Count: 1} // A hoe on the hotbar.
	if left := b.Add(7, 35, 10, 9); left != 5 {
		t.Fatalf("left = %d, want 5: only slots 9..11 are open", left)
	}
	if b.Slots[0].Item != 1 || b.Slots[9].Count != 10 || b.Slots[11].Count != 10 ||
		b.Slots[1].Item != None {
		t.Fatalf("the hotbar must stay untouched: %+v", b.Slots)
	}
	if left := b.Add(7, 3, 10, 9); left != 3 {
		t.Fatalf("a full bag took more: left = %d", left)
	}
	// A partly full stack is filled before an empty slot is used, even when it is later.
	b = mustBag(t, 4, 0)
	b.Slots[3] = Slot{Item: 5, Count: 8}
	if left := b.Add(
		5,
		4,
		10,
		0,
	); left != 0 || b.Slots[3].Count != 10 ||
		b.Slots[0] != (Slot{Item: 5, Count: 2}) {
		t.Fatalf("stacks: left %d, %+v", left, b.Slots)
	}
}

func TestAddRefusesWhatCannotBeStored(t *testing.T) {
	b := mustBag(t, 3, 3)
	for name, c := range map[string]struct {
		item                 Item
		n, stack, from, left int
	}{
		"the empty item":    {None, 5, 10, 0, 5},
		"zero items":        {1, 0, 10, 0, 0},
		"negative items":    {1, -3, 10, 0, 0},
		"from past the end": {1, 5, 10, 3, 5},
		"from far past":     {1, 5, 10, math.MaxInt, 5},
	} {
		if left := b.Add(
			c.item,
			c.n,
			c.stack,
			c.from,
		); left != c.left ||
			!slices.Equal(b.Slots, make([]Slot, 3)) {
			t.Errorf("%s: left %d, slots %+v", name, left, b.Slots)
		}
	}
	// A negative from means 0, and a stack below 1 means 1.
	if left := b.Add(
		2,
		2,
		0,
		-5,
	); left != 0 || b.Slots[0] != (Slot{2, 1}) ||
		b.Slots[1] != (Slot{2, 1}) {
		t.Fatalf("stack 0: left %d, %+v", left, b.Slots)
	}
	// A stack beyond MaxStack must not wrap the 16-bit count.
	b = mustBag(t, 2, 0)
	if left := b.Add(
		3,
		200000,
		math.MaxInt,
		0,
	); left != 200000-2*MaxStack ||
		b.Slots[0] != (Slot{3, MaxStack}) {
		t.Fatalf("big stack: left %d, %+v", left, b.Slots)
	}
	if left := b.Add(
		3,
		math.MaxInt,
		MaxStack,
		0,
	); left != math.MaxInt ||
		b.Count(3) != 2*MaxStack {
		t.Fatalf("huge add to a full bag: left %d, count %d", left, b.Count(3))
	}
}

func TestTakeIsAllOrNothingFromTheEnd(t *testing.T) {
	b := mustBag(t, 4, 2)
	b.Add(3, 6, 5, 0)
	if b.Take(3, 7) || b.Take(3, -1) || b.Count(3) != 6 {
		t.Fatal("a Take that cannot be met must change nothing")
	}
	if !b.Take(3, 0) || b.Count(3) != 6 {
		t.Fatal("Take 0 must succeed and change nothing")
	}
	if !b.Take(3, 1) || b.Slots[1] != (Slot{}) || b.Slots[0] != (Slot{3, 5}) {
		t.Fatalf("Take drains the last slot first and clears an emptied slot: %+v", b.Slots)
	}
	if !b.Take(3, 2) || b.Slots[0] != (Slot{3, 3}) || b.Count(3) != 3 {
		t.Fatalf("Take across slots: %+v", b.Slots)
	}
	if b.Take(None, 1) || b.Count(None) != 0 {
		t.Fatal("the empty item is never held")
	}
	b.Slots[3] = Slot{Item: None, Count: 9} // A bag edited by hand: None still counts as nothing.
	if b.Count(None) != 0 {
		t.Fatal("Count(None) must be 0")
	}
}

func TestSelection(t *testing.T) {
	b := mustBag(t, 12, 9)
	b.Cycle(-1)
	if b.Selected != 8 {
		t.Fatalf("cycle back wrapped to %d", b.Selected)
	}
	b.Cycle(10)
	if b.Selected != 0 {
		t.Fatalf("cycle forward wrapped to %d", b.Selected)
	}
	for _, d := range []int{math.MaxInt, math.MinInt, math.MaxInt - 3, math.MinInt + 5} {
		b.Cycle(d)
		if b.Selected < 0 || b.Selected >= 9 {
			t.Fatalf("Cycle(%d) left the hotbar: %d", d, b.Selected)
		}
	}
	b.Select(5)
	for _, i := range []int{-1, 9, 11, math.MaxInt} {
		b.Select(i)
		if b.Selected != 5 {
			t.Fatalf("Select(%d) moved the selection to %d", i, b.Selected)
		}
	}
	b.Slots[5] = Slot{4, 2}
	if b.Current() != (Slot{4, 2}) {
		t.Fatalf("current = %+v", b.Current())
	}
	none := mustBag(t, 3, 0)
	none.Cycle(2)
	none.Select(0)
	if none.Selected != 0 || none.Current() != (Slot{}) {
		t.Fatalf("a bag with no hotbar: %+v", none)
	}
	if (&Bag{}).Current() != (Slot{}) {
		t.Fatal("the zero bag has no current slot")
	}
}

// TestRandomOperationsKeepTheInvariants runs seeded random operations and checks what a game
// relies on after each: items are conserved, no slot is over its stack limit or half empty,
// slots before from are untouched, and a Take is all or nothing. The result is hashed and
// pinned, so that the bag gives the same bits natively, as WebAssembly, and on linux/amd64.
func TestRandomOperationsKeepTheInvariants(t *testing.T) {
	const want = 0x90e895b1ef755d63
	r := rng.New(4242)
	b := mustBag(t, 16, 5)
	stacks := [...]int{0, 1, 1, 7, 20, 99}
	digest := uint64(14695981039346656037)
	for step := range 20000 {
		item := Item(r.IntN(6)) // Includes None.
		n := r.IntN(60) - 5
		before := b.Count(item)
		prefix := slices.Clone(b.Slots)
		switch r.IntN(4) {
		case 0, 1:
			stack, from := stacks[r.IntN(len(stacks))], r.IntN(20)-2
			left := b.Add(item, n, stack, from)
			if item == None || n <= 0 {
				if left != max(n, 0) || b.Count(item) != before {
					t.Fatalf("step %d: refused add changed the bag", step)
				}
			} else if b.Count(item) != before+n-left || left < 0 || left > n {
				t.Fatalf(
					"step %d: add %d of %d left %d changed count %d -> %d",
					step,
					n,
					item,
					left,
					before,
					b.Count(item),
				)
			}
			for i := 0; i < min(max(from, 0), len(prefix)); i++ {
				if b.Slots[i] != prefix[i] {
					t.Fatalf("step %d: slot %d before from %d changed", step, i, from)
				}
			}
			if left > 0 && item != None {
				// Something did not fit, so no slot from there on may be able to take more.
				limit := min(max(stack, 1), MaxStack)
				for _, sl := range b.Slots[min(max(from, 0), len(b.Slots)):] {
					if sl.Item == None || sl.Item == item && int(sl.Count) < limit {
						t.Fatalf("step %d: %d left over but slot %+v has room", step, left, sl)
					}
				}
			}
		case 2:
			ok := b.Take(item, n)
			if ok != (n >= 0 && item != None && before >= n || n == 0) {
				t.Fatalf("step %d: Take(%d, %d) = %v with %d held", step, item, n, ok, before)
			}
			if ok && item != None && b.Count(item) != before-n {
				t.Fatalf("step %d: Take count", step)
			}
			if !ok && !slices.Equal(prefix, b.Slots) {
				t.Fatalf("step %d: a failed Take changed the bag", step)
			}
		case 3:
			b.Cycle(n)
			b.Select(r.IntN(8))
		}
		for i, s := range b.Slots {
			if (s.Item == None) != (s.Count == 0) {
				t.Fatalf("step %d: slot %d is %+v", step, i, s)
			}
		}
		if b.Selected < 0 || b.Selected >= b.Hotbar {
			t.Fatalf("step %d: selected %d", step, b.Selected)
		}
		digest = (digest ^ b.Hash()) * 1099511628211
	}
	if digest != want {
		t.Fatalf("golden hash = %#x, want %#x", digest, uint64(want))
	}
}

func TestEncodingIsStableAndChecked(t *testing.T) {
	b := mustBag(t, 3, 2)
	b.Add(7, 300, 255, 0)
	b.Select(1)
	got, err := b.AppendBinary([]byte{0xAA})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0xAA,
		3, 0, 2, 0, 1, 0, // Three slots, a hotbar of 2, slot 1 selected.
		7, 0, 255, 0, // Item 7, count 255.
		7, 0, 45, 0, // Item 7, count 45.
		0, 0, 0, 0, // An empty slot.
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("encoding = % x, want % x", got, want)
	}
	var back Bag
	if err := back.UnmarshalBinary(got[1:]); err != nil || !slices.Equal(back.Slots, b.Slots) ||
		back.Hotbar != 2 || back.Selected != 1 || back.Hash() != b.Hash() {
		t.Fatalf("round trip: %+v, %v", back, err)
	}

	good := got[1:]
	with := func(edit func(d []byte)) []byte {
		d := bytes.Clone(good)
		edit(d)
		return d
	}
	for name, data := range map[string][]byte{
		"empty": nil, "short header": good[:5], "short slots": good[:len(good)-1], "long": append(bytes.Clone(good), 0),
		"too many slots":            append([]byte{0x01, 0x04, 0, 0, 0, 0}, make([]byte, 4*1025)...),
		"hotbar past the bag":       with(func(d []byte) { d[2] = 4 }),
		"selection past the hotbar": with(func(d []byte) { d[4] = 2 }),
		"item with no count":        with(func(d []byte) { d[8], d[9] = 0, 0 }),
		"count with no item":        with(func(d []byte) { d[16] = 1 }),
	} {
		keep := &Bag{Slots: slices.Clone(b.Slots), Hotbar: 2, Selected: 1}
		if err := keep.UnmarshalBinary(
			data,
		); !errors.Is(err, ErrBag) || !slices.Equal(keep.Slots, b.Slots) ||
			keep.Selected != 1 {
			t.Errorf("%s: err = %v, bag %+v", name, err, keep)
		}
	}
	// A bag with no hotbar selects slot 0 and nothing else, and the largest bag decodes.
	for _, size := range []int{0, MaxSlots} {
		big := mustBag(t, size, 0)
		enc, _ := big.AppendBinary(nil)
		var again Bag
		if err := again.UnmarshalBinary(enc); err != nil || len(again.Slots) != size {
			t.Fatalf("size %d: %v", size, err)
		}
	}
	if err := (&Bag{}).UnmarshalBinary([]byte{0, 0, 0, 0, 1, 0}); !errors.Is(err, ErrBag) {
		t.Fatalf("a selection in a bag with no hotbar: %v", err)
	}
	// Unmarshaling into a bag with room reuses its slots.
	roomy := &Bag{Slots: make([]Slot, 0, 8)}
	if n := testing.AllocsPerRun(20, func() { _ = roomy.UnmarshalBinary(good) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func TestHotPathsDoNotAllocate(t *testing.T) {
	b := mustBag(t, 24, 9)
	buf := make([]byte, 0, 128)
	var sink uint64
	if n := testing.AllocsPerRun(100, func() {
		b.Add(3, 15, 10, 9)
		b.Take(3, 12)
		b.Cycle(1)
		sink += uint64(b.Count(3)) + b.Hash() + uint64(b.Current().Count)
		buf, _ = b.AppendBinary(buf[:0])
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
	_ = sink
}

func BenchmarkAddTake(b *testing.B) {
	bag := mustBag(b, 36, 9)
	b.ReportAllocs()
	for range b.N {
		bag.Add(3, 25, 10, 9)
		bag.Take(3, 25)
	}
}

func BenchmarkHash(b *testing.B) {
	bag := mustBag(b, 36, 9)
	bag.Add(3, 100, 10, 0)
	var sink uint64
	b.ReportAllocs()
	for range b.N {
		sink += bag.Hash()
	}
	_ = sink
}
