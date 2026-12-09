package engine

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
)

// ErrRuntimeStopped indicates that Step or Draw was called after shutdown.
var ErrRuntimeStopped = errors.New("runtime is stopped")

// ErrRuntimeBusy indicates a call to Step, Draw, or Stop from a scene callback.
var ErrRuntimeBusy = errors.New("runtime is in a lifecycle callback")

// ErrNoImageOutput indicates that Tick.SetImage was called on a host without an ImageOutput.
var ErrNoImageOutput = errors.New("host cannot replace the image")

// Scene owns the mutable state for one run. Its callbacks run on the game loop.
// If Enter fails, it must clean up its partial setup; Exit is called only after
// a successful Enter. The host keeps shared resources alive until after Exit.
type Scene interface {
	Enter() error
	Update(Tick) (Transition, error)
	// Draw records the current state without changing it.
	Draw(Canvas)
	Exit()
}

// SceneFactory creates a fresh scene for each entry. It must return a non-nil scene.
type SceneFactory func() Scene

// Tick contains the number and input snapshot for one simulation update.
// Tick numbers begin at one and do not reset on scene transitions.
type Tick struct {
	Number uint64
	Input  Input
	sound  SoundOutput
	image  ImageOutput
}

// PlaySound requests a prepared, zero-based cue at full gain and centered
// pan for this update. It is PlaySoundAt(cue, 1, 0).
func (t Tick) PlaySound(cue int) { t.PlaySoundAt(cue, 1, 0) }

// PlaySoundAt requests a prepared, zero-based cue with a gain from 0 to 1 and
// a pan from -1 (left) to 1 (right); the output clamps other values and treats
// NaN as 0. Missing devices and dropped cues never affect gameplay. Do not
// retain the Tick to request sound outside Update. See specs/audio-mixer-m15.md.
func (t Tick) PlaySoundAt(cue int, gain, pan float32) {
	if t.sound != nil {
		t.sound.Play(cue, gain, pan)
	}
}

// Sound returns this update's sound output, or nil when the runtime has none.
// A scene that runs a nested Runtime passes it to SetSoundOutput so that the
// nested scenes are heard.
func (t Tick) Sound() SoundOutput { return t.sound }

// SetImage replaces the host's image with img, whose Pix must be contiguous.
// The logical image size changes at once, so Canvas source rectangles of this
// update's Draw are checked against the new size, and the host uploads the pixels
// before it draws the next frame. It returns an error when the host has no
// ImageOutput or rejects the image, and then the old image stays. The host keeps
// img, so the caller must not change it afterward. A scene that runs a nested
// Runtime passes the output on with SetImageOutput.
func (t Tick) SetImage(img *image.NRGBA) error {
	if t.image == nil {
		return ErrNoImageOutput
	}
	return t.image.SetImage(img)
}

// Image returns this update's image output, or nil when the runtime has none.
func (t Tick) Image() ImageOutput { return t.image }

// ImageOutput is the optional image half of the host's output. SetImage
// validates img, replaces the image, and returns an error without changing
// anything when it rejects it.
type ImageOutput interface {
	SetImage(img *image.NRGBA) error
}

// SoundOutput is the host's nonblocking bridge from simulation to playback.
// Play enqueues one voice; overlapping voices mix. Clear discards pending
// requests and stops every playing voice on scene exit.
type SoundOutput interface {
	Play(cue int, gain, pan float32)
	Clear()
}

// MusicOutput is the optional music half of a SoundOutput; the host's output
// implements it. PlayMusic loops a prepared, zero-based track and replaces the
// current one with a fade out and a fade in of fadeMS each; a request for the
// track already playing only changes its gain. StopMusic fades the music out
// and stops it. SetMusicGain moves its gain linearly over fadeMS. Music
// continues across scene changes and Clear. See specs/music-m17.md.
type MusicOutput interface {
	PlayMusic(track int, gain float32, fadeMS int)
	StopMusic(fadeMS int)
	SetMusicGain(gain float32, fadeMS int)
}

// PlayMusic requests a looping track with a gain from 0 to 1 and a fade in
// milliseconds. It does nothing when the output does not implement
// MusicOutput. Request music when it should change, not on every update.
func (t Tick) PlayMusic(track int, gain float32, fadeMS int) {
	if m, ok := t.sound.(MusicOutput); ok {
		m.PlayMusic(track, gain, fadeMS)
	}
}

