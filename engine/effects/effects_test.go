package effects_test

import (
	"hash/fnv"
	"image/color"
	"math"
	"testing"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/effects"
	"github.com/krapht-foundation/goje/engine/gmath"
)

type rect struct {
	x, y, w, h float32
	tint       color.NRGBA
}

type recorder struct {
	engine.Canvas
	alpha float64
	rects []rect
}

func (r *recorder) Rect(x, y, w, h float32, t color.NRGBA) {
	r.rects = append(r.rects, rect{x, y, w, h, t})
}
func (r *recorder) Alpha() float64 { return r.alpha }

var view = engine.Camera{Width: 480, Height: 270, Zoom: 2}

var spark = effects.Burst{
	Count:  20,
	Life:   [2]float64{0.5, 1},
	Speed:  [2]float64{20, 80},
	Spread: 2 * math.Pi,
	Size: [2]float64{
		4,
		1,
	},
	From: color.NRGBA{R: 255, G: 200, B: 80, A: 255},
	To:   color.NRGBA{R: 255, G: 80, B: 20},
}

func picture(p *effects.Particles) uint64 {
	r := &recorder{alpha: 1}
	p.Draw(r, view)
	h := fnv.New64a()
	for _, q := range r.rects {
		_, _ = h.Write([]byte{byte(q.x), byte(q.y), byte(q.w), q.tint.R, q.tint.G, q.tint.B, q.tint.A})
	}
	return h.Sum64()
}

func TestABurstFillsUpToTheCapacityAndLivesOut(t *testing.T) {
	p := effects.NewParticles(30, 1)
	p.Emit(spark, gmath.Vec2{})
	p.Emit(spark, gmath.Vec2{})
	if p.Len() != 30 {
		t.Fatalf("%d live after 40 asked of a pool of 30", p.Len())
	}
	for range 61 { // A little over the longest life of one second.
		p.Step(1.0 / 60)
	}
	if p.Len() != 0 {
		t.Errorf("%d particles outlived their life", p.Len())
	}
	p.Emit(spark, gmath.Vec2{})
	if p.Len() != 20 {
		t.Errorf("a pool that emptied holds %d of a burst of 20", p.Len())
	}
}

func TestABurstThatCannotBeUsedStartsNothing(t *testing.T) {
	p := effects.NewParticles(10, 1)
	for name, mutate := range map[string]func(*effects.Burst){
		"no count":     func(b *effects.Burst) { b.Count = 0 },
		"negative":     func(b *effects.Burst) { b.Count = -5 },
		"no life":      func(b *effects.Burst) { b.Life = [2]float64{} },
		"NaN speed":    func(b *effects.Burst) { b.Speed[1] = math.NaN() },
		"infinite arc": func(b *effects.Burst) { b.Spread = math.Inf(1) },
	} {
		b := spark
		mutate(&b)
		p.Emit(b, gmath.Vec2{})
		if p.Len() != 0 {
			t.Errorf("%s started %d particles", name, p.Len())
		}
	}
	p.Emit(spark, gmath.Vec2{X: math.NaN()})
	var zero effects.Particles
	zero.Emit(spark, gmath.Vec2{})
	if p.Len() != 0 || zero.Len() != 0 {
		t.Error("a bad position or an empty pool started particles")
	}
}

func TestParticlesMoveByTheirVelocityGravityAndDrag(t *testing.T) {
	line := effects.Burst{
		Count: 1,
		Life:  [2]float64{10, 10},
		Speed: [2]float64{60, 60},
		Size:  [2]float64{2, 2},
	}
	at := func(b effects.Burst) rect {
		p := effects.NewParticles(1, 1)
		p.Emit(b, gmath.Vec2{})
		for range 60 {
			p.Step(1.0 / 60)
		}
		r := &recorder{alpha: 1}
		p.Draw(r, engine.Camera{Width: 480, Height: 270, Zoom: 1})
		if len(r.rects) != 1 {
			t.Fatalf("drew %d particles", len(r.rects))
		}
		return r.rects[0]
	}
	// Centered on the origin, which is the middle of the viewport, then moved one second.
	if r := at(
		line,
	); math.Abs(float64(r.x+r.w/2-240-60)) > 0.5 ||
		math.Abs(float64(r.y+r.h/2-135)) > 0.5 {
		t.Errorf("without forces the particle is at %+v, want 60 pixels right", r)
	}
	fall := line
	fall.Speed = [2]float64{}
	fall.Gravity = gmath.Vec2{Y: 100}
	if r := at(fall); math.Abs(float64(r.y+r.h/2-135-50)) > 1.5 {
		t.Errorf("under gravity of 100 the particle fell to %+v, want about 50 pixels", r)
	}
	drag := line
	drag.Drag = 1
	// Speed 60 falling off as e^-t covers 60(1 − 1/e) ≈ 37.9 pixels in a second.
	if r := at(drag); math.Abs(float64(r.x+r.w/2-240)-37.9) > 1.5 {
		t.Errorf("with drag the particle moved to %+v, want about 38 pixels", r)
	}
}

