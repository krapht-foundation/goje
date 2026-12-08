package ring_test

import (
	"fmt"

	"github.com/krapht-foundation/goje/engine/ring"
	"github.com/krapht-foundation/goje/engine/statefields"
)

func Example() {
	trail := ring.New[int](3)
	for v := 1; v <= 5; v++ {
		trail.Push(v) // 1 and 2 are dropped.
	}
	for age, v := range trail.Backward() {
		fmt.Println(age, v)
	}
	// Output:
	// 0 5
	// 1 4
	// 2 3
}

func ExampleRing_All() {
	r := ring.New[string](2)
	r.Push("a")
	r.Push("b")
	r.Push("c")
	for i, s := range r.All() {
		fmt.Println(i, s)
	}
	// Output:
	// 0 b
	// 1 c
}

func ExampleRing_Newest() {
	r := ring.New[int](2)
	_, ok := r.Newest()
	fmt.Println(ok)
	r.Push(4)
	v, ok := r.Newest()
	fmt.Println(v, ok)
	// Output:
	// false
	// 4 true
}

// Sim keeps the recent positions of a bob.
type Sim struct {
	Trail *ring.Ring[int32]
}

// Fields describes the trail from the oldest value to the newest, which is the
// order that matters, and not the storage offset, which is not state.
func (s *Sim) Fields(v *statefields.Visitor) {
	n := statefields.Len(v, "trail", s.Trail.Len(), s.Trail.Cap())
	if s.Trail.Len() != n { // Only a reader changes the length.
		s.Trail.Reset()
		for range n {
			s.Trail.Push(0)
		}
	}
	for i := range n {
		statefields.Int(v, "trail", s.Trail.Ref(i))
	}
}

func Example_statefields() {
	a := &Sim{Trail: ring.New[int32](3)}
	for v := range int32(5) {
		a.Trail.Push(v) // The ring wrapped: it holds 2, 3, 4 from storage offset 2.
	}
	data, _ := statefields.Snapshot(a, 1)

	b := &Sim{Trail: ring.New[int32](3)}
	for _, v := range []int32{2, 3, 4} {
		b.Trail.Push(v) // The same values, stored from offset 0.
	}
	fmt.Println(statefields.Hash(a) == statefields.Hash(b))

	c := &Sim{Trail: ring.New[int32](3)}
	err := statefields.Restore(c, data, 1)
	fmt.Println(err, c.Trail.At(0), c.Trail.At(1), c.Trail.At(2))
	// Output:
	// true
	// <nil> 2 3 4
}
