package driver

import (
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/effects"
	"github.com/krapht-foundation/goje/engine/gmath"
)

// corners returns the four distinct vertex positions of the first quad in a vertex stream, in
// the order a, b, c, d of Rect and Image.
func corners(tb testing.TB, vertices []byte) [4][2]float32 {
	tb.Helper()
	if len(vertices) < 6*VertexStride {
		tb.Fatalf("only %d vertex bytes", len(vertices))
	}
	at := func(i int) [2]float32 {
		return [2]float32{
			math.Float32frombits(binary.LittleEndian.Uint32(vertices[i*VertexStride:])),
			math.Float32frombits(binary.LittleEndian.Uint32(vertices[i*VertexStride+4:])),
		}
	}
	// A quad is a b c a c d.
	return [4][2]float32{at(0), at(1), at(2), at(5)}
}

func near(a, b [2]float32) bool {
	return math.Abs(float64(a[0]-b[0])) < 1e-4 && math.Abs(float64(a[1]-b[1])) < 1e-4
}

func wantCorners(t *testing.T, got, want [4][2]float32) {
	t.Helper()
	for i := range got {
		if !near(got[i], want[i]) {
			t.Errorf("corner %d = %v, want %v (all %v)", i, got[i], want[i], got)
			return
		}
	}
}

func TestPushTurnsAndMovesARect(t *testing.T) {
	var f Frame
	// The group's origin goes to (100, 50), and its +x axis points down the screen.
	f.Push(gmath.Rotate(math.Pi / 2).Then(gmath.Translate(100, 50)))
	f.Rect(0, 0, 10, 4, color.NRGBA{A: 255})
	wantCorners(t, corners(t, f.Vertices), [4][2]float32{{100, 50}, {100, 60}, {96, 60}, {96, 50}})
}

func TestGroupsComposeInnerFirstAndPopRestores(t *testing.T) {
	var f Frame
	tint := color.NRGBA{A: 255}
	f.Push(gmath.Translate(10, 0))
	f.Push(gmath.Scale(2, 2))
	f.Rect(1, 1, 1, 1, tint) // Scaled to (2, 2)-(4, 4), then moved to x 12-14.
	f.Pop()
	f.Rect(1, 1, 1, 1, tint) // Only the move.
	f.Pop()
	f.Rect(1, 1, 1, 1, tint) // Neither.
	stride := 6 * VertexStride
	wantCorners(t, corners(t, f.Vertices[:stride]), [4][2]float32{{12, 2}, {14, 2}, {14, 4}, {12, 4}})
	wantCorners(t, corners(t, f.Vertices[stride:]), [4][2]float32{{11, 1}, {12, 1}, {12, 2}, {11, 2}})
	wantCorners(t, corners(t, f.Vertices[2*stride:]), [4][2]float32{{1, 1}, {2, 1}, {2, 2}, {1, 2}})
}

func TestLineWidthFollowsTheTransform(t *testing.T) {
	var f Frame
	f.Push(gmath.Scale(1, 3))
	f.Line(0, 0, 10, 0, 2, color.NRGBA{A: 255})
	// A 2-wide stroke along x becomes 6 wide once y is scaled by three.
	c := corners(t, f.Vertices)
	if got := math.Hypot(float64(c[0][0]-c[3][0]), float64(c[0][1]-c[3][1])); math.Abs(got-6) > 1e-4 {
		t.Errorf("the stroke is %v wide, want 6", got)
	}
}

func TestAFlipMirrorsTheImageAndKeepsItsTexels(t *testing.T) {
	f := Frame{imageSize: image.Pt(16, 8)}
	f.Push(gmath.Scale(-1, 1))
	f.Image(image.Rect(4, 2, 12, 6), 7, 9, 16, 12)
	c := corners(t, f.Vertices)
	wantCorners(t, c, [4][2]float32{{-7, 9}, {-23, 9}, {-23, 21}, {-7, 21}})
	// The first vertex still samples the upper-left texel, so the picture reads right to left.
	u := math.Float32frombits(binary.LittleEndian.Uint32(f.Vertices[8:]))
	if u < 0.25 || u > 0.26 {
		t.Errorf("u of the first vertex = %v, want just inside the left edge of the source", u)
	}
}

