package ring_test

import (
	"slices"
	"testing"

	"github.com/krapht-foundation/goje/engine/ring"
)

// contents returns the values from the oldest to the newest, read through At.
func contents[T any](r *ring.Ring[T]) []T {
	out := make([]T, 0, r.Len())
	for i := range r.Len() {
		out = append(out, r.At(i))
	}
	return out
}

func mustPanic(t *testing.T, name string, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic", name)
		}
	}()
	f()
}

func TestWrapAround(t *testing.T) {
	r := ring.New[int](3)
	for v := 1; v <= 3; v++ {
		r.Push(v)
	}
	if got := contents(r); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("full ring = %v", got)
	}
	r.Push(4)
	r.Push(5)
	if got := contents(r); !slices.Equal(got, []int{3, 4, 5}) {
		t.Fatalf("after wrap = %v, want [3 4 5]", got)
	}
	if r.Len() != 3 || r.Cap() != 3 {
		t.Fatalf("Len, Cap = %d, %d", r.Len(), r.Cap())
	}
	if v, ok := r.Oldest(); !ok || v != 3 {
		t.Fatalf("Oldest = %d, %v", v, ok)
	}
	if v, ok := r.Newest(); !ok || v != 5 {
		t.Fatalf("Newest = %d, %v", v, ok)
	}
	if r.Back(0) != 5 || r.Back(2) != 3 {
		t.Fatalf("Back(0), Back(2) = %d, %d", r.Back(0), r.Back(2))
	}
}

func TestPartialFill(t *testing.T) {
	r := ring.New[int](4)
	if _, ok := r.Oldest(); ok {
		t.Fatal("Oldest on an empty ring reported a value")
	}
	if _, ok := r.Newest(); ok {
		t.Fatal("Newest on an empty ring reported a value")
	}
	r.Push(7)
	r.Push(8)
	if got := contents(r); !slices.Equal(got, []int{7, 8}) || r.Len() != 2 {
		t.Fatalf("contents = %v, Len = %d", got, r.Len())
	}
}

func TestCapacityOne(t *testing.T) {
	r := ring.New[string](1)
	r.Push("a")
	r.Push("b")
	if r.Len() != 1 || r.At(0) != "b" || r.Back(0) != "b" {
		t.Fatalf("Len = %d, At(0) = %q", r.Len(), r.At(0))
	}
	if v, _ := r.Oldest(); v != "b" {
		t.Fatalf("Oldest = %q", v)
	}
}

func TestZeroCapacityDropsEverything(t *testing.T) {
	zero := new(ring.Ring[int])
	for name, r := range map[string]*ring.Ring[int]{"zero value": zero, "New(0)": ring.New[int](0)} {
		r.Push(1)
		if r.Len() != 0 || r.Cap() != 0 {
			t.Errorf("%s: Len, Cap = %d, %d", name, r.Len(), r.Cap())
		}
		if _, ok := r.Newest(); ok {
			t.Errorf("%s: Newest reported a value", name)
		}
		for range r.All() {
			t.Errorf("%s: All yielded", name)
		}
		r.Reset()
		mustPanic(t, name+" At(0)", func() { r.At(0) })
	}
}

func TestNegativeCapacityPanics(t *testing.T) {
	mustPanic(t, "New(-1)", func() { ring.New[int](-1) })
}

func TestIndexOutOfRangePanics(t *testing.T) {
	r := ring.New[int](3)
	r.Push(1)
	r.Push(2)
	mustPanic(t, "At(-1)", func() { r.At(-1) })
	mustPanic(t, "At(Len)", func() { r.At(2) })
	mustPanic(t, "Back(-1)", func() { r.Back(-1) })
	mustPanic(t, "Back(Len)", func() { r.Back(2) })
	mustPanic(t, "Ref(-1)", func() { r.Ref(-1) })
	// The slot at Len exists in storage but is not a value of the ring.
	mustPanic(t, "At between Len and Cap", func() { r.At(2) })
}

func TestResetKeepsCapacityAndRestartsOrder(t *testing.T) {
	r := ring.New[int](3)
	for v := range 5 {
		r.Push(v)
	}
	r.Reset()
	if r.Len() != 0 || r.Cap() != 3 {
		t.Fatalf("after Reset Len, Cap = %d, %d", r.Len(), r.Cap())
	}
	r.Push(9)
	r.Push(10)
	if got := contents(r); !slices.Equal(got, []int{9, 10}) {
		t.Fatalf("after Reset and two pushes = %v", got)
	}
}

func TestRefChangesInPlace(t *testing.T) {
	r := ring.New[int](2)
	r.Push(1)
	r.Push(2)
	r.Push(3)
	*r.Ref(0) = 20
	if got := contents(r); !slices.Equal(got, []int{20, 3}) {
		t.Fatalf("contents = %v, want [20 3]", got)
	}
}