// StopMusic requests that the music fade out over fadeMS and stop.
func (t Tick) StopMusic(fadeMS int) {
	if m, ok := t.sound.(MusicOutput); ok {
		m.StopMusic(fadeMS)
	}
}

// SetMusicGain requests that the music's gain move to gain over fadeMS.
func (t Tick) SetMusicGain(gain float32, fadeMS int) {
	if m, ok := t.sound.(MusicOutput); ok {
		m.SetMusicGain(gain, fadeMS)
	}
}

// AmbienceOutput is the optional second looping voice of a SoundOutput; the host's output
// implements it. It plays a track of the music bank beside the music, unducked, and crossfades
// to the next track instead of fading out and in one after the other. See
// specs/audio-ambience-v1.md.
type AmbienceOutput interface {
	PlayAmbience(track int, gain float32, fadeMS int)
	StopAmbience(fadeMS int)
	SetAmbienceGain(gain float32, fadeMS int)
}

// PlayAmbience requests that a looping track of the music bank play on the ambience voice at a
// gain from 0 to 1. A different track than the playing one crossfades over fadeMS milliseconds,
// up to 10 seconds, and the track that is playing only changes its gain. It does nothing when the
// output does not implement AmbienceOutput. Request it when it should change, not on every update.
func (t Tick) PlayAmbience(track int, gain float32, fadeMS int) {
	if a, ok := t.sound.(AmbienceOutput); ok {
		a.PlayAmbience(track, gain, fadeMS)
	}
}

// StopAmbience requests that the ambience fade out over fadeMS and stop.
func (t Tick) StopAmbience(fadeMS int) {
	if a, ok := t.sound.(AmbienceOutput); ok {
		a.StopAmbience(fadeMS)
	}
}

// SetAmbienceGain requests that the ambience's gain move to gain over fadeMS.
func (t Tick) SetAmbienceGain(gain float32, fadeMS int) {
	if a, ok := t.sound.(AmbienceOutput); ok {
		a.SetAmbienceGain(gain, fadeMS)
	}
}

// DuckOutput is the optional ducking half of a SoundOutput; the host's output
// implements it. SetDucking sets the gain the music is multiplied by while a
// sound from PlayDucking plays, and the milliseconds it takes to fall and to
// return. See specs/audio-ducking-m46.md.
type DuckOutput interface {
	SetDucking(amount float32, attackMS, releaseMS int)
	PlayDucking(cue int, gain, pan float32)
}

// SetDucking sets the music's ducking rule: while a sound from PlaySoundDucking
// plays, the music is multiplied by amount, from 0 to 1 with NaN as 1, falling
// over attackMS and returning over releaseMS, each up to 10 seconds. It does
// nothing when the output does not implement DuckOutput. Set the rule when it
// should change, not on every update.
func (t Tick) SetDucking(amount float32, attackMS, releaseMS int) {
	if d, ok := t.sound.(DuckOutput); ok {
		d.SetDucking(amount, attackMS, releaseMS)
	}
}

// PlaySoundDucking is PlaySoundAt for a sound that ducks the music under the
// rule from SetDucking. It does nothing when the output does not implement
// DuckOutput.
func (t Tick) PlaySoundDucking(cue int, gain, pan float32) {
	if d, ok := t.sound.(DuckOutput); ok {
		d.PlayDucking(cue, gain, pan)
	}
}

type transitionKind uint8

const (
	keepScene transitionKind = iota
	restartScene
	replaceScene
)

// Transition is a scene's request to change the active scene after an update.
// Its zero value leaves the current scene active.
type Transition struct {
	factory SceneFactory
	kind    transitionKind
}

// Restart requests a new scene from the active scene's factory.
func Restart() Transition { return Transition{kind: restartScene} }

// Replace requests a new scene from factory, which must not be nil.
func Replace(factory SceneFactory) Transition {
	return Transition{factory: factory, kind: replaceScene}
}

// Runtime owns one active scene. It does not schedule ticks or read a clock.
// Use it from one game loop, and do not copy it or call it from its callbacks.
type Runtime struct {
	factory    SceneFactory
	scene      Scene
	logContext context.Context
	logger     *slog.Logger
	sound      SoundOutput
	image      ImageOutput
	tick       uint64
	busy       bool
}

// Start creates and enters the first scene. On failure it returns no runtime.
func Start(factory SceneFactory) (*Runtime, error) {
	return StartWithLogger(context.Background(), factory, nil)
}

