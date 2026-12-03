package collide

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// MaxSurfaces is the largest number of surfaces in a ground.
const MaxSurfaces = 1 << 12

// maxSurfaceHeight keeps the products in a ramp's height inside 64 bits.
const maxSurfaceHeight = 1<<15 - 1

// SurfaceKind says how the height of a surface varies over its footprint.
type SurfaceKind uint8

// The kinds of surface. A ramp is named for the direction in which it rises.
const (
	// Flat has one height, Low.
	Flat SurfaceKind = iota
	// RampPosX is Low at the footprint's Min.X and High at its Max.X.
	RampPosX
	// RampNegX is Low at the footprint's Max.X and High at its Min.X.
	RampNegX
	// RampPosY is Low at the footprint's Min.Y and High at its Max.Y.
	RampPosY
	// RampNegY is Low at the footprint's Max.Y and High at its Min.Y.
	RampNegY
)

// Surface is a walkable region of the board with a height. It supports a body that
// stands on it and never blocks one on its own.
type Surface struct {
	// ID is nonzero and unique in a Ground.
	ID        uint64
	Footprint fixed.Rect
	Kind      SurfaceKind
	// Low and High are heights in whole pixels, 0 to 32,767. A flat surface has
	// High equal to Low, and a ramp has High above Low.
	Low, High int32
	// OneWay surfaces support a body only from above.
	OneWay bool
}

func (s Surface) wellFormed(width, height int) bool {
	f := s.Footprint
	if s.ID == 0 || f.Empty() || f.Min.X < 0 || f.Min.Y < 0 ||
		f.Max.X > fixed.FromInt(width) || f.Max.Y > fixed.FromInt(height) ||
		s.Low < 0 || s.High > maxSurfaceHeight {
		return false
	}
	switch s.Kind {
	case Flat:
		return s.High == s.Low
	case RampPosX, RampNegX, RampPosY, RampNegY:
		return s.High > s.Low
	}
	return false
}

// alongX reports whether the surface rises along X, and so has a slope in X.
func (s Surface) alongX() bool { return s.Kind == RampPosX || s.Kind == RampNegX }

// Downhill returns the unit direction in which a body on the surface is pulled, as
// whole steps in X and Y, and zeros for a flat surface.
func (s Surface) Downhill() (dx, dy int) {
	switch s.Kind {
	case RampPosX:
		return -1, 0
	case RampNegX:
		return 1, 0
	case RampPosY:
		return 0, -1
	case RampNegY:
		return 0, 1
	case Flat:
	}
	return 0, 0
}

// Slope returns the rise over the run of a ramp, both in pixels, given the number of
// pixels in a tile. A flat surface has slope zero.
func (s Surface) Slope(pixelsPerTile int32) fixed.Fine {
	if s.Kind == Flat {
		return 0
	}
	length := int64(s.Footprint.Size().Y)
	if s.alongX() {
		length = int64(s.Footprint.Size().X)
	}
	// rise·256 units per tile over length·pixelsPerTile, so rise/run in pixels.
	num := int64(s.High-s.Low) * 256 << fixed.FineFrac
	return fixed.Fine(roundDiv(num, length*int64(pixelsPerTile)))
}

// HeightUnder returns the height of the surface at the highest point under the
// footprint, which is the height at the footprint's high edge along a ramp's axis,
// clamped to the surface. The footprint must overlap the surface.
func (s Surface) HeightUnder(rect fixed.Rect) fixed.Fine {
	low := fixed.Fine(s.Low) << fixed.FineFrac
	f := s.Footprint
	var p, length int64
	switch s.Kind {
	case Flat:
		return low
	case RampPosX:
		p, length = int64(min(rect.Max.X, f.Max.X)-f.Min.X), int64(f.Max.X-f.Min.X)
	case RampNegX:
		p, length = int64(f.Max.X-max(rect.Min.X, f.Min.X)), int64(f.Max.X-f.Min.X)
	case RampPosY:
		p, length = int64(min(rect.Max.Y, f.Max.Y)-f.Min.Y), int64(f.Max.Y-f.Min.Y)
	case RampNegY:
		p, length = int64(f.Max.Y-max(rect.Min.Y, f.Min.Y)), int64(f.Max.Y-f.Min.Y)
	}
	p = min(max(p, 0), length)
	return low + fixed.Fine(roundDiv(int64(s.High-s.Low)*p<<fixed.FineFrac, length))
}

// roundDiv returns n/d rounded to nearest, ties away from zero, for d > 0.
func roundDiv(n, d int64) int64 {
	if n < 0 {
		return -((-n*2 + d) / (2 * d))
	}
	return (n*2 + d) / (2 * d)
}

// Ground is an immutable set of surfaces over a board. It is safe for concurrent
// reads.
type Ground struct {
	width, height int
	surfaces      []Surface // Sorted by ID.
	start         []int32   // Per tile, the offset of its items.
	items         []int32   // Indices into surfaces, by tile.
}

