package vision

import (
	"bytes"
	"strings"
	"testing"

	"github.com/krapht-foundation/goje/engine/grid"
)

// hall is a dungeon of two rooms joined by a doorway, as rows of "#" for a wall. The left room is
// dark and the right room is lit in the story of TestLightAndMemoryGolden.
var hall = []string{
	"####################",
	"#........#.........#",
	"#........#.........#",
	"#..................#",
	"#........#.........#",
	"#........#.........#",
	"####################",
}

func hallBoard() board {
	b := board{w: len(hall[0]), h: len(hall), walls: make([]bool, len(hall)*len(hall[0]))}
	for y, row := range hall {
		for x, c := range row {
			b.walls[y*b.w+x] = c == '#'
		}
	}
	return b
}

// litRoom is the light that comes from the right room: every cell with x of 10 or more.
func litRoom(x, _ int) bool { return x >= 10 }

// walk casts from each stop with sight 12 and a torch of 3, remembers what was seen, and returns
// the map after the last stop: "@" for the player, "." for a visible cell that the torch or the
// lit room lights, "," for a visible cell that is dark, ":" for a remembered cell out of sight,
// "#" for a seen wall, and a space for a cell never seen.
func walk(t *testing.T, stops []grid.Cell) string {
	t.Helper()
	b := hallBoard()
	explored, err := NewExplored(b.w, b.h)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, stop := range stops {
		visible := map[grid.Cell]bool{}
		CastLit(stop, 12, 3, b.blocked, func(x, y int, lit bool) {
			if lit || litRoom(x, y) {
				visible[grid.Cell{X: x, Y: y}] = true
				explored.Mark(x, y)
			}
		})
		out.Reset()
		for y := range b.h {
			for x := range b.w {
				at := grid.Cell{X: x, Y: y}
				switch {
				case at == stop:
					out.WriteByte('@')
				case visible[at] && b.walls[y*b.w+x]:
					out.WriteByte('#')
				case visible[at]:
					out.WriteByte('.')
				case explored.Has(x, y) && b.walls[y*b.w+x]:
					out.WriteByte('+')
				case explored.Has(x, y):
					out.WriteByte(':')
				default:
					out.WriteByte(' ')
				}
			}
			out.WriteByte('\n')
		}
	}
	return out.String()
}

// TestLightAndMemoryGolden pins a scene: the torch lights three cells around the player in the
// dark left room, the lit right room is seen through the doorway from far away, and the cells
// seen on the way stay remembered after the player moves on.
func TestLightAndMemoryGolden(t *testing.T) {
	t.Parallel()
	got := walk(t, []grid.Cell{{X: 2, Y: 3}, {X: 5, Y: 3}, {X: 8, Y: 1}})
	const want = "" +
		"  +  +####          \n" +
		"+::::...@#          \n" +
		"+:::::...#   ::::   \n" +
		"+:::::....::::::::  \n" +
		"+:::::::.    ::::   \n" +
		"+:::::::            \n" +
		"  +  +              \n"
	if got != want {
		t.Errorf("map after the walk:\n%s\nwant:\n%s", got, want)
	}
}

func TestCastLitMatchesCastAndTheLightRadius(t *testing.T) {
	t.Parallel()
	b := hallBoard()
	origin := grid.Cell{X: 4, Y: 3}
	for _, light := range []int{-2, 0, 1, 3, 5, 12, 30} {
		var cells []grid.Cell
		var lit []bool
		CastLit(origin, 12, light, b.blocked, func(x, y int, l bool) {
			cells, lit = append(cells, grid.Cell{X: x, Y: y}), append(lit, l)
		})
		if want := cast(t, b, origin, 12); !equalCells(cells, want) {
			t.Fatalf("light %d: CastLit visited %v, Cast visited %v", light, cells, want)
		}
		for i, c := range cells {
			dx, dy := c.X-origin.X, c.Y-origin.Y
			if want := dx*dx+dy*dy <= max(light, 0)*max(light, 0); lit[i] != want {
				t.Errorf("light %d: cell %v lit = %v, want %v", light, c, lit[i], want)
			}
		}
	}
}

