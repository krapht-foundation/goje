// Package anim plays the clips of a character that has several actions and faces four ways. A
// [Set] resolves the clip of every action and direction by name once, at load, and an
// [Animator] plays one of them each simulation tick and draws the current frame.
//
// It is a thin layer over sprite.Player, which plays one clip at a time and knows nothing of
// actions or facing, and over engine.Canvas, which is why it is a package of its own: package
// sprite does not import the engine. The naming convention that [Load] reads, "walk_down",
// "walk_left", is the package's own and not part of the sprite sheet format. An animator is
// presentation state. It reads the simulation and is never read by it, so it is not part of a
// scene's hash. See the tile maps guide, docs/tilemaps.md, and the specification,
// specs/anim-v1.md.
package anim

import (
	"errors"
	"fmt"
	"image"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/sprite"
)

// Dir is the way a character faces.
type Dir uint8

// The four facings, in the order of the clip names' suffixes "down", "left", "right", and "up".
const (
	Down Dir = iota
	Left
	Right
	Up
	NumDirs
)

var dirName = [NumDirs]string{"down", "left", "right", "up"}

// String returns the suffix that [Load] looks for.
func (d Dir) String() string {
	if d >= NumDirs {
		return "unknown"
	}
	return dirName[d]
}

// Errors returned by [Load].
var (
	// ErrNoSheet reports a nil sheet.
	ErrNoSheet = errors.New("anim: no sprite sheet")
	// ErrNoClip reports an action for which neither "<action>_<dir>" nor "<action>" is in the
	// sheet.
	ErrNoClip = errors.New("anim: missing clip")
)

// Set holds a clip for every action and direction. An action's number is its position in the
// list that [Load] was given.
type Set struct{ clips [][NumDirs]sprite.Clip }

// Load looks up "<action>_<dir>" for every direction of every action, and falls back to the
// plain "<action>" for an action that is drawn the same way facing every direction. at is where
// the sheet starts in the launch image, as for sprite.Clip.InAtlas, and the zero point when the
// sheet is a launch image of its own. It returns [ErrNoSheet] for a nil sheet and an error that
// wraps [ErrNoClip] and names the action and the direction for a missing clip. An empty list of
// actions gives an empty set.
func Load(sheet *sprite.Sheet, at image.Point, actions ...string) (*Set, error) {
	if sheet == nil {
		return nil, ErrNoSheet
	}
	s := &Set{clips: make([][NumDirs]sprite.Clip, len(actions))}
	for a, name := range actions {
		for d := range NumDirs {
			clip, ok := sheet.Clip(name + "_" + dirName[d])
			if !ok {
				if clip, ok = sheet.Clip(name); !ok {
					return nil, fmt.Errorf("%w: neither %q nor %q", ErrNoClip, name+"_"+dirName[d], name)
				}
			}
			s.clips[a][d] = clip.InAtlas(at)
		}
	}
	return s, nil
}

// Len returns the number of actions.
func (s *Set) Len() int { return len(s.clips) }

// Animator plays a [Set] for one character. Its zero value has no set and draws nothing. Give
// each character its own, and create a fresh one on scene entry.
type Animator struct {
	// Set is the character's clips. It may be shared by every character of a kind.
	Set    *Set
	player sprite.Player
}

// Play selects the action and direction for this tick, and advances the clip by one tick. It
// restarts the clip when the action or the direction changes, as sprite.Player.Step does for a
// new clip, so a character that turns restarts its walk. Call it once per simulation update
// from the character's state, never from Draw. An action outside the set, or a nil set, clears
// playback and the animator draws nothing until the next valid call.
func (a *Animator) Play(action int, dir Dir) {
	if a.Set == nil || uint(action) >= uint(len(a.Set.clips)) || dir >= NumDirs {
		a.player.Step(sprite.Clip{})
		return
	}
	a.player.Step(a.Set.clips[action][dir])
}

// Draw paints the current frame with its pivot on (x, y) in canvas pixels, at the scale of the
// art. It draws nothing before the first valid [Animator.Play].
func (a *Animator) Draw(c engine.Canvas, x, y float32) {
	if f, ok := a.player.Frame(); ok {
		dx, dy, w, h := f.Destination(x, y, 1)
		c.Image(f.Source, dx, dy, w, h)
	}
}

// Frame returns the current frame, for a game that draws it itself, mirrored for instance, and
// false when nothing is playing.
func (a *Animator) Frame() (sprite.Frame, bool) { return a.player.Frame() }

// Events returns the event names of the frame that the latest Play entered, and nil on every
// other tick, so that a footstep or a hit arrives once. See sprite.Player.Events. The slice is
// the clip's own and must not be changed.
func (a *Animator) Events() []string { return a.player.Events() }
