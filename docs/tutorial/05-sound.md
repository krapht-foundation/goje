# Lesson 5: Sound and a sprite

At the end of this lesson a pop sounds each time the tomato takes a token, and the chaser walks with the same animated sprite as the tomato, in another color. The program is in `examples/tutorial/step5`, and it plans about 15 minutes.

On the screen, the chaser is no longer a plain square: it is the tomato's sprite in magenta, animated as it walks its loop. You hear a short pop each time the tomato takes a token, and nothing else makes a sound.

The tomato has been animated since [lesson 1](01-move.md). This lesson explains how, and uses the same clips for the chaser.

## A sound is a request

A game does not play a sound. It asks the host to play one, by number, from `Update`. The host decides when and whether the sound is heard: a browser starts audio only after a trusted click, tap, or key press, and a machine without an audio device runs the game in silence. Because the request is output and not state, the game plays the same with sound off.

The clips are prepared once, at startup. A WAV file is decoded and handed to the platform in a list, and the position of a clip in that list is its cue number:

```go
// from examples/tutorial/step5/main.go lines 49-50
	// popCue is the number of the token sound in platform.Config.Sounds.
	popCue = 0
```

```go
// from examples/tutorial/step5/main.go lines 387-394
func decodeSound(root fs.FS, name string) (_ audio.Clip, err error) {
	file, err := root.Open(name)
	if err != nil {
		return audio.Clip{}, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return audio.DecodeWAV(file)
}
```

```go
// from examples/tutorial/step5/main.go lines 151-154
	pop, err := decodeSound(root, "pop.wav")
	if err != nil {
		return platform.Config{}, nil, err
	}
```

```go
// from examples/tutorial/step5/main.go lines 158-158
		Sounds: []audio.Clip{pop},
```

The file must be mono, 48 kHz, 16-bit PCM, at most three seconds, which is what the Sound Maker writes. The [audio guide](../audio.md#prepare-clips) has the rules and the limit on voices.

The request is made where the token is collected. `collect` now says whether the game had that token, so a trigger that fires for something already gone makes no sound:

```go
// from examples/tutorial/step5/main.go lines 251-253
			if s.collect(event.Trigger) {
				tick.PlaySound(popCue)
			}
```

```go
// from examples/tutorial/step5/main.go lines 267-274
// collect removes the token with the given ID from the game and scores it. It reports
// whether the game had that token.
func (s *scene) collect(id uint64) bool {
	before := len(s.tokens)
	s.tokens = slices.DeleteFunc(s.tokens, func(p level.Placement) bool { return uint64(p.ID) == id })
	s.score += before - len(s.tokens)
	return len(s.tokens) < before
}
```

Requests are recorded by the replay system as part of running the scene, so replaying a recording asks for the same sounds that the first run did. A restart or a loss of focus clears the pending sounds, as the audio guide says.

## A clip follows the state

An animation is a clip, a list of frames with a length in ticks for each. The sheet holds two for the tomato, `idle` and `move`. The scene chooses one each tick from what just happened, and `Step` advances the playback by one tick. If the clip is the same as last tick, it goes on. If it is another, it starts from its first frame:

```go
// from examples/tutorial/step5/main.go lines 242-244
	if result.Moved != (fixed.Vec2{}) {
		s.player.Step(s.move)
	} else {
```

`Step` is called from `Update` and never from `Draw`, so the frame shown is a function of the ticks that have passed. `Draw` only asks which frame is current. A replay therefore shows the same pictures as the first run.

The chaser is the same sprite. It always walks, so its player steps the `move` clip, once when the scene starts and then every tick, and `Draw` tints the frame:

```go
// from examples/tutorial/step5/main.go lines 213-217
func (s *scene) Enter() error {
	s.player.Step(s.idle)
	s.chaser.player.Step(s.move)
	return nil
}
```

```go
// from examples/tutorial/step5/main.go lines 302-307
	// Both characters stand at the bottom of their footprints. The chaser is the same sprite
	// in another color.
	if frame, ok := s.chaser.player.Frame(); ok {
		x, y, w, h := frame.Destination(px(s.chaser.pos.X), px(s.chaser.pos.Y+chaserHalf.Y), 1)
		canvas.ImageTinted(frame.Source, x, y, w, h, chaserTint)
	}
```

`ImageTinted` multiplies every pixel of the frame by a color, so one sheet serves two characters. The [animation guide](../animation.md) shows what else a clip can carry, such as events and hitboxes, and a state machine that chooses clips.

## Check it

The test gives the runtime an output that collects the cues, and then checks that nothing is requested before a token and that one pop is requested after it:

```go
// from examples/tutorial/step5/main_test.go lines 38-39
	played = new(cues)
	runtime.SetSoundOutput(played)
```

```go
// from examples/tutorial/step5/main_test.go lines 51-61
func TestTokenPlaysItsSound(t *testing.T) {
	hold, _, played := start(t)
	hold(engine.KeyD, 100)
	if len(*played) != 0 {
		t.Fatalf("sounds %v played before any token", *played)
	}
	hold(engine.KeyD, 100)
	if len(*played) != 1 || (*played)[0] != popCue {
		t.Fatalf("sounds %v after one token, want one pop", *played)
	}
}
```

A second test checks that the frame shown while walking is not the first idle frame, and that it returns to it after the tomato stops. Run them with `go test ./examples/tutorial/step5`.

## Run it

On the desktop, from the repository root:

```sh
go run ./examples/tutorial/step5
```

For the web:

```sh
go run ./cmd/goje build -target web -name tutorial -o .build/tutorial ./examples/tutorial/step5
python3 -m http.server -d .build/tutorial/web 8080
```

Then open `http://localhost:8080`. Press a key or click once first: the browser starts audio only after one.

## Try it

The tests are tied to the values that ship with the lesson, such as which clip each character shows. A change that alters one of them turns a test red on purpose, and each item below says whether the tests stay green or which one fails and why.

- Collect a token and listen. Then replace `assets/pop.wav` with a sound that you make in the [Sound Maker](../playground.md#make-a-sound-effect-in-the-browser), and run again.
- Change the `chaserTint` color and compare. The tests stay green.
- Change both `s.chaser.player.Step(s.move)` calls to `s.idle` and watch the chaser slide without walking. `TestClipFollowsTheState` goes red on purpose, because it checks that the chaser always shows a walking frame.
- Request the sound at gain and pan of your choice. Change `tick.PlaySound(popCue)` to `tick.PlaySoundAt(popCue, 0.5, -1)`, which is half volume in the left speaker. The audio guide describes it, and the tests stay green.
- Open `assets/tomato.json` and change the length of a `move` frame. The walk changes speed and the rules do not. The tests stay green.

## What this lesson leaves out

Music, ducking, and positional sound are in the [audio guide](../audio.md). Drawing your own sheet and describing its clips are done in the [Pixel Art Maker and the Sprite Clip Editor](../playground.md#draw-pixel-art-in-the-browser).

## Next

[Lesson 6](06-ship.md) adds a title screen, a saved best score, and packaging. Guides used here: [Play sounds](../audio.md) and [Drive animation from clip data](../animation.md).
