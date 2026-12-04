# Lesson 4: Score and text

At the end of this lesson a score bar across the top of the room counts the tokens, and a message appears when the last one is taken. The program is in `examples/tutorial/step4`, and it plans about 15 minutes.

On the screen, a dark panel across the top row shows `Score 0` in large gold letters, and the number goes up with each token. When the third token is taken, a panel across the middle of the room reads `Level cleared!`. There is no sound.

Nothing in the rules changes except that the level can now be won. The new parts are a number in the game's state, the built-in font, and two user-interface pieces that draw text on a panel.

## A score is state

The score is an integer field of the scene. It is changed in `Update`, where the tokens are collected, by the number of tokens that the collection removed, and it is only read in `Draw`:

```go
// from examples/tutorial/step4/main.go lines 253-258
// collect removes the token with the given ID from the game and scores it.
func (s *scene) collect(id uint64) {
	before := len(s.tokens)
	s.tokens = slices.DeleteFunc(s.tokens, func(p level.Placement) bool { return uint64(p.ID) == id })
	s.score += before - len(s.tokens)
}
```

The level is cleared when no token is left. That is a question about the state, so it is a method and not a second field that could disagree with the list:

```go
// from examples/tutorial/step4/main.go lines 260-261
// cleared reports whether every token has been collected.
func (s *scene) cleared() bool { return len(s.tokens) == 0 }
```

A cleared level ends the danger. The check for the chaser now stops when the level is cleared, so the tomato cannot be sent back after the last token:

```go
// from examples/tutorial/step4/main.go lines 244-249
	// Touching the chaser sends the tomato back: a restart builds a fresh scene. A cleared
	// level is over, so the chaser no longer matters.
	chaserBody := collide.Shape{Footprint: box(s.chaser.pos, chaserHalf)}
	if _, _, touching := collide.Separation(s.body(), chaserBody); touching && !s.cleared() {
		return engine.Restart(), nil
	}
```

## Put the font in the atlas

The canvas draws images only from the one image that the game gives the platform at startup, called the atlas. The ground tile and the sprite sheet were already packed into it. The built-in font is one more sheet, so it goes into the same call, and the face that comes back knows where its letters are in the atlas:

```go
// from examples/tutorial/step4/main.go lines 142-145
	// The built-in font is a sheet too, and it goes into the same image.
	face := font.Builtin()
	atlas, at := platform.Pack(loaded.Ground, sheet.Image(), face.Image())
	idle, move, face = idle.InAtlas(at[1]), move.InAtlas(at[1]), face.InAtlas(at[2])
```

The scene keeps the face in a field, and the factory hands it to each new scene. A face is a small read-only value, so sharing it is safe. The [text and HUD guide](../text-and-ui.md#pack-a-face-into-your-atlas) shows the same step with a font of your own.

## Draw text on a panel

A panel is a styled rectangle, and a label draws text inside a rectangle with the same style. Both take a style, and the tutorial makes one that has gold text at twice the size and eight pixels of padding:

```go
// from examples/tutorial/step4/main.go lines 67-72
	// panel is the look of the score bar and the message: gold text on a dark panel.
	panel = func() ui.Style {
		style := ui.DefaultStyle()
		style.Text, style.TextScale, style.Padding = gold, 2, 8
		return style
	}()
```

`Draw` formats the text from the state and draws the bar over the top row, which in this room is wall. The message uses the same two pieces in a rectangle across the middle:

```go
// from examples/tutorial/step4/main.go lines 292-300
	// The score bar covers the top row of the room, which is wall.
	columns, _ = s.board.Size()
	bar := image.Rect(0, 0, columns*cell, cell)
	(&ui.Panel{Bounds: bar, Style: panel}).Draw(canvas)
	text := fmt.Sprintf("Score %d", s.score)
	(&ui.Label{Bounds: bar, Text: text, Style: panel}).Draw(canvas, s.face)
	if s.cleared() {
		s.banner(canvas, "Level cleared!")
	}
```

```go
// from examples/tutorial/step4/main.go lines 303-309
// banner shows a message in a panel across the middle of the room.
func (s *scene) banner(canvas engine.Canvas, text string) {
	columns, rows := s.board.Size()
	bounds := image.Rect(0, (rows-2)*cell/2, columns*cell, (rows+2)*cell/2)
	(&ui.Panel{Bounds: bounds, Style: panel}).Draw(canvas)
	(&ui.Label{Bounds: bounds, Text: text, Style: panel}).Draw(canvas, s.face)
}
```

Formatting happens in `Draw` each frame and not in `Update`, because the text is a picture of the state and not a part of it. That is the rule of lesson 1 again: `Draw` reads, and `Update` writes.

## Check it

The test collects two tokens along the top row and the east column and checks the score after each, and that the level is not yet cleared:

```go
// from examples/tutorial/step4/main_test.go lines 41-58
func TestScoreAfterTwoTokens(t *testing.T) {
	hold, current := start(t)
	if got := current().score; got != 0 {
		t.Fatalf("score starts at %d, want 0", got)
	}
	// Along the top row to the first token, then down the east column to the second.
	hold(engine.KeyD, 200)
	if got := current().score; got != 1 {
		t.Fatalf("score is %d after one token, want 1", got)
	}
	hold(engine.KeyS, 120)
	if got := current().score; got != 2 {
		t.Fatalf("score is %d after two tokens, want 2", got)
	}
	if current().cleared() {
		t.Fatal("the level is cleared with a token left")
	}
}
```

Run it with `go test ./examples/tutorial/step4`. A second test collects all three tokens and checks that the level is cleared with a score of 3.

## Run it

On the desktop, from the repository root:

```sh
go run ./examples/tutorial/step4
```

For the web:

```sh
go run ./cmd/goje build -target web -name tutorial -o .build/tutorial ./examples/tutorial/step4
python3 -m http.server -d .build/tutorial/web 8080
```

Then open `http://localhost:8080`.

## Try it

None of these changes touches a value that a test reads, so the tests stay green after each of them.

- Collect all three tokens and read the message. The chaser no longer ends the game after the last token.
- Change the word `Score` in the format string to another word.
- Change the `2` in the line `style.Text, style.TextScale, style.Padding = gold, 2, 8` to 1, which is the text scale, and compare the bar.
- Change `gold` to a color of your own.
- Change the message in `Draw` to your own words.

## What this lesson leaves out

The built-in font covers the ASCII characters from space to tilde, five pixels by seven. A game with its own face, other languages, or text that wraps uses the rest of the [text and HUD guide](../text-and-ui.md), which also covers menus and the Font Editor.

## Next

[Lesson 5](05-sound.md) adds a sound for each token and animates the chaser. Guides used here: [Put text and a HUD in your game](../text-and-ui.md) and [Move and collide in your game](../collision.md).
