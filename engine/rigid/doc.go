// Package rigid simulates boxes and circles that rotate, collide, roll, stack, and sleep, in the
// fixed-point arithmetic of engine/fixed, so that one history of calls gives one state, bit for
// bit, on every desktop and browser target. A game uses it for tumbling stacks, projectiles, and
// physics puzzles. Characters, crowds, and the ground and slopes of a platformer belong to
// engine/dynamics, whose bodies do not rotate. See specs/rigid-v1.md for the contract and
// docs/rigid.md for a guide.
//
// # Units and conventions
//
//   - Length is the game's own unit, whatever it draws with, such as a pixel. Time is the tick,
//     so a velocity is length per tick and a gravity is length per tick squared. Mass is density
//     times area, so a game may pick any scale; the defaults suit bodies of 8 to 128 units under
//     a gravity of 0.3 a tick squared.
//   - X grows to the right and Y grows up. A negative Gravity pulls down.
//   - An angle is in radians and grows counterclockwise, and a positive Spin turns a body
//     counterclockwise. The angle of a body is kept in [-π, π).
//   - A Density of zero makes a body static: it never moves and nothing pushes it.
//   - Every number is a fixed.Fine, a count of 2⁻³² units, and a vector is a fixed.FineVec2.
//
// A canvas has Y growing down. To draw a world whose ground is at screen row groundY, map a body
// at (x, y) turned by a to the point (x, groundY - y) and turn the drawing by -a: Push the
// transform gmath.Rotate(-a).Then(gmath.Translate(x, groundY-y)), with the body drawn about the
// origin. A pointer position maps back with y = groundY - screenY, for PointQuery.
//
// # Method
//
// Each tick is split into Config.Substeps. A substep integrates gravity, finds the pairs of
// overlapping bodies with a sweep along X, builds a contact manifold for each (circle against
// circle, box against circle, and box against box by separating axes with clipping, which gives
// up to two points, each with a feature id), warm starts the manifolds from the previous
// substep, and solves them with sequential impulses: friction first, then non-penetration, with
// a position bias that is capped and a speculative margin that stops a fast body at a surface
// and not inside it. Restitution applies above a closing speed. A set of touching bodies whose
// speed stays under a threshold for Config.SleepTicks ticks sleeps as one island, keeps its
// contacts, and wakes when an awake body reaches it, when something it rested on is removed or
// moved, or when the game calls Wake, SetVelocity, or ApplyImpulse on one of its bodies.
//
// Step reports impacts as Events and the game decides what an impact means. Step allocates
// nothing: New sizes every table. Hash digests the whole state, and CopyFrom copies it into
// another world without allocating, for a preview.
//
// # Validation and limits of values
//
// Add rejects a Def that the solver cannot represent, with ErrShape, ErrDensity, or ErrRange,
// and the other calls saturate a value at the same limits and ignore an ID that names no body.
// No call panics, no input makes a value wrap around or Step loop without end, and what does not
// fit in a table is dropped and counted by Dropped. The limits are: a radius or a
// half size from 1/256 to 1,048,576; a position within 16,777,216 of the origin on each axis; a
// speed of at most 65,536 per axis per tick; a spin of at most 4,096 radians a tick; a mass
// and a moment of inertia (mass times the moment per unit mass, which is about mass times
// size²÷3) of at least 2⁻²⁰ and below 2³¹. A body that reaches the edge of the world stops there.
//
// # Limits of the method
//
// The bodies are convex: a box is a rectangle, and there are no other polygons. There are no
// joints. The sweep along X has no broad-phase tree, so a world is meant for hundreds of bodies
// and not tens of thousands. There is no continuous collision between two fast bodies: a
// circle does not pass a wall of any thickness in the tests up to 2,000 units a tick, but a
// rotated box one unit wide can pass a wall one unit thick at about 125 a tick. A stack of very
// different masses needs more Iterations, and a ratio of 100 or more sinks. A body at rest sinks
// into its support by up to Config.Slop, which is why a stack of boxes ends a little lower than
// its geometry.
package rigid