// NewGround builds the ground of a board of width × height tiles. Every surface must
// be well formed, inside the board, and have an ID unique in the list. It copies the
// surfaces.
func NewGround(width, height int, surfaces []Surface) (*Ground, error) {
	if width < 1 || width > MaxSide || height < 1 || height > MaxSide {
		return nil, fmt.Errorf("%w: board must be 1–%d tiles on each side", ErrInvalid, MaxSide)
	}
	if len(surfaces) > MaxSurfaces {
		return nil, fmt.Errorf(
			"%w: %d surfaces exceed the limit of %d",
			ErrInvalid,
			len(surfaces),
			MaxSurfaces,
		)
	}
	g := &Ground{width: width, height: height, surfaces: slices.Clone(surfaces)}
	slices.SortFunc(g.surfaces, func(a, b Surface) int { return cmp.Compare(a.ID, b.ID) })
	for i, s := range g.surfaces {
		if !s.wellFormed(width, height) {
			return nil, fmt.Errorf(
				"%w: surface %d is empty, outside the board, or has bad heights",
				ErrInvalid,
				s.ID,
			)
		}
		if i > 0 && g.surfaces[i-1].ID == s.ID {
			return nil, fmt.Errorf("%w: duplicate surface ID %d", ErrInvalid, s.ID)
		}
	}
	counts := make([]int32, width*height+1)
	for _, s := range g.surfaces {
		x0, y0, x1, y1 := tiles(s.Footprint)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				counts[y*width+x+1]++
			}
		}
	}
	for i := 1; i < len(counts); i++ {
		counts[i] += counts[i-1]
	}
	g.start = slices.Clone(counts)
	g.items = make([]int32, counts[len(counts)-1])
	fill := slices.Clone(counts[:len(counts)-1])
	for i, s := range g.surfaces {
		x0, y0, x1, y1 := tiles(s.Footprint)
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				g.items[fill[y*width+x]] = int32(i) // #nosec G115 -- at most MaxSurfaces.
				fill[y*width+x]++
			}
		}
	}
	return g, nil
}

// tiles returns the inclusive range of tiles that a non-empty rectangle covers.
func tiles(r fixed.Rect) (x0, y0, x1, y1 int) {
	return int(r.Min.X) >> fixed.Frac, int(r.Min.Y) >> fixed.Frac,
		int(r.Max.X-1) >> fixed.Frac, int(r.Max.Y-1) >> fixed.Frac
}

// Surface returns the surface with the given ID.
func (g *Ground) Surface(id uint64) (Surface, bool) {
	if g == nil {
		return Surface{}, false
	}
	i, ok := slices.BinarySearchFunc(g.surfaces, id, func(s Surface, id uint64) int {
		return cmp.Compare(s.ID, id)
	})
	if !ok {
		return Surface{}, false
	}
	return g.surfaces[i], true
}

// each calls fn once for every surface whose footprint overlaps the rectangle.
func (g *Ground) each(rect fixed.Rect, fn func(*Surface)) {
	if g == nil || rect.Empty() {
		return
	}
	x0, y0, x1, y1 := tiles(rect)
	x0, y0, x1, y1 = max(x0, 0), max(y0, 0), min(x1, g.width-1), min(y1, g.height-1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for _, i := range g.items[g.start[y*g.width+x]:g.start[y*g.width+x+1]] {
				s := &g.surfaces[i]
				if !s.Footprint.Overlaps(rect) {
					continue
				}
				// A surface is reported from the first tile that its footprint shares with
				// the rectangle.
				sx, sy, _, _ := tiles(s.Footprint)
				if x == max(sx, x0) && y == max(sy, y0) {
					fn(s)
				}
			}
		}
	}
}

// Support is a surface that holds a body up.
type Support struct {
	// ID is the surface's ID, and Height its height under the footprint.
	ID     uint64
	Height fixed.Fine
	OneWay bool
}

// Support returns the surface with the greatest height under the footprint that is at
// most atMost, the lowest ID on a tie. With skipOneWay, one-way surfaces are not
// considered.
func (g *Ground) Support(rect fixed.Rect, atMost fixed.Fine, skipOneWay bool) (Support, bool) {
	var best Support
	var found bool
	g.each(rect, func(s *Surface) {
		if s.OneWay && skipOneWay {
			return
		}
		h := s.HeightUnder(rect)
		if h > atMost || (found && (h < best.Height || (h == best.Height && s.ID > best.ID))) {
			return
		}
		best, found = Support{ID: s.ID, Height: h, OneWay: s.OneWay}, true
	})
	return best, found
}

// Size returns the width and height of the board in tiles.
func (g *Ground) Size() (width, height int) { return g.width, g.height }
