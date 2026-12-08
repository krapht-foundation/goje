package toast

import (
	"math"
	"testing"
)

func texts(q *Queue) (out []string) {
	for i := range q.Len() {
		s, _ := q.At(i)
		out = append(out, s)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMessageLivesForItsLifeAndFadesOverTheLastQuarter(t *testing.T) {
	q := New(40)
	q.Add("a")
	for tick := 1; ; tick++ {
		_, alpha := q.At(0)
		// The message shows after 39 Steps and is gone after the 40th, so it was seen 40 times.
		if q.Len() == 0 {
			if tick != 41 {
				t.Fatalf("gone after %d Steps, want 40", tick-1)
			}
			break
		}
		left := 40 - (tick - 1)
		want := uint8(255)
		if left < 10 {
			want = uint8(255 * left / 10)
		}
		if alpha != want {
			t.Fatalf("tick %d: alpha %d, want %d", tick, alpha, want)
		}
		q.Step()
	}
	// The fade is monotone and ends above 0 while the message still shows.
	q.Add("b")
	prev := 256
	for q.Len() > 0 {
		_, a := q.At(0)
		if int(a) > prev || a == 0 {
			t.Fatalf("alpha %d after %d", a, prev)
		}
		prev = int(a)
		q.Step()
	}
}

func TestRepeatRestartsOnlyTheNewestAndTheOldestGoesWhenFull(t *testing.T) {
	q := New(40)
	q.Add("a")
	q.Add("a")
	if !equal(texts(q), []string{"a"}) {
		t.Fatalf("a repeated message was queued twice: %v", texts(q))
	}
	for range 30 {
		q.Step()
	}
	q.Add("a") // Restarts the timer.
	for range 30 {
		q.Step()
	}
	if q.Len() != 1 {
		t.Fatal("a repeat must restart the timer")
	}
	q.Add("b")
	q.Add("a") // Not the newest, so it is a new message.
	if !equal(texts(q), []string{"a", "b", "a"}) {
		t.Fatalf("texts = %v", texts(q))
	}
	for _, s := range []string{"1", "2", "3"} {
		q.Add(s)
	}
	if !equal(texts(q), []string{"b", "a", "1", "2", "3"}[1:]) || q.Len() != Max {
		t.Fatalf("a full queue must drop the oldest: %v", texts(q))
	}
	q.Add("4")
	if !equal(texts(q), []string{"1", "2", "3", "4"}) {
		t.Fatalf("texts = %v", texts(q))
	}
}

func TestMessagesExpireInOrderAndStepKeepsTheRest(t *testing.T) {
	q := New(10)
	q.Add("old")
	for range 4 {
		q.Step()
	}
	q.Add("new")
	for range 6 {
		q.Step()
	}
	if !equal(texts(q), []string{"new"}) {
		t.Fatalf("texts = %v", texts(q))
	}
	if s, a := q.At(0); s != "new" || a == 0 {
		t.Fatalf("At(0) = %q, %d", s, a)
	}
	q.Clear()
	if q.Len() != 0 {
		t.Fatal("Clear left messages")
	}
}

func TestOutOfRangeAndOddLives(t *testing.T) {
	q := New(8)
	q.Add("x")
	for _, i := range []int{-1, 1, 99, math.MaxInt, math.MinInt} {
		if s, a := q.At(i); s != "" || a != 0 {
			t.Fatalf("At(%d) = %q, %d", i, s, a)
		}
	}
	// A life below 1 is 1: the message shows until the first Step. A life of 3 has no fade.
	for _, life := range []int{-5, 0, 1} {
		q = New(life)
		q.Add("x")
		if _, a := q.At(0); q.Len() != 1 || a != 255 {
			t.Fatalf("life %d: len %d alpha %d", life, q.Len(), a)
		}
		q.Step()
		if q.Len() != 0 {
			t.Fatalf("life %d: still showing", life)
		}
	}
	q = New(3)
	q.Add("x")
	if _, a := q.At(0); a != 255 {
		t.Fatalf("a life of 3 has no fade: %d", a)
	}
	// The largest life must not overflow the fade arithmetic.
	q = New(math.MaxInt)
	q.Add("x")
	q.Step()
	for range 3 {
		if _, a := q.At(0); a != 255 {
			t.Fatalf("alpha %d", a)
		}
	}
	var zero Queue
	zero.Add("z")
	zero.Step()
	if zero.Len() != 0 {
		t.Fatal("the zero queue drops its messages at the first Step")
	}
}

func TestQueueDoesNotAllocate(t *testing.T) {
	q := New(40)
	var sink int
	if n := testing.AllocsPerRun(100, func() {
		q.Add("Harvested a turnip")
		q.Add("Filled the can")
		q.Step()
		for i := range q.Len() {
			_, a := q.At(i)
			sink += int(a)
		}
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
	_ = sink
}

func BenchmarkAddStepAt(b *testing.B) {
	q := New(180)
	var sink int
	b.ReportAllocs()
	for range b.N {
		q.Add("Harvested a turnip")
		q.Step()
		_, a := q.At(0)
		sink += int(a)
	}
	_ = sink
}
