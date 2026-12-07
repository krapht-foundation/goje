package rigid

import "github.com/krapht-foundation/goje/engine/fixed"

// fine is the number type of the package: a signed count of 2⁻³² units.
type fine = fixed.Fine

// Vec is a point or a vector in the game's own unit, with X growing right and Y growing up. It is
// the vector type of the framework's fixed-point numbers, so its methods saturate and never wrap.
type Vec = fixed.FineVec2

// V returns the vector (x, y). Another package cannot write the unkeyed literal Vec{x, y}
// without go vet complaining, so use V or the keyed form.
func V(x, y fine) Vec { return Vec{X: x, Y: y} }

// rot is a rotation by an angle, kept as its cosine and sine.
type rot struct{ c, s fine }

func (r rot) apply(v Vec) Vec {
	return Vec{X: Vec{X: r.c, Y: -r.s}.Dot(v), Y: Vec{X: r.s, Y: r.c}.Dot(v)}
}

func (r rot) applyInv(v Vec) Vec {
	return Vec{X: Vec{X: r.c, Y: r.s}.Dot(v), Y: Vec{X: -r.s, Y: r.c}.Dot(v)}
}

func rotation(angle fine) rot {
	s, c := fixed.FineSinCos(angle)
	return rot{c, s}
}

// crossSV is the vector s × v, the velocity that a spin s gives at the offset v.
func crossSV(s fine, v Vec) Vec { return Vec{X: s.Mul(v.Y).Neg(), Y: s.Mul(v.X)} }

func ratio(n, d int64) fine { return fixed.FineFromRatio(n, d) }

func sign(x fine) fine {
	if x < 0 {
		return -fixed.FineOne
	}
	return fixed.FineOne
}

func clampVec(v Vec, limit fine) Vec {
	return Vec{X: v.X.Clamp(-limit, limit), Y: v.Y.Clamp(-limit, limit)}
}
