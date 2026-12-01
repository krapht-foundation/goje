package fixed

// Size returns the width and height. An empty rectangle has a nonpositive size on at least
// one axis, which Size reports as it is.
func (r Rect) Size() Vec2 { return r.Max.Sub(r.Min) }

// Center returns the middle of the rectangle, rounded down to the unit.
func (r Rect) Center() Vec2 {
	return Vec2{
		X: Num((int64(r.Min.X) + int64(r.Max.X)) >> 1), // #nosec G115 -- the mean of two Nums is a Num.
		Y: Num((int64(r.Min.Y) + int64(r.Max.Y)) >> 1), // #nosec G115 -- the mean of two Nums is a Num.
	}
}

// Contains reports whether the point is in the half-open rectangle, so a point on the Min
// edges is inside and a point on the Max edges is outside. An empty rectangle contains
// nothing.
func (r Rect) Contains(p Vec2) bool {
	return p.X >= r.Min.X && p.X < r.Max.X && p.Y >= r.Min.Y && p.Y < r.Max.Y
}

// Union returns the smallest rectangle that holds both. An empty rectangle adds nothing, so
// the union with one is the other.
func (r Rect) Union(s Rect) Rect {
	switch {
	case r.Empty():
		return s
	case s.Empty():
		return r
	}
	return Rect{
		Min: Vec2{min(r.Min.X, s.Min.X), min(r.Min.Y, s.Min.Y)},
		Max: Vec2{max(r.Max.X, s.Max.X), max(r.Max.Y, s.Max.Y)},
	}
}

// Intersect returns the rectangle that both share. Rectangles that do not overlap give the
// zero Rect, which is empty.
func (r Rect) Intersect(s Rect) Rect {
	if !r.Overlaps(s) {
		return Rect{}
	}
	return Rect{
		Min: Vec2{max(r.Min.X, s.Min.X), max(r.Min.Y, s.Min.Y)},
		Max: Vec2{min(r.Max.X, s.Max.X), min(r.Max.Y, s.Max.Y)},
	}
}

// Expand returns r grown by n on every side, or shrunk for a negative n. A rectangle that
// shrinks past nothing is empty. It saturates on overflow.
func (r Rect) Expand(n Num) Rect {
	d := Vec2{n, n}
	return Rect{Min: r.Min.Sub(d), Max: r.Max.Add(d)}
}