func TestIterationOrder(t *testing.T) {
	r := ring.New[int](3)
	for v := 1; v <= 5; v++ {
		r.Push(v)
	}
	var idx, vals []int
	for i, v := range r.All() {
		idx = append(idx, i)
		vals = append(vals, v)
	}
	if !slices.Equal(idx, []int{0, 1, 2}) || !slices.Equal(vals, []int{3, 4, 5}) {
		t.Fatalf("All = %v %v", idx, vals)
	}
	idx, vals = nil, nil
	for i, v := range r.Backward() {
		idx = append(idx, i)
		vals = append(vals, v)
		if v != r.Back(i) {
			t.Fatalf("Backward yielded %d at %d, Back says %d", v, i, r.Back(i))
		}
	}
	if !slices.Equal(idx, []int{0, 1, 2}) || !slices.Equal(vals, []int{5, 4, 3}) {
		t.Fatalf("Backward = %v %v", idx, vals)
	}
}

func TestIterationStopsEarly(t *testing.T) {
	r := ring.New[int](4)
	for v := range 6 {
		r.Push(v)
	}
	n := 0
	for range r.All() {
		n++
		break
	}
	for range r.Backward() {
		n++
		break
	}
	if n != 2 {
		t.Fatalf("break did not stop the iterators: %d", n)
	}
}

// TestNoAllocationAfterNew pins the contract that a ring allocates only in New,
// including for iteration.
func TestNoAllocationAfterNew(t *testing.T) {
	r := ring.New[[2]int32](8)
	sum := 0
	got := testing.AllocsPerRun(100, func() {
		for i := range 20 {
			r.Push([2]int32{int32(i), 1})
		}
		v, _ := r.Newest()
		w, _ := r.Oldest()
		sum += int(v[0] + w[0] + r.At(1)[0] + r.Back(1)[0] + r.Ref(2)[0])
		for _, p := range r.All() {
			sum += int(p[0])
		}
		for _, p := range r.Backward() {
			sum += int(p[0])
		}
		r.Reset()
	})
	if got != 0 {
		t.Fatalf("allocations = %v, want 0 (sum %d)", got, sum)
	}
}

// model is the obvious slice implementation that the ring must match.
type model struct {
	cap  int
	vals []int
}

func (m *model) push(v int) {
	if m.cap == 0 {
		return
	}
	if len(m.vals) == m.cap {
		m.vals = m.vals[1:]
	}
	m.vals = append(m.vals, v)
}

// FuzzAgainstSliceModel drives a ring and a slice with the same operations: a byte below 16 resets,
// any
// other byte pushes itself.
func FuzzAgainstSliceModel(f *testing.F) {
	f.Add(uint8(3), []byte{20, 21, 22, 23, 24})
	f.Add(uint8(1), []byte{20, 21, 3, 22})
	f.Add(uint8(0), []byte{20})
	f.Add(uint8(5), []byte{20, 21, 22, 23, 24, 25, 26, 2, 30})
	f.Fuzz(func(t *testing.T, capacity uint8, ops []byte) {
		r := ring.New[int](int(capacity))
		m := &model{cap: int(capacity)}
		for _, op := range ops {
			if op < 16 {
				r.Reset()
				m.vals = nil
			} else {
				r.Push(int(op))
				m.push(int(op))
			}
			if got := contents(r); !slices.Equal(got, m.vals) && (len(got) != 0 || len(m.vals) != 0) {
				t.Fatalf("ring %v, model %v", got, m.vals)
			}
			var back []int
			for _, v := range r.Backward() {
				back = append(back, v)
			}
			want := slices.Clone(m.vals)
			slices.Reverse(want)
			if !slices.Equal(back, want) && (len(back) != 0 || len(want) != 0) {
				t.Fatalf("Backward %v, want %v", back, want)
			}
			if r.Len() != len(m.vals) || r.Cap() != m.cap {
				t.Fatalf("Len, Cap = %d, %d; model %d, %d", r.Len(), r.Cap(), len(m.vals), m.cap)
			}
			if v, ok := r.Newest(); ok != (len(m.vals) > 0) || ok && v != m.vals[len(m.vals)-1] {
				t.Fatalf("Newest = %d, %v", v, ok)
			}
			if v, ok := r.Oldest(); ok != (len(m.vals) > 0) || ok && v != m.vals[0] {
				t.Fatalf("Oldest = %d, %v", v, ok)
			}
		}
	})
}

func BenchmarkPush(b *testing.B) {
	r := ring.New[[2]int32](900)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		r.Push([2]int32{int32(i), 1})
	}
}

func BenchmarkBackward(b *testing.B) {
	r := ring.New[[2]int32](900)
	for i := range 900 {
		r.Push([2]int32{int32(i), 1})
	}
	b.ReportAllocs()
	sum := int32(0)
	for b.Loop() {
		for _, p := range r.Backward() {
			sum += p[0]
		}
	}
	_ = sum
}
