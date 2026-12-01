package gmath

import "math"

// Lerp returns the value t of the way from a to b. It is exactly a at 0 and exactly b at 1, and
// a t outside [0, 1] extrapolates. Use Clamp on t first to stay between the ends.
func Lerp(a, b, t float64) float64 { return a*(1-t) + b*t }

// InverseLerp returns where v lies between a and b as a fraction: 0 at a, 1 at b, and outside
// [0, 1] beyond the ends. It returns 0 when a equals b.
func InverseLerp(a, b, v float64) float64 {
	if a == b {
		return 0
	}
	return (v - a) / (b - a)
}

// Remap maps v from the range [a, b] to the range [c, d]. A value outside [a, b] extrapolates,
// and either range may run backward. It returns c when a equals b.
func Remap(v, a, b, c, d float64) float64 { return Lerp(c, d, InverseLerp(a, b, v)) }

// Clamp returns v limited to [low, high]. If low is greater than high, it returns low.
func Clamp(v, low, high float64) float64 { return math.Min(math.Max(v, low), math.Max(low, high)) }

// Wrap returns v brought into [low, high) by adding or subtracting whole multiples of the span.
// It returns low when high is not greater than low.
func Wrap(v, low, high float64) float64 {
	span := high - low
	if span <= 0 {
		return low
	}
	r := math.Mod(v-low, span)
	if r < 0 {
		r += span
	}
	return low + r
}

// Smoothstep returns 0 below edge0, 1 above edge1, and a smooth S-shaped rise between them,
// 3t² − 2t³ for the fraction t. It returns 0 when edge0 equals edge1.
func Smoothstep(edge0, edge1, x float64) float64 {
	t := Clamp(InverseLerp(edge0, edge1, x), 0, 1)
	return t * t * (3 - 2*t)
}

// Smootherstep is Smoothstep with a gentler start and end, 6t⁵ − 15t⁴ + 10t³.
func Smootherstep(edge0, edge1, x float64) float64 {
	t := Clamp(InverseLerp(edge0, edge1, x), 0, 1)
	return t * t * t * (t*(6*t-15) + 10)
}

// Easing maps progress from 0 to 1 to eased progress, with 0 at 0 and 1 at 1. The named curves
// are ease-in curves, which start slowly. Out and InOut build the other two shapes from them.
type Easing func(t float64) float64

// The ease-in curves. Back, Elastic, and Bounce leave [0, 1] on the way, which is their point.
var (
	// Linear does not ease.
	Linear Easing = func(t float64) float64 { return t }
	// Quad is t².
	Quad Easing = func(t float64) float64 { return t * t }
	// Cubic is t³.
	Cubic Easing = func(t float64) float64 { return t * t * t }
	// Sine follows a quarter of a cosine.
	Sine Easing = func(t float64) float64 { return 1 - math.Cos(t*math.Pi/2) }
	// Expo is an exponential start.
	Expo Easing = func(t float64) float64 {
		if t == 0 {
			return 0
		}
		return math.Pow(2, 10*t-10)
	}
	// Back pulls back before it accelerates.
	Back Easing = func(t float64) float64 {
		const c1 = 1.70158
		return (c1+1)*t*t*t - c1*t*t
	}
	// Elastic swings like a spring before it settles on 1.
	Elastic Easing = func(t float64) float64 {
		if t == 0 || t == 1 {
			return t
		}
		return -math.Pow(2, 10*t-10) * math.Sin((10*t-10.75)*2*math.Pi/3)
	}
	// Bounce bounces before it reaches 1.
	Bounce Easing = func(t float64) float64 { return 1 - bounceOut(1-t) }
)

func bounceOut(t float64) float64 {
	const n1, d1 = 7.5625, 2.75
	switch {
	case t < 1/d1:
		return n1 * t * t
	case t < 2/d1:
		t -= 1.5 / d1
		return n1*t*t + 0.75
	case t < 2.5/d1:
		t -= 2.25 / d1
		return n1*t*t + 0.9375
	}
	t -= 2.625 / d1
	return n1*t*t + 0.984375
}

// Out returns the ease-in curve flipped so that it starts quickly and ends slowly.
func (e Easing) Out() Easing { return func(t float64) float64 { return 1 - e(1-t) } }

// InOut returns the curve that eases in over the first half and out over the second, built
// from the ease-in curve by symmetry.
func (e Easing) InOut() Easing {
	return func(t float64) float64 {
		if t < 0.5 {
			return e(2*t) / 2
		}
		return 1 - e(2-2*t)/2
	}
}

// QuadBezier returns the point at t on the quadratic Bézier curve with control points p0, p1,
// and p2. It starts at p0 and ends at p2.
func QuadBezier(p0, p1, p2 Vec2, t float64) Vec2 {
	return p0.Lerp(p1, t).Lerp(p1.Lerp(p2, t), t)
}

// CubicBezier returns the point at t on the cubic Bézier curve with control points p0 to p3. It
// starts at p0 and ends at p3.
func CubicBezier(p0, p1, p2, p3 Vec2, t float64) Vec2 {
	a, b, c := p0.Lerp(p1, t), p1.Lerp(p2, t), p2.Lerp(p3, t)
	return a.Lerp(b, t).Lerp(b.Lerp(c, t), t)
}

// Damp moves a toward b so that the result does not depend on the frame rate: after any total
// time it covers the same share of the distance, whether that time was one step or sixty.
// lambda is the rate in 1/s, and dt is the step in seconds. A larger lambda settles faster.
func Damp(a, b, lambda, dt float64) float64 { return Lerp(a, b, 1-math.Exp(-lambda*dt)) }

// SmoothDamp moves current toward target like a critically damped spring, so it eases in, eases
// out, and does not overshoot a target that holds still. smoothTime is roughly the time to
// arrive, in seconds, and dt is the step in seconds. Keep the returned velocity and pass it
// back on the next step. A smoothTime near zero jumps to the target.
func SmoothDamp(current, target, velocity, smoothTime, dt float64) (value, newVelocity float64) {
	smoothTime = math.Max(smoothTime, 1e-4)
	omega := 2 / smoothTime
	x := omega * dt
	// A fast polynomial for exp(−x) that is accurate to a few digits for the range of a frame.
	decay := 1 / (1 + x + 0.48*x*x + 0.235*x*x*x)
	change := current - target
	temp := (velocity + omega*change) * dt
	newVelocity = (velocity - omega*temp) * decay
	value = target + (change+temp)*decay
	// Passing the target within a step would overshoot, so land on it.
	if (target-current > 0) == (value > target) && target != current {
		return target, 0
	}
	return value, newVelocity
}
