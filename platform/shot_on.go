//go:build goje_shot

package platform

import (
	"fmt"
	"image"
	"os"
	"strconv"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
)

// shoot takes a screenshot instead of opening a window when GOJE_SHOT_OUT is set, so that a
// command can get a game's scene and launch image without the game's help: it builds the game's
// own main with the goje_shot tag and runs it, and Run is the one place that sees both. The
// command cmd/shot sets the variables:
//
//   - GOJE_SHOT_OUT is the PNG file to write;
//   - GOJE_SHOT_KEYS is a script for [enginetest.ParseScript];
//   - GOJE_SHOT_TICKS is the number of ticks to run, or the length of the script when 0 or unset;
//   - GOJE_SHOT_SCALE is the number of physical pixels to a logical one, 1 when 0 or unset.
//
// The picture is drawn by [enginetest.Raster], so it is the reference picture and not a GPU's.
// It reports true when it handled the run, whether or not the picture was written.
func shoot(config Config, texture *image.NRGBA, scene engine.SceneFactory) (bool, error) {
	out := os.Getenv("GOJE_SHOT_OUT")
	if out == "" {
		return false, nil
	}
	script, err := enginetest.ParseScript(os.Getenv("GOJE_SHOT_KEYS"))
	if err != nil {
		return true, fmt.Errorf("goje shot: %w", err)
	}
	ticks, err := envInt("GOJE_SHOT_TICKS")
	if err != nil {
		return true, err
	}
	if ticks == 0 {
		ticks = len(script)
	}
	scale, err := envInt("GOJE_SHOT_SCALE")
	if err != nil {
		return true, err
	}
	inputs := make([]engine.Input, ticks)
	copy(inputs, script) // Ticks past the script have nothing held; ticks fewer than it cut it.
	r, err := enginetest.Play(scene, texture, config.Width, config.Height, scale, inputs)
	if err != nil {
		return true, fmt.Errorf("goje shot: %w", err)
	}
	if err := r.SavePNG(out); err != nil {
		return true, fmt.Errorf("goje shot: %w", err)
	}
	return true, nil
}

// envInt reads a whole number from 0 to 2²⁴ from the environment, and 0 when it is unset.
func envInt(name string) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > 1<<24 {
		return 0, fmt.Errorf("goje shot: %s=%q is not a number from 0 to %d", name, v, 1<<24)
	}
	return n, nil
}
