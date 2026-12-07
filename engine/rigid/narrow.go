package rigid

import (
	"math/bits"

	"github.com/krapht-foundation/goje/engine/fixed"
)

// Every position that this file handles is at most 2²⁵ units from another, and every extent at
// most 2²¹, so the sums and differences of the plain operators cannot wrap. The products and
// dot products that can grow further saturate.

// collide fills c with the manifold of a and b, whose normal runs from a to b, and reports
// whether the two are within margin of touching. Separation is negative for an overlap.
func collide(a, b *body, margin fine, c *contact) bool {
	switch {
	case a.shape == Circle && b.shape == Circle:
		return circleCircle(a, b, margin, c)
	case a.shape == Circle:
		n, sep, pos, ok := circleBox(a, b, margin)
		c.n, c.np, c.p[0].pos, c.p[0].sep, c.p[0].id = n.Neg(), 1, pos, sep, 0
		return ok
	case b.shape == Circle:
		n, sep, pos, ok := circleBox(b, a, margin)
		c.n, c.np, c.p[0].pos, c.p[0].sep, c.p[0].id = n, 1, pos, sep, 0
		return ok
	}
	return boxBox(a, b, margin, c)
}

func circleCircle(a, b *body, margin fine, c *contact) bool {
	d := b.pos.Sub(a.pos)
	sep := d.Length() - a.hx - b.hx
	if sep > margin {
		return false
	}
	// Concentric circles have no direction; any one separates them.
	n := Vec{X: 0, Y: fixed.FineOne}
	if d != (Vec{}) {
		n = d.Normalize()
	}
	c.n, c.np = n, 1
	c.p[0].pos, c.p[0].sep, c.p[0].id = a.pos.Add(n.Scale(a.hx+sep/2)), sep, 0
	return true
}

// circleBox returns the normal from the box to the circle.
func circleBox(circ, box *body, margin fine) (n Vec, sep fine, pos Vec, ok bool) {
	l := box.r.applyInv(circ.pos.Sub(box.pos))
	q := Vec{X: l.X.Clamp(-box.hx, box.hx), Y: l.Y.Clamp(-box.hy, box.hy)}
	var nl Vec
	if q != l {
		d := l.Sub(q)
		sep, nl = d.Length()-circ.hx, d.Normalize()
	} else if dx, dy := box.hx-l.X.Abs(), box.hy-l.Y.Abs(); dx < dy {
		// The center is inside: leave by the nearest face.
		sep, nl = -dx-circ.hx, Vec{X: sign(l.X), Y: 0}
	} else {
		sep, nl = -dy-circ.hx, Vec{X: 0, Y: sign(l.Y)}
	}
	if sep > margin {
		return Vec{}, 0, Vec{}, false
	}
	n = box.r.apply(nl)
	return n, sep, circ.pos.Sub(n.Scale(circ.hx + sep/2)), true
}

// Feature edges of a box, for the ids that match a contact point from one substep to the next.
const (
	_ = iota
	edge1
	edge2
	edge3
	edge4
)

func feature(in2, out2 uint32) uint32 { return in2<<16 | out2<<24 }

// flip swaps the roles of the two boxes in a feature id.
func flip(f uint32) uint32 { return bits.RotateLeft32(f, 16) }

type clipVertex struct {
	v  Vec
	fp uint32
}

const (
	faceAX = iota
	faceAY
	faceBX
	faceBY
)

var (
	relativeTol = ratio(95, 100)
	absoluteTol = ratio(1, 100)
)

