// Package atlas stacks images into one launch image. It has no host dependencies, so
// tools such as cmd/goje can pack without linking the desktop host.
package atlas

import (
	"image"
	"image/draw"
)

// gap is the transparent rows between packed images. A quad drawn at a fractional
// scale can sample the texel just outside its source, so without a gap it would pick up
// the edge of the image above or below.
const gap = 2

// Pack stacks images top to bottom in one image and returns where each image starts, in
// the order given. The result is as wide as the widest image and just tall enough for the
// images and the gaps between them. Pack copies pixels and nothing else.
func Pack(images ...image.Image) (*image.NRGBA, []image.Point) {
	at := make([]image.Point, len(images))
	var size image.Point
	for i, img := range images {
		at[i] = image.Pt(0, size.Y)
		b := img.Bounds()
		size = image.Pt(max(size.X, b.Dx()), size.Y+b.Dy()+gap)
	}
	if len(images) > 0 {
		size.Y -= gap
	}
	atlas := image.NewNRGBA(image.Rectangle{Max: size})
	for i, img := range images {
		b := img.Bounds()
		draw.Draw(atlas, image.Rectangle{Min: at[i], Max: at[i].Add(b.Size())}, img, b.Min, draw.Src)
	}
	return atlas, at
}