func TestTheSameSeedAndCallsGiveTheSamePicture(t *testing.T) {
	run := func(seed uint64) uint64 {
		p := effects.NewParticles(100, seed)
		for i := range 30 {
			if i%10 == 0 {
				p.Emit(spark, gmath.Vec2{X: float64(i)})
			}
			p.Step(1.0 / 60)
		}
		return picture(p)
	}
	first, again := run(7), run(7)
	if first != again {
		t.Error("two runs with one seed differ")
	}
	if run(7) == run(8) {
		t.Error("two seeds drew the same picture")
	}
}

func TestDrawScalesFadesInterpolatesAndSkipsWhatIsOffScreen(t *testing.T) {
	b := effects.Burst{
		Count: 1, Life: [2]float64{1, 1}, Speed: [2]float64{60, 60}, Size: [2]float64{10, 0},
		From: color.NRGBA{R: 200, A: 255}, To: color.NRGBA{R: 200},
	}
	p := effects.NewParticles(2, 1)
	p.Emit(b, gmath.Vec2{})
	p.Step(0.5)
	draw := func(alpha float64, cam engine.Camera) []rect {
		r := &recorder{alpha: alpha}
		p.Draw(r, cam)
		return r.rects
	}
	late := draw(1, view)
	if len(late) != 1 {
		t.Fatal("did not draw")
	}
	// Half way through its life: half of 10 pixels, times the zoom of 2, at half opacity.
	if q := late[0]; q.w != 10 || q.h != 10 || q.tint.A < 126 || q.tint.A > 129 {
		t.Errorf("drew %+v, want a 10 pixel square at half opacity", q)
	}
	early := draw(0, view)[0]
	if early.x >= late[0].x {
		t.Errorf(
			"at alpha 0 the particle is at x = %v, not behind its latest x = %v",
			early.x,
			late[0].x,
		)
	}
	if got := draw(1, engine.Camera{CenterX: 5000, Width: 480, Height: 270, Zoom: 2}); len(got) != 0 {
		t.Errorf("drew %d particles that are off screen", len(got))
	}
}

func TestShakeGrowsWithTheSquareOfTheTraumaAndDecays(t *testing.T) {
	var s effects.Shake
	if o := s.Offset(10); o != (gmath.Vec2{}) {
		t.Errorf("a calm camera moved by %v", o)
	}
	s.Add(5)
	s.Add(math.NaN())
	s.Add(-1)
	if s.Trauma() != 1 {
		t.Errorf("trauma = %v, want it limited to 1", s.Trauma())
	}
	for range 200 {
		s.Step(1.0 / 60)
		if o := s.Offset(10); math.Abs(o.X) > 10 || math.Abs(o.Y) > 10 {
			t.Fatalf("offset %v is past the limit", o)
		}
	}
	if s.Trauma() != 0 || s.Offset(10) != (gmath.Vec2{}) {
		t.Errorf("a shake that has had over three seconds is still at %v", s.Trauma())
	}
	// Half the trauma shakes a quarter as far, at the same moment of the wobble.
	big, small := effects.Shake{}, effects.Shake{}
	big.Add(0.8)
	small.Add(0.4)
	if r := big.Offset(10).X / small.Offset(10).X; big.Offset(10).X != 0 && math.Abs(r-4) > 1e-9 {
		t.Errorf("twice the trauma shakes %v times as far, want 4", r)
	}
}

func TestFlashFadesLinearlyAndCoversTheViewport(t *testing.T) {
	var f effects.Flash
	r := &recorder{alpha: 1}
	f.Draw(r, view)
	f.Trigger(color.NRGBA{R: 255, A: 200}, math.NaN())
	f.Trigger(color.NRGBA{R: 255, A: 200}, 0)
	f.Draw(r, view)
	if len(r.rects) != 0 || f.Active() {
		t.Fatal("an idle flash drew")
	}
	f.Trigger(color.NRGBA{R: 255, A: 200}, 1)
	f.Step(0.5)
	f.Draw(r, view)
	if len(r.rects) != 1 || r.rects[0] != (rect{0, 0, 480, 270, color.NRGBA{R: 255, A: 100}}) {
		t.Errorf("drew %+v, want the viewport at half of the alpha", r.rects)
	}
	f.Step(0.6)
	if f.Active() {
		t.Error("the flash outlasted its time")
	}
}
