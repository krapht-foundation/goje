# RFC 0033: M32 — Text and UI layout

**Status:** Implemented. See [Results](#results).

## Problem and goal

Text drew from a fixed corner with a whole-number scale and no wrapping, so a long string ran off its panel. The widgets centered a single line and had no way to share space, a menu row could not grow for a longer word, and every string in a game was a literal in its code, so a second language meant editing the scenes. M32 gives text wrapping, alignment, and a free scale, gives widgets layout, and gives games string tables, and it checks them with a menu in two languages on both hosts.

## Decisions

| Decision | Direction | Consequence |
| --- | --- | --- |
| Wrapping | `Face.Wrap` yields lines and widths, `DrawBlock` wraps, aligns, and draws into a rectangle, and both are built on one function that finds a line. Breaks fall after spaces and hyphens, and a word wider than the box breaks between glyphs. | Nothing allocates, and a block is drawn in two passes over the text, one to count and one to draw, with no line buffer. Text with no spaces breaks between glyphs, which is what East Asian text wants. Kerning, shaping, hyphenation, and right-to-left text are out. |
| Overflow | A block draws the lines that fit its height or `MaxLines` and returns how many it drew and whether text was left out. | The game decides what to do, since cutting text silently is how a translation goes missing. |
| Scalable text | `DrawScaled` and `MeasureScaled` take a scale that need not be a whole number, and `Style.TextSize` brings it to widgets. `Draw` is now `DrawScaled` at a whole number, with the same calls as before. | Text can fit a box or animate. Glyphs are still bitmap regions with nearest-neighbor sampling, so a fractional scale has uneven pixels. Outline text is not included, since it needs a rasterizer and a dependency decision, and is recorded as [U16](../gaps.md). |
| Widgets | `Style.Wrap` wraps inside the padding and centers vertically. `Menu.Fit` sizes the menu to its tallest item. `ui.Column` and `ui.Row` divide a rectangle by `Fixed` and `Flex` parts with a gap. | A widget with neither field set draws exactly as before. A game lays out for the longest language by fitting after the language changes. |
| String tables | A new package, `locale`, reads [strings v1](../specs/strings-v1.md): every language of a game in one strict, bounded JSON file. A word falls back from its language to the language without its region, to the default, and then to its key. `{0}` to `{9}` are placeholders, and `Missing` lists what a language lacks. | A gap shows as a key and never crashes, and a game or a test can check a translation is complete. Plurals, gender, and number and date formats are the game's job, and the spec says so. |
| Fonts per language | The built-in font stays ASCII. | A language with other glyphs needs a font sheet, which `font.Decode` and the Font Editor already provide, and a game picks its face by language. |

## What is implemented

- `font`: `DrawScaled`, `MeasureScaled`, `Wrap`, `Block`, `DrawBlock`, `Align`, and `VAlign`.
- `ui`: `Style.Wrap`, `Style.TextSize`, `Menu.Fit`, `Column`, `Row`, `Fixed`, and `Flex`.
- `locale` and `specs/strings-v1.md`, written by a parallel agent and reviewed here.
- Hero has a pause menu on Escape with Resume, Language, and Restart items, English and Indonesian words in `assets/strings.json` for its HUD, buttons, banner, and menu, and a language that survives a restart.

## Results

- Tests cover wrapping at spaces, at hyphens, inside long words, with leading, trailing, and repeated spaces, with newlines and a trailing newline, with empty text, with a glyph wider than the box, with multibyte runes, and at a doubled scale. A sweep of widths checks that every wrapped line fits and no text is lost. `MeasureScaled` agrees with `Measure` at whole scales. `DrawBlock` is checked for every alignment, for truncation by height and by `MaxLines`, and for a box too short for one line. Wrapping, measuring, and drawing a block allocate nothing.
- The existing font, UI, and Hero tests pass unchanged, and Hero's draw hash is the same as before the change, so `Draw` and the widgets that do not wrap draw as they did.
- `Column` and `Row` are checked for fixed and flexible parts, for the odd pixel, and for never leaving their rectangle. A wrapped button keeps every glyph inside its padding, and `Menu.Fit` grows to hold a four-line translation.
- A test of Hero's pause menu checks that the game does not step while paused, that choosing the language changes the words, that every glyph of the longest translation lies inside the panel, that the rows grow, and that Escape resumes. Every language has every word.
- The native and web Hero smokes open the menu, read pixels of the panel and its text in English and Indonesian, find no text pixel outside the panel in either, find the text changed when the language switches, and close the menu. With wrapping turned off, the native smoke fails on the Indonesian menu with 64 text pixels outside the panel.

## Out of scope and unchecked

- Both languages checked are written in ASCII. No accented or non-Latin script, no right-to-left text, and no plural or number formatting was tried ([G25](../gaps.md)).
- Wrap and layout were not benchmarked. They are linear in the text and allocate nothing.
- Outline text is not included ([U16](../gaps.md)).
