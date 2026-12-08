# Put text and a HUD in your game

Goje draws text as bitmap glyphs: each character is one region of your launch image, multiplied by a color. The `font` package reads font sheets and ships a built-in 5 × 7 font, so every game can show text without an asset. The `ui` package builds a few plain widgets on top of it: panels, labels, buttons, a vertical menu, and meters. Both produce the same pixels on desktop and in the browser. See the [font sheet specification](../specs/font-v1.md) for the full format and drawing rules.

## Pack a face into your atlas

`engine.Canvas` draws images only from the one launch image you pass in `platform.Config.Image`. Copy the font sheet into that image once at startup, and keep the face that `InAtlas` returns for drawing:

```go
face := font.Builtin()
sheet := face.Image()

// Put the font below the art you already have, with a transparent row between them.
offset := image.Pt(0, art.Bounds().Dy()+1)
fontRegion := image.Rectangle{Min: offset, Max: offset.Add(sheet.Bounds().Size())}
atlas := image.NewNRGBA(art.Bounds().Union(fontRegion))
draw.Draw(atlas, art.Bounds(), art, art.Bounds().Min, draw.Src)
draw.Draw(atlas, fontRegion, sheet, sheet.Bounds().Min, draw.Src)
face = face.InAtlas(offset)

config := platform.Config{Title: "My game", Width: 320, Height: 180, Image: atlas}
```

A `Face` is a small read-only value. Pass it to your scenes; copies share the same sheet. The row between the art and the font is tidiness, not a need: the host samples a glyph cell only inside its own rectangle, so a blank cell such as the space draws nothing at any window size, even when the window scales the game by a fraction such as 2.5. Neither the cells of a sheet nor the images that `platform.Pack` stacks need padding.

## Draw text

Call `Draw` from your scene's `Draw` method with the upper-left corner of the text, an integer scale, and a color:

```go
func (s *scene) Draw(canvas engine.Canvas) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	s.face.Draw(canvas, "Scouts: 6\nGuards: 4", 8, 8, 2, white)

	// Right-align a message by measuring it first.
	width, _ := s.face.Measure("Paused", 2)
	s.face.Draw(canvas, "Paused", float32(320-8-width), 8, 2, color.NRGBA{R: 255, G: 210, B: 64, A: 255})
}
```

