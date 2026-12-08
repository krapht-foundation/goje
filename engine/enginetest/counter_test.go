package enginetest

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/gmath"
)

var (
	red  = color.NRGBA{R: 255, A: 255}
	rect = image.Rect(1, 2, 3, 4)
)

// frame draws one of each call, and a mutation changes one argument of it.
func frame(c *Counter, mutate int) {
	c.Reset()
	v := func(i int, x float32) float32 {
		if mutate == i {
			return x + 1
		}
		return x
	}
	tint := red
	if mutate == 30 {
		tint.B = 1
	}
	src := rect
	if mutate == 31 {
		src.Max.Y++
	}
	c.Clear(tint)
	c.Rect(v(1, 1), v(2, 2), v(3, 3), v(4, 4), red)
	c.Line(v(5, 1), v(6, 2), v(7, 3), v(8, 4), v(9, 5), red)
	c.Image(src, v(10, 1), v(11, 2), v(12, 3), v(13, 4))
	c.ImageTinted(rect, v(14, 1), v(15, 2), v(16, 3), v(17, 4), tint)
	m := gmath.Translate(float64(v(18, 5)), 6)
	m.XX = float64(v(19, 1))
	m.YX = float64(v(20, 0))
	c.Push(m)
	c.Layer(int(v(21, 2)))
	c.Pop()
}

func TestSameFrameSameHashAndAnyChangeIsSeen(t *testing.T) {
	var a, b Counter
	frame(&a, -1)
	frame(&b, -1)
	if a.Hash() != b.Hash() || a.Hash() == 0 || a.Calls != 5 {
		t.Fatalf("same frame: %#x %#x with %d calls", a.Hash(), b.Hash(), a.Calls)
	}
	seen := map[uint64]int{a.Hash(): -1}
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 30, 31} {
		frame(&b, m)
		if other, dup := seen[b.Hash()]; dup {
			t.Errorf("mutation %d has the hash of mutation %d", m, other)
		}
		seen[b.Hash()] = m
	}
	// Reset starts a new frame, and a recorded frame does not carry over.
	b.Reset()
	if b.Calls != 0 || b.Hash() != 0 {
		t.Fatalf("after Reset: %d calls, hash %#x", b.Calls, b.Hash())
	}
}

func TestOrderAndKindMatter(t *testing.T) {
	var a, b Counter
	a.Rect(0, 0, 1, 1, red)
	a.Clear(red)
	b.Clear(red)
	b.Rect(0, 0, 1, 1, red)
	if a.Hash() == b.Hash() {
		t.Fatal("the order of calls must change the hash")
	}
	// The same numbers as different calls must not collide, which the kind byte guarantees.
	a.Reset()
	b.Reset()
	a.Image(rect, 0, 0, 1, 1)
	b.ImageTinted(rect, 0, 0, 1, 1, color.NRGBA{})
	if a.Hash() == b.Hash() {
		t.Fatal("Image and ImageTinted collided")
	}
	// Push and Pop are not draw calls but they change the picture.
	a.Reset()
	b.Reset()
	a.Push(gmath.Scale(2, 2))
	b.Push(gmath.Scale(3, 2))
	if a.Calls != 0 || a.Hash() == b.Hash() {
		t.Fatalf("scale: calls %d, same hash %v", a.Calls, a.Hash() == b.Hash())
	}
}

func TestNegativeZeroDrawsLikeZero(t *testing.T) {
	var a, b Counter
	negative := float32(math.Copysign(0, -1))
	a.Rect(0, 0, 1, 1, red)
	b.Rect(negative, negative, 1, 1, red)
	a.Push(gmath.Translate(0, 0))
	b.Push(gmath.Translate(math.Copysign(0, -1), math.Copysign(0, -1)))
	if a.Hash() != b.Hash() {
		t.Fatal("-0 and 0 must hash the same")
	}
}

func TestCounterIsACanvasAndDoesNotAllocate(t *testing.T) {
	var c Counter
	var canvas engine.Canvas = &c
	if canvas.Alpha() != 1 {
		t.Fatalf("Alpha = %v", canvas.Alpha())
	}
	if n := testing.AllocsPerRun(100, func() { frame(&c, -1) }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkCounterFrame(b *testing.B) {
	var c Counter
	b.ReportAllocs()
	for range b.N {
		frame(&c, -1)
	}
}
