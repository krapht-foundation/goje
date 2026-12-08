package engine

// WheelAccumulator turns the fractional Wheel deltas of a smooth trackpad into
// whole notches. A scene that scrolls a list or zooms by notch keeps one and
// calls Notches every tick; dividing Wheel.Y by WheelNotch instead drops every
// delta smaller than a notch, so a trackpad would never scroll. The remainder
// of each tick is kept for the next, so the notches of a gesture sum to its
// total, and a delta in the other direction first pays back what is kept.
// The zero value is ready, and the remainder is state that a rollback must save.
type WheelAccumulator struct {
	x, y int32
}

// Notches adds one tick of Wheel and returns the whole notches that are now
// complete, with the sign of Wheel: positive Y is away from the user, as in
// Wheel. Call it exactly once per Update.
func (a *WheelAccumulator) Notches(w Wheel) (x, y int) {
	a.x, x = drain(a.x, w.X)
	a.y, y = drain(a.y, w.Y)
	return x, y
}

// drain adds delta to the remainder and splits the sum into whole notches and a
// remainder of the same sign and less than a notch. The sum is computed in 64
// bits so that a huge delta cannot overflow.
func drain(rest, delta int32) (remainder int32, notches int) {
	sum := int64(rest) + int64(delta)
	return int32(
			sum % WheelNotch,
		), int(
			sum / WheelNotch,
		) // #nosec G115 -- the remainder is under a notch.
}