- Each glyph is one `ImageTinted` call. The built-in font is white, so the color you pass is the color you see. Lower alpha makes text translucent.
- The scale is a whole number, so pixels stay crisp. The built-in font is 6 × 9 logical pixels per character at scale 1 and 12 × 18 at scale 2. Its glyphs are five pixels wide and, with the descenders of `g`, `j`, `p`, `q`, and `y`, eight tall.
- `\n` starts a new line. `Draw` does not wrap; [wrap and align](#wrap-and-align-text) text with `DrawBlock`.
- Text is UTF-8, one glyph per rune. Characters the font lacks, and invalid bytes, draw `?`.
- `Draw` and `Measure` allocate nothing, so calling them every frame is free of garbage. Formatting numbers with `fmt` does allocate; keep your strings and rebuild them only when the value changes, or use `strconv.AppendInt` into a reused buffer.

## Wrap and align text

`Face.DrawBlock` fits text into a rectangle. It breaks lines after spaces and hyphens, breaks a word that is wider than the box between two glyphs, aligns each line, places the block between the top and the bottom, and draws only the lines that fit:

```go
lines, cut := s.face.DrawBlock(canvas, text, font.Block{
	Rect:   image.Rect(20, 20, 220, 120),
	Scale:  2,
	Align:  font.AlignCenter,
	VAlign: font.AlignMiddle,
	Tint:   white,
})
if cut {
	// Some text did not fit: shrink it, widen the box, or show a scroll cue.
}
```

- `Face.Wrap(text, maxWidth, scale)` yields each line and its width for your own layout. `MeasureScaled` measures with a scale that is not a whole number.
- Spaces that end a wrapped line are dropped, and spaces that start one are skipped. A newline always breaks. A glyph wider than the box stands alone on a line, so wrapping always makes progress.
- Breaking happens at spaces and hyphens only. Text with no spaces, such as Chinese or Japanese, breaks between glyphs at the edge of the box. There is no hyphenation, kerning, shaping, or right-to-left text.
- `Wrap`, `DrawBlock`, and `MeasureScaled` allocate nothing.

## Size text freely

`Face.DrawScaled` takes a scale that need not be a whole number, so text can be sized to fit a box or to grow and shrink. Each glyph is still a region of the bitmap sheet drawn with nearest-neighbor sampling, so a scale such as 1.5 gives glyph pixels of uneven widths. Whole numbers keep the pixels crisp. This is not outline text: Goje has no vector font renderer, and a game that needs smooth text at any size draws a larger sheet, which the [Font Editor](#edit-a-font-in-the-browser) can make.

## Translate your game

The `locale` package reads a [strings table](../specs/strings-v1.md) with every language of a game in one JSON file and finds a word by language and key. A word that a language lacks falls back to the language without its region, then to the default language, then to its key, so a gap shows up as a visible key and never as a crash:

```go
table, err := locale.Decode(file)
title := table.Get("id", "menu.resume")              // "LANJUTKAN PERMAINAN"
wave := table.Format("id", "hud.wave", "3", "5")     // "GELOMBANG 3/5", from "GELOMBANG {0}/{1}"
missing := table.Missing("id")                        // Keys that English has and Indonesian lacks. Check it at load or in a test.
```

The built-in font covers ASCII only. A language that needs other glyphs needs a font sheet that has them, and a game can choose its face by language.

A font sheet holds one run of consecutive code points, so one sheet that begins at U+0020 and holds 352 glyphs covers ASCII, the Latin-1 letters, and Latin Extended-A up to U+017F. That is French, Spanish, Portuguese, Turkish, and most other Latin-script languages, and it fits a sheet of 16 glyphs to a row in 96 by 264 pixels at 6 by 12. The description is `{"version":1,"cellWidth":6,"cellHeight":12,"baseline":10,"first":32,"count":352}`, with an `advances` list for proportional text. A test in `font/accents_test.go` builds such a sheet in memory and checks, with French, Spanish, Indonesian, and Turkish text, that every letter draws the cell of its own code point and never `?`, that the advances add up to `Measure`, that `Wrap` never splits a UTF-8 letter or loses one, and that `fontcheck` accepts the pair; the test passes natively and under WebAssembly. Two things are yours. First, the font does not change case: `strings.ToUpper("iğne")` gives `IĞNE`, and Turkish needs `strings.ToUpperSpecial(unicode.TurkishCase, "iğne")`, which gives `İĞNE`, with `İ` (U+0130) and `ı` (U+0131) in the sheet. Second, a script that is not in the run needs its own sheet, and the game chooses the face by language. A sheet cannot skip code points, so reaching Cyrillic from ASCII with one sheet needs every code point between them, and a 512 by 512 sheet holds about 4,700 cells of 6 by 9. The [Font Editor](#edit-a-font-in-the-browser) opens only monospaced fonts, so a proportional sheet is written by hand. Combining marks, ligatures such as `œ` unless the sheet has the glyph, and right-to-left text are not handled by `Draw` or `Wrap`. A longer translation is the usual reason text wraps, so lay out for the longest language, not the English one. Hero's pause menu (Escape) is an example: its words are in `examples/hero/assets/strings.json`, and its menu wraps and grows with the language.

## Make your own font

A font sheet is a PNG of equal cells plus a short JSON description. The easiest way to make one is the Font Editor, below. You can also paint the glyphs yourself in white on transparent, for example in the Pixel Art Maker, in code-point order, left to right and then top to bottom:

```json
{ "version": 1, "cellWidth": 8, "cellHeight": 10, "baseline": 8, "first": 32, "count": 95 }
```

Add an `advances` list with one width per glyph for proportional text. Check the pair before you ship it, from the repository root:

```sh
go run ./cmd/fontcheck my-font.png my-font.json
```

Load it with `font.Decode(pngReader, jsonReader)` and pack it into your atlas as above.

### Edit a font in the browser

The Font Editor edits monospaced fonts: every glyph has the same cell. Start it from the repository root and open the address it prints:

```sh
make serve-font-editor
```

- **Built-in font** opens Goje's own 5 × 7 font, so you can restyle it. **Open PNG and JSON** opens an existing font; choose both files together. **New font** starts a blank one from a cell size, a baseline, the first code point, and a glyph count.
- Choose a glyph by typing its character in **Character**, with **Previous** and **Next**, or by clicking it in the sheet below. Paint with **Pencil** and clear with **Eraser**, by dragging or with the arrow keys and **Enter**. The yellow line is the baseline. **Undo** and **Redo** step through whole strokes.
- **Download PNG** and **Download JSON** save the pair. It passes `fontcheck` and loads with `font.Decode` exactly as the editor showed it.

The editor refuses a font with an `advances` list that differs from the cell width rather than drop those widths; edit such a font by hand. It saves the sheet with 16 glyphs a row, or more when a font has too many glyphs for 512 pixels of rows, so an opened font's PNG can change layout while its glyphs stay the same. The [Font Editor specification](../specs/font-editor-m17.md) lists every rule.

## Read a name or a code from the keys

A host reports no typed text. Which character a key types depends on the keyboard layout and on an input method, so it is not a function of the keys, and a replay could only record it as text of any length, which the [replay format](../specs/replay-v1.md) has no field for. A game that needs a short name, a room code, or a search word reads it from the keys, which the engine reports by position as on a US keyboard and a replay records. `engine.Typing` does that for you, tick by tick. It is key-based and not a text input: it types the letters, the digits, Space, and the punctuation keys by the US layout, with Shift giving capitals and the shifted symbols, so a player on another layout types the letters of the physical keys, and it knows nothing of caps lock, accents, an input method, or the clipboard. What it gives is deterministic: the same recorded keys type the same text on every target, and a game that uses it replays and rolls back like any other.

```go
type entry struct {
	typing engine.Typing // A held key repeats after 30 ticks, then every 4; set typing.Repeater to change that, and typing.Only to filter.
	buf    []rune        // Reused by every Step.
	text   []rune
	limit  int
}

func (s *entry) Update(tick engine.Tick) (engine.Transition, error) {
	typed := s.typing.Step(&tick.Input, s.buf)
	s.buf = typed.Runes
	for _, r := range typed.Runes {
		if len(s.text) < s.limit {
			s.text = append(s.text, unicode.ToUpper(r))
		}
	}
	if typed.Backspace && len(s.text) > 0 {
		s.text = s.text[:len(s.text)-1] // A held Backspace deletes a character per repeat.
	}
	if typed.Enter {
		return s.submit(string(s.text))
	}
	return engine.Transition{}, nil
}
```

`Typed.Runes` lists the characters that acted this tick, which can be several when keys go down together; `Input` has no order between them, so they come in the order of the key bits. `Typed.Backspace` is true on the press and on each repeat, and `Typed.Enter` on the press only. Set `Typing.Only` to a mask of `engine.Letters`, `engine.Digits`, `engine.Spaces`, and `engine.Symbols` to type only those classes, so a name field takes letters alone with `typing.Only = engine.Letters` and no loop test; the zero value types every class, a digit key held with Shift types a symbol, and Backspace and Enter are never filtered. Keep the player's name to the characters you accept, because the keys do not give accents or other layouts' letters, and let a guest take a code that is longer or more complex from the page's URL or an environment variable, as the online trial did. `Input` has no typed-text field and the recording format has no place for one; that is a later decision, to be made with a game that needs it.

## Build a HUD and menus

The `ui` widgets are plain structs. Place each with an `image.Rectangle` in logical pixels, call `Update` once per tick from your scene's `Update`, and call `Draw` once per frame. Colors, the border width, the text scale, and padding come from a `ui.Style`; start from `ui.DefaultStyle()` and change the fields you want.

```go
style := ui.DefaultStyle()
style.TextScale = 2

s.menu = ui.Menu{Bounds: image.Rect(100, 50, 220, 130), Items: []string{"Resume", "Save", "Quit"}, Style: style}
s.health = ui.Meter{Bounds: image.Rect(8, 164, 108, 172), Fraction: 1, Style: style}

// In Update:
if item, cancelled := s.menu.Update(tick.Input); cancelled {
	s.paused = false
} else if item >= 0 {
	s.choose(s.menu.Items[item])
}

// In Draw:
s.health.Draw(canvas)
s.menu.Draw(canvas, s.face)
```

- `Panel` draws a filled, bordered box. `Label` draws text, vertically centered and `Padding` from the left edge of its bounds, with no background. `Meter` draws a bar filled from the left by `Fraction`, clamped to 0–1. These three have no `Update`, and `Panel` and `Meter` draw no text, so their `Draw` takes only the canvas.
- `Button.Update` returns true in the tick when a primary press lands inside the button, or when the south face button of a gamepad goes down while the pointer is inside. `Hot` is true while the pointer is inside, and `Down` is true while the primary button, or the south face button after a gamepad click, stays held after a press inside, even if the pointer leaves. `Draw` fills the button with the `Down`, `Hot`, or `Fill` color, in that priority, and centers its text.
- `Menu` divides its height into one equal row per item; pixels left over at the bottom belong to no item. **Arrow Up** and **Arrow Down** move `Selected` and wrap around, and so do the up and down directions of a gamepad's D-pad and of its left stick leaned at least halfway; a held direction moves one step. Moving the pointer over an item selects it, while a pointer that rests does not override the arrow keys. **Enter**, a gamepad's south face button, or a primary press on an item activates it, and `Update` returns its index, or -1 when nothing was activated. A press wins over **Enter** in the same tick. **Escape** or a gamepad's east face button sets the second result, so the scene can close the menu. The selected row is drawn with the `Hot` color.
- A menu with more items than its box holds scrolls. Set `Menu.RowHeight` to the height of a row, and the box shows as many rows as fit, so a settings menu of 17 rows of 15 pixels in a 270-pixel box needs no hand-resized bounds. `Offset` is the first visible item, `Scroll(rows)` scrolls by hand, the mouse wheel scrolls a row per notch while the pointer is over the menu, and the arrow keys and gamepad scroll to keep the selection visible. A menu that scrolls draws a thin bar at its right edge in the `Border` color. With `RowHeight` at 0 the rows divide the height, as above, and nothing scrolls. `Fit` uses `RowHeight` when it is set and then shows every item.
- A menu on a touch screen sets `ActivateOnRelease` and `DragScroll`. With `ActivateOnRelease` a press or tap only selects the row under it, and the release activates it when the release is over the same row; a release elsewhere, outside the menu, or after a lost focus activates nothing. With `DragScroll` a press inside the menu that moves `ui.DragScrollDistance` (6) logical pixels up or down scrolls the rows with the pointer or the first finger, without inertia, stops at the first and the last row, and gives the rows back when the pointer returns. Such a drag is not a tap, so it never activates. A second finger cancels the gesture, and a drag leaves `Selected` where the press put it. Both default to off, which activates on the press tick and does not scroll by drag; `DragScroll` without `ActivateOnRelease` still activates on the press, so a list that scrolls by touch sets both.
- `Menu.Icon` draws an icon per item: it gets a square at the left of the row, as tall as the row less the padding on each side, and the label is centered in the rest. `Menu.DrawItem` draws a whole row, for a level card or a row with a value: it gets the face, the item, the row's rectangle, and whether it is selected, after the menu has drawn the highlight, and the label and `Icon` are then not drawn. Both are nil by default, and a menu without them, and without `RowHeight`, draws exactly as before.
- `Menu.Keys` changes the keyboard of a menu. Its `Up`, `Down`, and `Accept` fields take an `engine.Key` each, which a game that rebinds its keys sets from its bindings (`action.Map.Keys`) so that the menu follows them; a zero field keeps the default key. `Cancel` adds a key to Escape. With `Repeat` set, a held `Up` or `Down` key moves the selection again after `RepeatDelay` ticks and then every `RepeatRate`, as `engine.Repeater` does, so a menu feels like the game it is in. The zero `MenuKeys` is the behavior described above. The repeat counter lives in the `Menu`, so a game may assign a whole `ui.MenuKeys` value to `Menu.Keys` on every tick, for example from its bindings, and the repeat still fires.
- Widgets find gamepad presses by comparing each `Update` with the previous one, because `Input` carries pad state, not edges. Every connected pad counts. The first `Update` of a new widget value only records the pads, so a button still held from the press that opened a menu does not act on it. A scene that stops updating a widget while it is hidden should assign a new value when it shows the widget again; otherwise a button that was down when the widget was hidden needs to be released before it acts.
- Every widget's `Contains(x, y)` uses the same rule: a point is inside when it is at or right of the left edge and left of the right edge, and likewise vertically. Adjacent widgets therefore never both claim a point.
- Before you treat a press as a click on the game world, ask the widgets under it. A press on the HUD should not also order a unit:

```go
if p := tick.Input.PrimaryPress; p.Valid && !s.hud.Contains(p.X, p.Y) && !s.menu.Contains(p.X, p.Y) {
	s.selectAt(p.X, p.Y)
}
```

- Set `Style.Wrap` to wrap a widget's text inside its padding and center it vertically, and `Style.TextSize` for a scale that is not a whole number. `Menu.Fit(face)` sets the menu's height to hold its tallest item, so rebuild it after the language changes.
- `ui.Column` and `ui.Row` divide a rectangle into parts with `ui.Fixed(n)` and `ui.Flex(weight)` and a gap, for panels and menus whose children share the space.
- Widget updates and drawing allocate nothing. There is no scrolling, text entry, theme, or keyboard focus beyond the menu.
- Three Preview packages add to this set. `ui/slots` is a grid of item slots for a hotbar and a backpack, with a selection, icons, counts, drag and drop, and arrow-key and gamepad stepping, `ui/toast` is a queue of timed messages that fade, and `ui/touchpad` is a set of on-screen buttons that several fingers can press. [Build the clock, bag and controls of a life sim](lifesim.md) shows all three.

## Cost

`go test -bench Glyphs ./internal/platform/driver` builds the vertices of a screen with 1,000 tinted glyphs in about 16 microseconds natively and about 95 microseconds as WebAssembly under Node, on an Apple M4 Pro, with no allocations once the frame's buffer has its size. `go test -bench OutpostDrawFullHUD ./cmd/playground` draws the outpost's whole HUD, a title, and every widget in about 2 microseconds natively and 16 microseconds under Node, also without allocating. These measure the work the scene and the frame do on the CPU, not the graphics driver or the browser's compositor, and they were not measured in Chromium itself.
