package dynamics_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/krapht-foundation/goje/engine/collide"
	"github.com/krapht-foundation/goje/engine/dynamics"
	"github.com/krapht-foundation/goje/engine/fixed"
)

// TestSlopesAndAnglesAreAccurateInFine answers U10 for slopes and angles. A ramp's slope
// and the height under a footprint are rational numbers that the engine rounds once into a
// Fine, so they are within one Fine unit, 2⁻³² pixel, of the exact value, for ramps in all
// four directions. A body released on a ramp slides with the acceleration g·s/(1+s²) that
// a plane of slope s gives in the plane, in tiles, and its speed after ten ticks matches a
// floating-point reference to 1e-7 tile per tick, for slopes from under 1/100 to 2. The
// engine never computes the angle of a ramp. A game that has the angle takes it as the
// Fine arctangent of the rise over the run, and the product sin θ·cos θ that the pull
// equals comes back to within 4e-9 of s/(1+s²) through fixed.FineSinCos.
func TestSlopesAndAnglesAreAccurateInFine(t *testing.T) {
	t.Parallel()

	const (
		ppt        = 32
		fineUnit   = 1.0 / (1 << 32)
		speedBound = 1e-7
		angleBound = 4e-9
	)
	rng := rand.New(rand.NewPCG(36, 10))
	var worstSlope, worstHeight, worstSpeed, worstAngle float64
	var slid int
	for range 400 {
		kinds := []collide.SurfaceKind{
			collide.RampPosX, collide.RampNegX, collide.RampPosY, collide.RampNegY,
		}
		kind := kinds[rng.IntN(len(kinds))]
		along := kind == collide.RampPosX || kind == collide.RampNegX
		length := 2 + rng.IntN(10) // Tiles.
		rise := int32(1 + rng.IntN(length*ppt*2))
		low := int32(rng.IntN(40))
		x0, y0 := 4+rng.IntN(10), 4+rng.IntN(10)
		foot := area(x0, y0, x0+3, y0+length)
		if along {
			foot = area(x0, y0, x0+length, y0+3)
		}
		ramp := collide.Surface{ID: 1, Footprint: foot, Kind: kind, Low: low, High: low + rise}
		slope := float64(rise) / float64(length*ppt)
		worstSlope = max(worstSlope, math.Abs(fl(ramp.Slope(ppt))-slope))

		// A footprint that covers a random part of the ramp, from its low end up to its
		// leading edge: the height under it is the rise times the part of the length covered.
		fp, covered := foot, 0.0
		share := fixed.Num(1 + rng.IntN(length*256))
		switch kind {
		case collide.RampPosX:
			fp.Max.X = foot.Min.X + share
			covered = float64(share) / float64(length*256)
		case collide.RampNegX:
			fp.Min.X = foot.Max.X - share
			covered = float64(share) / float64(length*256)
		case collide.RampPosY:
			fp.Max.Y = foot.Min.Y + share
			covered = float64(share) / float64(length*256)
		default: // RampNegY.
			fp.Min.Y = foot.Max.Y - share
			covered = float64(share) / float64(length*256)
		}
		want := float64(low) + float64(rise)*covered
		worstHeight = max(worstHeight, math.Abs(fl(ramp.HeightUnder(fp))-want))

		angle := fixed.FineAtan2(fixed.FineFromInt(int(rise)), fixed.FineFromInt(length*ppt))
		sin, cos := fixed.FineSinCos(angle.FineRadians())
		worstAngle = max(worstAngle, math.Abs(fl(sin.Mul(cos))-slope/(1+slope*slope)))

		if slope > 2 {
			continue // The body would climb faster than a step height a tick.
		}
		s := terrain(t, nil, []collide.Surface{ramp}, dynamics.Config{
			Gravity: fine(-0.5), StepHeight: 24, SleepTicks: 65535,
		})
		center := fixed.Vec2{X: (foot.Min.X + foot.Max.X) / 2, Y: (foot.Min.Y + foot.Max.Y) / 2}
		def := walker(1, 0, 0, 0, 0)
		def.Shape.Footprint = fixed.Rect{
			Min: fixed.Vec2{X: center.X - 64, Y: center.Y - 64},
			Max: fixed.Vec2{X: center.X + 64, Y: center.Y + 64},
		}
		bottom := int32(math.Ceil(fl(ramp.HeightUnder(def.Shape.Footprint))))
		def.Shape.Vertical = collide.Interval{Bottom: bottom, Top: bottom + 20}
		mustAdd(t, s, def)
		mustStep(t, s, 3) // Lands, and the pull begins.
		before := body(t, s, 1).Velocity
		mustStep(t, s, 10)
		after := body(t, s, 1).Velocity
		dx, dy := ramp.Downhill()
		got := fl(after.X-before.X)*float64(dx) + fl(after.Y-before.Y)*float64(dy)
		// Ten ticks of g·s/(1+s²) pixels per tick², which is that over 32 in tiles.
		wantDV := 10 * 0.5 * (slope / (1 + slope*slope)) / ppt
		worstSpeed = max(worstSpeed, math.Abs(got-wantDV)/10)
		if got > 0 {
			slid++
		}
	}
	t.Logf("worst slope error %.2e, height error %.2e pixel, speed error %.2e tile per tick, "+
		"angle product error %.2e", worstSlope, worstHeight, worstSpeed, worstAngle)
	if worstSlope > fineUnit || worstHeight > fineUnit {
		t.Errorf("slope error %.3e and height error %.3e, want at most 2⁻³²", worstSlope, worstHeight)
	}
	if worstSpeed > speedBound || slid < 300 {
		t.Errorf("sliding speed error %.3e tile per tick over %d slides, want at most %v over 300",
			worstSpeed, slid, speedBound)
	}
	if worstAngle > angleBound {
		t.Errorf("angle product error %.3e, want at most %v", worstAngle, angleBound)
	}
}