// StartWithLogger is Start with opt-in logging of successful scene transitions.
// The logger is local to this runtime and is never used for routine ticks.
func StartWithLogger(
	ctx context.Context,
	factory SceneFactory,
	logger *slog.Logger,
) (*Runtime, error) {
	r := &Runtime{logContext: ctx, logger: logger}
	if err := r.enter(factory); err != nil {
		return nil, err
	}
	return r, nil
}

// SetSoundOutput installs the sound bridge for later steps. Hosts call it
// before the first Step; a scene that runs this runtime nested may pass its
// Tick.Sound before each Step. Headless callers can leave the bridge unset.
func (r *Runtime) SetSoundOutput(output SoundOutput) { r.sound = output }

// SetImageOutput installs the image bridge for later steps, like SetSoundOutput.
func (r *Runtime) SetImageOutput(output ImageOutput) { r.image = output }

// Step executes one update. A transition happens only after a successful
// update, and the resulting scene will not update until the next call. An
// update or transition error stops the runtime; it cannot be stepped again.
func (r *Runtime) Step(input Input) error {
	if r.busy {
		return ErrRuntimeBusy
	}
	if r.scene == nil {
		return ErrRuntimeStopped
	}
	r.busy = true
	defer func() { r.busy = false }()

	r.tick++
	transition, err := r.scene.Update(
		Tick{Number: r.tick, Input: input, sound: r.sound, image: r.image},
	)
	if err != nil {
		r.exit()
		return fmt.Errorf("update scene at tick %d: %w", r.tick, err)
	}
	if transition.kind == keepScene {
		return nil
	}
	factory := transition.factory
	if transition.kind == restartScene {
		factory = r.factory
	}

	r.exit()
	if err := r.enter(factory); err != nil {
		return err
	}
	if r.logger != nil {
		action := "replace"
		if transition.kind == restartScene {
			action = "restart"
		}
		r.logger.LogAttrs(r.logContext, slog.LevelInfo, "Goje scene transitioned",
			slog.String("action", action), slog.Uint64("tick", r.tick))
	}
	return nil
}

// Draw records the active scene without advancing simulation. Following a
// successful transition, it draws the replacement even before its first step.
func (r *Runtime) Draw(canvas Canvas) error {
	if r.busy {
		return ErrRuntimeBusy
	}
	if r.scene == nil {
		return ErrRuntimeStopped
	}
	r.busy = true
	defer func() { r.busy = false }()
	r.scene.Draw(canvas)
	return nil
}

// StateHash returns the state hash of the active scene, as replay checkpoints
// and golden tests see it. It reports false, with the hash 0, when the runtime
// has stopped or when the scene is not an engine.Hasher.
func (r *Runtime) StateHash() (uint64, bool) {
	h, ok := r.scene.(Hasher) // A stopped runtime has no scene, and nil is no Hasher.
	if !ok {
		return 0, false
	}
	return h.StateHash(), true
}

// DevLines returns the lines that the active scene offers to the development overlay of a host,
// from an optional method DevLines() []string that it implements, or nil when it has none or the
// runtime has stopped. The method runs in the draw phase and must not change the scene.
func (r *Runtime) DevLines() []string {
	if s, ok := r.scene.(interface{ DevLines() []string }); ok {
		return s.DevLines()
	}
	return nil
}

// Stop exits the active scene once. A host calls it before releasing shared
// resources even after an error; it is safe to call more than once.
func (r *Runtime) Stop() error {
	if r.busy {
		return ErrRuntimeBusy
	}
	r.busy = true
	defer func() { r.busy = false }()
	r.exit()
	return nil
}

func (r *Runtime) enter(factory SceneFactory) error {
	if factory == nil {
		return errors.New("enter scene: nil factory")
	}
	scene := factory()
	if scene == nil {
		return errors.New("enter scene: factory returned nil")
	}
	if err := scene.Enter(); err != nil {
		return fmt.Errorf("enter scene: %w", err)
	}
	r.factory, r.scene = factory, scene
	return nil
}

func (r *Runtime) exit() {
	if scene := r.scene; scene != nil {
		// Drop ownership before the callback so a failed transition cannot restore this scene.
		r.factory, r.scene = nil, nil
		if r.sound != nil {
			r.sound.Clear()
		}
		scene.Exit()
	}
}
