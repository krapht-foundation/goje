package platform

import (
	"image"

	"github.com/krapht-foundation/goje/internal/atlas"
)

// Pack stacks images top to bottom in one launch image for Config.Image and returns where
// each image starts, in the order given. The result is as wide as the widest image and
// just tall enough for the images and the gaps between them. A caller moves its sprite
// clips and font to the returned offsets with their InAtlas methods.
//
// Pack copies pixels and nothing else: it does not scale, rotate, or reorder.
// Images need no padding of their own: the host never samples outside the source rectangle of a
// quad, so a transparent edge or cell does not show its neighbor at any window scale.
func Pack(images ...image.Image) (*image.NRGBA, []image.Point) {
	return atlas.Pack(images...)
}