func TestUnusablePushesAreIgnoredButTheirPopsCount(t *testing.T) {
	var f Frame
	tint := color.NRGBA{A: 255}
	f.Push(gmath.Translate(5, 0))
	f.Push(gmath.Affine{XX: math.NaN(), YY: 1})
	f.Push(gmath.Affine{XX: 1, YY: 1, X0: math.Inf(1)})
	f.Rect(0, 0, 1, 1, tint)
	f.Pop() // Ends the infinity's group.
	f.Pop() // Ends the NaN's group.
	f.Rect(0, 0, 1, 1, tint)
	f.Pop() // Ends the real group.
	f.Rect(0, 0, 1, 1, tint)
	f.Pop() // Nothing is open.
	f.Rect(0, 0, 1, 1, tint)
	s := 6 * VertexStride
	for i, x := range []float32{5, 5, 0, 0} {
		if got := corners(t, f.Vertices[i*s:])[0][0]; got != x {
			t.Errorf("rect %d starts at x = %v, want %v", i, got, x)
		}
	}
}

func TestGroupsNestToADepthOfSixtyFour(t *testing.T) {
	var f Frame
	for range maxDepth + 6 {
		f.Push(gmath.Translate(1, 0))
	}
	f.Rect(0, 0, 1, 1, color.NRGBA{A: 255})
	if got := corners(t, f.Vertices)[0][0]; got != maxDepth {
		t.Errorf(
			"a rect inside %d groups is at x = %v, want the %d that fit",
			maxDepth+6,
			got,
			maxDepth,
		)
	}
	for range maxDepth + 6 {
		f.Pop()
	}
	f.Rect(0, 0, 1, 1, color.NRGBA{A: 255})
	if got := corners(t, f.Vertices[6*VertexStride:])[0][0]; got != 0 {
		t.Errorf("after every Pop the rect is at x = %v, want 0", got)
	}
}

func TestLayersPaintLowToHighAndKeepCallOrder(t *testing.T) {
	var f Frame
	paint := func(layer int, r uint8) {
		f.Layer(layer)
		f.Rect(0, 0, 1, 1, color.NRGBA{R: r, A: 255})
	}
	paint(2, 1)
	paint(0, 2)
	paint(1, 3)
	paint(2, 4)
	paint(0, 5)
	paint(99, 6) // Limited to the top layer.
	paint(-4, 7) // Limited to layer 0.
	f.finish()
	var got []uint8
	for i := 0; i < len(f.Vertices); i += 6 * VertexStride {
		got = append(got, f.Vertices[i+16])
	}
	want := []uint8{2, 5, 7, 3, 1, 4, 6}
	if len(got) != len(want) {
		t.Fatalf("painted %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("painted %v, want %v", got, want)
		}
	}
	f.reset()
	f.finish()
	if len(f.Vertices) != 0 {
		t.Error("a reset frame kept vertices from a higher layer")
	}
}

func TestAlphaDefaultsToTheLatestStateAndIsLimited(t *testing.T) {
	var f Frame
	if f.Alpha() != 1 {
		t.Errorf("a new frame draws at %v, want 1", f.Alpha())
	}
	f.setAlpha(0.25)
	if f.Alpha() != 0.25 {
		t.Errorf("Alpha = %v", f.Alpha())
	}
	f.setAlpha(-3)
	if f.Alpha() != 0 {
		t.Errorf("Alpha below 0 = %v", f.Alpha())
	}
	f.setAlpha(9)
	if f.Alpha() != 1 {
		t.Errorf("Alpha above 1 = %v", f.Alpha())
	}
}

// slider is a scene whose state is its tick number. It draws that state interpolated between the
// previous tick and the latest one, which is the use of Alpha that the canvas documents.
type slider struct {
	tick  uint64
	drawn []float64
}

func (*slider) Enter() error { return nil }
func (*slider) Exit()        {}
func (s *slider) Update(t engine.Tick) (engine.Transition, error) {
	s.tick = t.Number
	return engine.Transition{}, nil
}

