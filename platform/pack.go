package platform

import (
	"image"
	"image/draw"
)

// packGap is the transparent rows between packed images. A quad drawn at a fractional
// scale can sample the texel just outside its source, so without a gap it would pick up
// the edge of the image above or below.
const packGap = 2

// Pack stacks images top to bottom in one launch image for Config.Image and returns where
// each image starts, in the order given. The result is as wide as the widest image and
// just tall enough for the images and the gaps between them. A caller moves its sprite
// clips and font to the returned offsets with their InAtlas methods.
//
// Pack copies pixels and nothing else: it does not scale, rotate, or reorder.
func Pack(images ...image.Image) (*image.NRGBA, []image.Point) {
	at := make([]image.Point, len(images))
	var size image.Point
	for i, img := range images {
		at[i] = image.Pt(0, size.Y)
		b := img.Bounds()
		size = image.Pt(max(size.X, b.Dx()), size.Y+b.Dy()+packGap)
	}
	if len(images) > 0 {
		size.Y -= packGap
	}
	atlas := image.NewNRGBA(image.Rectangle{Max: size})
	for i, img := range images {
		b := img.Bounds()
		draw.Draw(atlas, image.Rectangle{Min: at[i], Max: at[i].Add(b.Size())}, img, b.Min, draw.Src)
	}
	return atlas, at
}
