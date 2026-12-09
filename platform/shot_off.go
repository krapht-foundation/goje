//go:build !goje_shot

package platform

import (
	"image"

	"github.com/krapht-foundation/goje/engine"
)

// shoot is the hook that a build with the goje_shot tag uses to take a headless screenshot
// instead of opening a window. Without the tag it does nothing and Run opens the host.
func shoot(Config, *image.NRGBA, engine.SceneFactory) (bool, error) { return false, nil }
