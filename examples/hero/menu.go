package main

import (
	"image/color"
	"strconv"

	"github.com/krapht-foundation/goje/examples/hero/arena"
	"github.com/krapht-foundation/goje/ui"
)

// menuWidth is the pause menu's width in logical pixels. At text scale 2 it holds 21 glyphs a line
// inside the padding, so a long translation wraps and does not run off the panel.
const menuWidth = 280

// menuStyle is opaque so that the pause menu reads the same over any frame, and so that a smoke can
// find the panel by its colors.
var menuStyle = ui.Style{
	Fill: color.NRGBA{R: 18, G: 22, B: 40, A: 255},
	Hot:  color.NRGBA{R: 56, G: 72, B: 108, A: 255},
	Border: color.NRGBA{
		R: 196,
		G: 206,
		B: 228,
		A: 255,
	},
	Text:        color.NRGBA{R: 255, G: 255, B: 255, A: 255},
	BorderWidth: 2,
	TextScale:   2,
	Wrap:        true,
	Padding:     8,
}

// tr is the text for a key in the current language. Arguments fill the template's {0}, {1}.
func (s *scene) tr(key string, args ...string) string { return s.w.tr(key, args...) }

func (w *world) tr(key string, args ...string) string {
	if len(args) == 0 {
		return w.text.Get(w.lang, key)
	}
	return w.text.Format(w.lang, key, args...)
}

// waveLabel is the HUD's wave counter.
func (s *scene) waveLabel() string {
	if s.game.Wave() == 0 {
		return s.tr("hud.ready")
	}
	return s.tr("hud.wave", strconv.Itoa(s.game.Wave()), strconv.Itoa(arena.Waves()))
}
