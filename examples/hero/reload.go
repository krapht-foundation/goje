package main

import (
	"image"

	"github.com/krapht-foundation/goje/assets"
)

// reload replaces the world's art with a bundle's and rebuilds the hero's clip machine, which holds
// the old clips, so the running game goes on with new pictures.
func (g *gameScreen) reload(b *assets.Bundle, setImage func(*image.NRGBA) error) error {
	if err := g.w.replace(b, setImage); err != nil {
		return err
	}
	g.scene.anim = g.scene.newAnimation()
	return nil
}

// replace swaps the art, clips, words, and font of the world for those of a bundle, and hands the
// new
// launch image to setImage first, so that a bundle that fails at any step leaves the world and the
// host's image as they were. The level and the swing, which are the rules, wait in next for the
// next game, and the bindings, the store, the language, and the recording's meta stay.
func (w *world) replace(b *assets.Bundle, setImage func(*image.NRGBA) error) error {
	next, err := worldFrom(b)
	if err != nil {
		return err
	}
	if err := setImage(next.atlas); err != nil {
		return err
	}
	w.atlas, w.ground, w.face = next.atlas, next.ground, next.face
	w.idle, w.move, w.dash, w.swingClip, w.enemy = next.idle, next.move, next.dash, next.swingClip, next.enemy
	w.text = next.text
	if !next.text.Has(w.lang) {
		w.lang = next.text.Default()
	}
	w.next = next
	return nil
}

// takeNext makes the level and the swing of the last reload the world's, and the recording's meta
// follow the level. A scene calls it when it begins, so a running game keeps its own.
func (w *world) takeNext() {
	next := w.next
	if next == nil {
		return
	}
	w.board, w.levelJSON, w.swing = next.board, next.levelJSON, next.swing
	w.walls, w.wallAt = next.walls, next.wallAt
	w.minX, w.maxX, w.minY, w.maxY = next.minX, next.maxX, next.minY, next.maxY
	w.next = nil
	w.updateMeta()
}