func (s *slider) Draw(c engine.Canvas) {
	s.drawn = append(s.drawn, gmath.Lerp(float64(s.tick)-1, float64(s.tick), c.Alpha()))
}

func TestInterpolationIsSmoothAtAnyDisplayRate(t *testing.T) {
	for _, hz := range []int{30, 60, 75, 120, 144, 240} {
		scene := &slider{}
		session, err := Start(t.Context(), func() engine.Scene { return scene }, Config{})
		if err != nil {
			t.Fatal(err)
		}
		frames := 2 * hz
		for i := range frames + 1 {
			now := time.Duration(i) * time.Second / time.Duration(hz)
			if _, err := session.Advance(now); err != nil {
				t.Fatal(err)
			}
		}
		// Every frame draws exactly where the clock says, one tick behind, whether or not it ran
		// an update. The first frame has no baseline, so the checks start at the second.
		for i := 1; i <= frames; i++ {
			elapsedTicks := 60 * float64(i) / float64(hz)
			want := elapsedTicks - 1
			if got := scene.drawn[i]; math.Abs(got-want) > 1e-6 {
				t.Fatalf("%d Hz frame %d drew %v, want %v", hz, i, got, want)
			}
		}
	}
	// Without interpolation a 144 Hz display repeats a state on most frames. That is what it fixes.
	scene := &slider{}
	session, _ := Start(t.Context(), func() engine.Scene { return scene }, Config{})
	for i := range 145 {
		_, _ = session.Advance(time.Duration(i) * time.Second / 144)
	}
	repeats := 0
	for i := 2; i < 145; i++ {
		if float64(uint64(scene.drawn[i])) == float64(uint64(scene.drawn[i-1])) {
			repeats++
		}
	}
	if repeats < 50 {
		t.Errorf(
			"only %d of 143 frames repeated a whole tick at 144 Hz; the test does not show the problem",
			repeats,
		)
	}
}

// BenchmarkSprites records a batch of 1,000 sprites. The rotated case gives each one its own group,
// which is the cost of turning every sprite about its pivot.
func BenchmarkSprites(b *testing.B) {
	const sprites = 1000
	source := image.Rect(0, 0, 16, 16)
	tint := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for name, draw := range map[string]func(f *Frame, i int){
		"plain": func(f *Frame, i int) {
			f.ImageTinted(source, float32(i%40*12), float32(i/40*12), 16, 16, tint)
		},
		"rotated": func(f *Frame, i int) {
			x, y := float64(i%40*12), float64(i/40*12)
			f.Push(gmath.Rotate(float64(i) * 0.1).Then(gmath.Translate(x, y)))
			f.ImageTinted(source, -8, -8, 16, 16, tint)
			f.Pop()
		},
	} {
		b.Run(name, func(b *testing.B) {
			f := Frame{imageSize: image.Pt(16, 16)}
			b.ReportAllocs()
			for range b.N {
				f.reset()
				for i := range sprites {
					draw(&f, i)
				}
				f.finish()
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*sprites), "ns/sprite")
		})
	}
}

// BenchmarkParticles steps and records a pool of live particles for one frame, which is the
// cost of an effect-heavy scene without the host's graphics submission.
func BenchmarkParticles(b *testing.B) {
	for _, n := range []int{1_000, 5_000, 20_000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			p := effects.NewParticles(n, 1)
			p.Emit(effects.Burst{
				Count: n, Life: [2]float64{1e6, 1e6}, Speed: [2]float64{0, 120}, Spread: 2 * math.Pi,
				Gravity: gmath.Vec2{Y: 10}, Drag: 0.5, Size: [2]float64{4, 1},
				From: color.NRGBA{R: 255, G: 200, B: 80, A: 255}, To: color.NRGBA{R: 255, G: 80, B: 20},
			}, gmath.Vec2{})
			cam := engine.Camera{Width: 480, Height: 270, Zoom: 2}
			var f Frame
			b.ReportAllocs()
			for range b.N {
				f.reset()
				p.Step(1.0 / 60)
				p.Draw(&f, cam)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*n), "ns/particle")
		})
	}
}