// boxBox is the separating-axis test of two boxes with the incident edge clipped against the
// reference face, after Erin Catto's Box2D-Lite. The axis of least penetration is the reference
// face; a face of the other box wins only when it is clearly better, so that the contact does
// not flicker between two nearly equal axes.
func boxBox(a, b *body, margin fine, c *contact) bool {
	hA, hB := Vec{X: a.hx, Y: a.hy}, Vec{X: b.hx, Y: b.hy}
	dp := b.pos.Sub(a.pos)
	dA, dB := a.r.applyInv(dp), b.r.applyInv(dp)
	// The rotation of b relative to a: cos and sin of the difference of the angles.
	cc := a.r.c.Mul(b.r.c) + a.r.s.Mul(b.r.s)
	ss := a.r.c.Mul(b.r.s) - a.r.s.Mul(b.r.c)
	ac, as := cc.Abs(), ss.Abs()
	faceA := Vec{
		X: dA.X.Abs() - hA.X - (ac.Mul(hB.X) + as.Mul(hB.Y)),
		Y: dA.Y.Abs() - hA.Y - (as.Mul(hB.X) + ac.Mul(hB.Y)),
	}
	if faceA.X > margin || faceA.Y > margin {
		return false
	}
	faceB := Vec{
		X: dB.X.Abs() - (ac.Mul(hA.X) + as.Mul(hA.Y)) - hB.X,
		Y: dB.Y.Abs() - (as.Mul(hA.X) + ac.Mul(hA.Y)) - hB.Y,
	}
	if faceB.X > margin || faceB.Y > margin {
		return false
	}
	colA1, colA2 := Vec{X: a.r.c, Y: a.r.s}, Vec{X: -a.r.s, Y: a.r.c}
	colB1, colB2 := Vec{X: b.r.c, Y: b.r.s}, Vec{X: -b.r.s, Y: b.r.c}
	axis, separation, normal := faceAX, faceA.X, colA1
	if dA.X < 0 {
		normal = colA1.Neg()
	}
	if faceA.Y > relativeTol.Mul(separation)+absoluteTol.Mul(hA.Y) {
		axis, separation, normal = faceAY, faceA.Y, colA2
		if dA.Y < 0 {
			normal = colA2.Neg()
		}
	}
	if faceB.X > relativeTol.Mul(separation)+absoluteTol.Mul(hB.X) {
		axis, separation, normal = faceBX, faceB.X, colB1
		if dB.X < 0 {
			normal = colB1.Neg()
		}
	}
	if faceB.Y > relativeTol.Mul(separation)+absoluteTol.Mul(hB.Y) {
		axis, normal = faceBY, colB2
		if dB.Y < 0 {
			normal = colB2.Neg()
		}
	}
	var (
		frontNormal, sideNormal Vec
		front, negSide, posSide fine
		negEdge, posEdge        uint32
		incident                [2]clipVertex
		ref                     *body
		refH                    Vec
		refCol1, refCol2        Vec
		incBody                 *body
		incH                    Vec
	)
	switch axis {
	case faceAX, faceAY:
		ref, refH, refCol1, refCol2, incBody, incH = a, hA, colA1, colA2, b, hB
		frontNormal = normal
	default:
		ref, refH, refCol1, refCol2, incBody, incH = b, hB, colB1, colB2, a, hA
		frontNormal = normal.Neg()
	}
	if axis == faceAX || axis == faceBX {
		front = ref.pos.Dot(frontNormal) + refH.X
		sideNormal = refCol2
		side := ref.pos.Dot(sideNormal)
		negSide, posSide = -side+refH.Y, side+refH.Y
		negEdge, posEdge = edge3, edge1
	} else {
		front = ref.pos.Dot(frontNormal) + refH.Y
		sideNormal = refCol1
		side := ref.pos.Dot(sideNormal)
		negSide, posSide = -side+refH.X, side+refH.X
		negEdge, posEdge = edge2, edge4
	}
	incidentEdge(&incident, incH, incBody, frontNormal)
	var clip1, clip2 [2]clipVertex
	if clipSegment(&clip1, &incident, sideNormal.Neg(), negSide, negEdge) < 2 {
		return false
	}
	if clipSegment(&clip2, &clip1, sideNormal, posSide, posEdge) < 2 {
		return false
	}
	c.n, c.np = normal, 0
	for i := range clip2 {
		sep := frontNormal.Dot(clip2[i].v) - front
		if sep > margin {
			continue
		}
		p := &c.p[c.np]
		p.sep, p.pos, p.id = sep, clip2[i].v.Sub(frontNormal.Scale(sep)), clip2[i].fp
		if axis == faceBX || axis == faceBY {
			p.id = flip(p.id)
		}
		c.np++
	}
	return c.np > 0
}

// incidentEdge finds the edge of the incident box most facing the reference face.
func incidentEdge(out *[2]clipVertex, h Vec, bd *body, normal Vec) {
	n := bd.r.applyInv(normal).Neg()
	switch {
	case n.X.Abs() > n.Y.Abs() && n.X > 0:
		out[0] = clipVertex{Vec{X: h.X, Y: -h.Y}, feature(edge3, edge4)}
		out[1] = clipVertex{Vec{X: h.X, Y: h.Y}, feature(edge4, edge1)}
	case n.X.Abs() > n.Y.Abs():
		out[0] = clipVertex{Vec{X: -h.X, Y: h.Y}, feature(edge1, edge2)}
		out[1] = clipVertex{Vec{X: -h.X, Y: -h.Y}, feature(edge2, edge3)}
	case n.Y > 0:
		out[0] = clipVertex{Vec{X: h.X, Y: h.Y}, feature(edge4, edge1)}
		out[1] = clipVertex{Vec{X: -h.X, Y: h.Y}, feature(edge1, edge2)}
	default:
		out[0] = clipVertex{Vec{X: -h.X, Y: -h.Y}, feature(edge2, edge3)}
		out[1] = clipVertex{Vec{X: h.X, Y: -h.Y}, feature(edge3, edge4)}
	}
	for i := range out {
		out[i].v = bd.pos.Add(bd.r.apply(out[i].v))
	}
}

// clipSegment keeps the part of a segment on the inner side of a plane and returns how many
// points that is. The feature of the point that the plane cuts takes the plane's edge.
func clipSegment(out, in *[2]clipVertex, normal Vec, offset fine, clipEdge uint32) int {
	n := 0
	d0, d1 := normal.Dot(in[0].v)-offset, normal.Dot(in[1].v)-offset
	if d0 <= 0 {
		out[n] = in[0]
		n++
	}
	if d1 <= 0 {
		out[n] = in[1]
		n++
	}
	if (d0 < 0 && d1 > 0) || (d0 > 0 && d1 < 0) {
		t := d0.Div(d0 - d1)
		out[n].v = in[0].v.Add(in[1].v.Sub(in[0].v).Scale(t))
		if d0 > 0 {
			out[n].fp = in[0].fp&^0xff&^0xff0000 | clipEdge
		} else {
			out[n].fp = in[1].fp&^0xff00&^0xff000000 | clipEdge<<8
		}
		n++
	}
	return n
}
