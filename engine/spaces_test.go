package engine

import (
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine/gmath"
)

func closeTo(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(a)) }

func TestEveryConversionRoundTrips(t *testing.T) {
	t.Parallel()
	camera := Camera{CenterX: 37.5, CenterY: -12, Width: 480, Height: 270, Zoom: 3}
	// 2:1 is the classic look. √3:1 is true isometric, and 1:1 looks straight down at a diamond.
	for _, projection := range []Isometric{
		{HalfTileWidth: 16, HalfTileHeight: 8},
		{HalfTileWidth: 16 * math.Sqrt(3) / 2, HalfTileHeight: 8},
		{HalfTileWidth: 12, HalfTileHeight: 12},
	} {
		for _, elevation := range []float64{0, 8, -5.5} {
			for _, g := range []gmath.Point[gmath.Ground]{{X: 0, Y: 0}, {X: 3.5, Y: 7.25}, {X: -2, Y: 40}} {
				projected := projection.ProjectPoint(g, elevation)
				if back := projection.UnprojectPoint(
					projected,
					elevation,
				); !closeTo(back.X, g.X) ||
					!closeTo(back.Y, g.Y) {
					t.Errorf("%v at %v: ground → projected → ground gave %v", g, elevation, back)
				}
				logical := camera.ToLogicalPoint(projected)
				if back := camera.ToProjectedPoint(logical); !closeTo(back.X, projected.X) ||
					!closeTo(back.Y, projected.Y) {
					t.Errorf("%v: projected → logical → projected gave %v", projected, back)
				}
				// The typed functions give what the untyped ones give.
				px, py := projection.Project(g.X, g.Y, elevation)
				lx, ly := camera.ToLogical(px, py)
				if logical.X != lx || logical.Y != ly {
					t.Errorf("typed and untyped conversions disagree: %v against (%v, %v)", logical, lx, ly)
				}
			}
		}
	}
}

func TestMatricesAgreeWithTheMethods(t *testing.T) {
	t.Parallel()
	projection := Isometric{HalfTileWidth: 16, HalfTileHeight: 8}
	camera := Camera{CenterX: 37.5, CenterY: -12, Width: 480, Height: 270, Zoom: 3}
	whole := projection.Affine().Then(camera.Affine())
	inverse, ok := whole.Inverse()
	if !ok {
		t.Fatal("the view has no inverse")
	}
	for _, g := range []gmath.Vec2{{X: 0, Y: 0}, {X: 3.5, Y: 7.25}, {X: -2, Y: 40}} {
		px, py := projection.Project(g.X, g.Y, 0)
		lx, ly := camera.ToLogical(px, py)
		got := whole.Apply(g)
		if !closeTo(got.X, lx) || !closeTo(got.Y, ly) {
			t.Errorf("the view matrix maps %v to %v, want (%v, %v)", g, got, lx, ly)
		}
		// Picking: a press at that logical point finds the same ground.
		if back := inverse.Apply(got); !closeTo(back.X, g.X) || !closeTo(back.Y, g.Y) {
			t.Errorf("the inverse view maps %v back to %v, want %v", got, back, g)
		}
	}
	// Elevation is a shift up the screen.
	lifted := projection.Affine().Then(gmath.Translate(0, -8)).Apply(gmath.Vec2{X: 2, Y: 3})
	px, py := projection.Project(2, 3, 8)
	if !closeTo(lifted.X, px) || !closeTo(lifted.Y, py) {
		t.Errorf("elevation by matrix = %v, by method = (%v, %v)", lifted, px, py)
	}
}

// A game can let the player turn the view by composing a rotation before the projection. A
// quarter turn sends the ground's +x edge to where +y was.
func TestARotatedViewComposes(t *testing.T) {
	t.Parallel()
	projection := Isometric{HalfTileWidth: 16, HalfTileHeight: 8}
	turned := gmath.Rotate(math.Pi / 2).Then(projection.Affine())
	for _, g := range []gmath.Vec2{{X: 1, Y: 0}, {X: 0, Y: 1}, {X: 4, Y: -2}} {
		want := projection.Affine().Apply(gmath.Vec2{X: -g.Y, Y: g.X})
		if got := turned.Apply(g); !closeTo(got.X, want.X) || !closeTo(got.Y, want.Y) {
			t.Errorf("turned view maps %v to %v, want %v", g, got, want)
		}
	}
	inverse, ok := turned.Inverse()
	if !ok {
		t.Fatal("the turned view has no inverse")
	}
	g := gmath.Vec2{X: 4, Y: -2}
	if back := inverse.Apply(turned.Apply(g)); !closeTo(back.X, g.X) || !closeTo(back.Y, g.Y) {
		t.Errorf("the turned view does not invert: %v", back)
	}
}
