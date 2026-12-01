package main

import (
	"image"
	"image/color"
	"strconv"

	"github.com/krapht-foundation/goje/engine"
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
func (s *scene) tr(key string, args ...string) string {
	if len(args) == 0 {
		return s.w.text.Get(s.w.lang, key)
	}
	return s.w.text.Format(s.w.lang, key, args...)
}

// openMenu pauses the game and shows the pause menu in the current language.
func (s *scene) openMenu() {
	s.paused = true
	s.menu = ui.Menu{Style: menuStyle}
	s.fitMenu()
}

// fitMenu words the items in the current language and sizes the menu to hold them, centered.
func (s *scene) fitMenu() {
	s.menu.Items = []string{
		s.tr("menu.resume"), s.tr("menu.language", s.tr("lang.name")), s.tr("menu.restart"),
	}
	s.menu.Bounds = image.Rect((width-menuWidth)/2, 0, (width+menuWidth)/2, 10)
	s.menu.Fit(s.w.face)
	s.menu.Bounds = s.menu.Bounds.Add(image.Pt(0, (height-s.menu.Bounds.Dy())/2))
}

// updateMenu runs one tick of the paused game. It returns a transition for Restart.
func (s *scene) updateMenu(in engine.Input) engine.Transition {
	item, cancelled := s.menu.Update(in)
	switch {
	case cancelled || item == 0:
		s.paused = false
	case item == 1:
		s.nextLanguage()
		s.fitMenu()
	case item == 2:
		return engine.Restart()
	}
	return engine.Transition{}
}

// nextLanguage switches to the next language in the strings file.
func (s *scene) nextLanguage() {
	tags := s.w.text.Locales()
	for i, tag := range tags {
		if tag == s.w.lang {
			s.w.lang = tags[(i+1)%len(tags)]
			return
		}
	}
	s.w.lang = s.w.text.Default()
}

// drawMenu dims the game and draws the pause menu.
func (s *scene) drawMenu(canvas engine.Canvas) {
	canvas.Rect(0, 0, width, height, color.NRGBA{A: 150})
	s.menu.Draw(canvas, s.w.face)
}

// waveLabel is the HUD's wave counter.
func (s *scene) waveLabel() string {
	if s.game.Wave() == 0 {
		return s.tr("hud.ready")
	}
	return s.tr("hud.wave", strconv.Itoa(s.game.Wave()), strconv.Itoa(arena.Waves()))
}