func equalCells(a, b []grid.Cell) bool {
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

func TestCastLitAndMarkAllocateNothing(t *testing.T) {
	b := hallBoard()
	explored, err := NewExplored(b.w, b.h)
	if err != nil {
		t.Fatal(err)
	}
	n := testing.AllocsPerRun(20, func() {
		CastLit(grid.Cell{X: 4, Y: 3}, 12, 3, b.blocked, func(x, y int, lit bool) {
			if lit {
				explored.Mark(x, y)
			}
		})
	})
	if n != 0 {
		t.Errorf("CastLit with Mark allocated %v times", n)
	}
}

func TestExploredMarkHasCountClear(t *testing.T) {
	t.Parallel()
	e, err := NewExplored(5, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []grid.Cell{{X: 0, Y: 0}, {X: 4, Y: 2}, {X: 4, Y: 2}, {X: -1, Y: 0}, {X: 5, Y: 0}, {X: 0, Y: 3}} {
		e.Mark(c.X, c.Y) // The cells off the grid are ignored, as Cast may report them.
	}
	if e.Count() != 2 || !e.Has(0, 0) || !e.Has(4, 2) || e.Has(1, 0) || e.Has(5, 0) || e.Has(-1, -1) {
		t.Errorf(
			"count %d, has (0,0) %v, (4,2) %v, (1,0) %v",
			e.Count(),
			e.Has(0, 0),
			e.Has(4, 2),
			e.Has(1, 0),
		)
	}
	e.Clear()
	if e.Count() != 0 || e.Has(0, 0) {
		t.Error("Clear left cells behind")
	}
	for _, size := range [][2]int{{0, 1}, {1, 0}, {129, 1}, {1, 129}, {-1, 5}} {
		if _, err := NewExplored(size[0], size[1]); err == nil {
			t.Errorf("NewExplored(%d, %d) succeeded", size[0], size[1])
		}
	}
}

func TestExploredMergeTakesTheFieldsCells(t *testing.T) {
	t.Parallel()
	b := hallBoard()
	field, err := NewField(b.w, b.h, 2, 4, func(x, y int) bool { return b.walls[y*b.w+x] })
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewExplored(b.w, b.h)
	if err != nil {
		t.Fatal(err)
	}
	field.Move(0, grid.Cell{X: 2, Y: 3})
	added, err := e.Merge(field)
	if err != nil || added != len(field.Cells(0)) || e.Count() != added {
		t.Fatalf(
			"first merge added %d (%v), field sees %d, set has %d",
			added,
			err,
			len(field.Cells(0)),
			e.Count(),
		)
	}
	if again, _ := e.Merge(field); again != 0 {
		t.Errorf("merging the same cells added %d", again)
	}
	field.Move(0, grid.Cell{X: 15, Y: 2})
	before := e.Count()
	added, _ = e.Merge(field)
	if e.Count() != before+added || added == 0 || !e.Has(2, 3) {
		t.Errorf(
			"second merge added %d, count %d -> %d, lost the first view: %v",
			added,
			before,
			e.Count(),
			e.Has(2, 3),
		)
	}
	small, _ := NewExplored(3, 3)
	if _, err := small.Merge(field); err == nil {
		t.Error("Merge accepted a field of another size")
	}
}

func TestExploredBinaryRoundTripAndRejections(t *testing.T) {
	t.Parallel()
	e, err := NewExplored(10, 7) // 70 cells: nine bytes, the last with two bits in use.
	if err != nil {
		t.Fatal(err)
	}
	e.Mark(0, 0)
	e.Mark(9, 6)
	e.Mark(3, 4)
	data, err := e.MarshalBinary()
	if err != nil || len(data) != 2+9 || data[0] != 9 || data[1] != 6 {
		t.Fatalf("MarshalBinary = % x, %v", data, err)
	}
	var back Explored
	if err = back.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	if again, _ := back.AppendBinary(
		nil,
	); !bytes.Equal(again, data) || back.Count() != 3 ||
		!back.Has(9, 6) {
		t.Errorf("round trip gave % x, count %d", again, back.Count())
	}
	last := len(data) - 1
	for name, bad := range map[string][]byte{
		"empty":       {},
		"one byte":    {9},
		"short":       data[:last],
		"long":        append(bytes.Clone(data), 0),
		"width 129":   {128, 0, 0},
		"spare bit":   append(bytes.Clone(data[:last]), data[last]|0x80),
		"huge width":  {255, 0, 0},
		"no payload":  {9, 6},
		"wrong count": {0, 0, 0, 0},
	} {
		if err := new(Explored).UnmarshalBinary(bad); err == nil {
			t.Errorf("%s: UnmarshalBinary accepted % x", name, bad)
		}
	}
}

// FuzzExploredUnmarshal feeds hostile bytes: whatever UnmarshalBinary accepts must encode to the
// same bytes again, and nothing may panic.
func FuzzExploredUnmarshal(f *testing.F) {
	f.Add([]byte{1, 1, 0b1010})
	f.Add([]byte{9, 6, 1, 0, 0, 0, 0, 0, 0, 0, 0x20})
	f.Add([]byte{127, 127})
	f.Fuzz(func(t *testing.T, data []byte) {
		var e Explored
		if err := e.UnmarshalBinary(data); err != nil {
			return
		}
		got, _ := e.AppendBinary(nil)
		if !bytes.Equal(got, data) {
			t.Errorf("accepted % x but wrote % x", data, got)
		}
		w, h := e.Size()
		if w < 1 || h < 1 || w > maxSide || h > maxSide || e.Count() > w*h {
			t.Errorf("size %d×%d, count %d", w, h, e.Count())
		}
	})
}

func TestExploredCellsAtMapsBinaryOffsets(t *testing.T) {
	t.Parallel()
	e, err := NewExplored(5, 3) // 15 cells: two bytes of cells after the header.
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ offset, first, count int }{
		{-1, 0, 0},
		{0, 0, 0},
		{ExploredHeader - 1, 0, 0},
		{ExploredHeader, 0, 8},
		{ExploredHeader + 1, 8, 7},
		{ExploredHeader + 2, 0, 0},
	} {
		if first, count := e.CellsAt(c.offset); first != c.first || count != c.count {
			t.Errorf("CellsAt(%d) = %d, %d, want %d, %d", c.offset, first, count, c.first, c.count)
		}
	}
	// The first byte that differs between two sets covers the cell that was marked.
	before, _ := e.MarshalBinary()
	e.Mark(2, 2) // Cell 12.
	after, _ := e.MarshalBinary()
	at := 0
	for before[at] == after[at] {
		at++
	}
	if first, count := e.CellsAt(at); 12 < first || 12 >= first+count {
		t.Fatalf("byte %d maps to cells %d+%d, which lack cell 12", at, first, count)
	}
}
