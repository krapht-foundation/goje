//go:build goje_shot

package platform

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/krapht-foundation/goje/engine"
	"github.com/krapht-foundation/goje/engine/enginetest"
	"github.com/krapht-foundation/goje/internal/platform/driver"
)

// shoot takes a screenshot instead of opening a window when GOJE_SHOT_OUT is set, so that a
// command can get a game's scene and launch image without the game's help: it builds the game's
// own main with the goje_shot tag and runs it, and Run is the one place that sees both. The
// command cmd/shot sets the variables:
//
//   - GOJE_SHOT_OUT is the PNG file to write;
//   - GOJE_SHOT_KEYS is a script for [enginetest.ParseScript];
//   - GOJE_SHOT_TICKS is the number of ticks to run, or the length of the script when 0 or unset;
//   - GOJE_SHOT_AT is a list of tick counts such as "60,120,300", in increasing order, that each
//     get a picture, named by [shotPath]; the run ends at the last one, and GOJE_SHOT_TICKS must
//     be unset;
//   - GOJE_SHOT_SCALE is the number of physical pixels to a logical one, 1 when 0 or unset.
//
// The picture is drawn by [enginetest.Raster], so it is the reference picture and not a GPU's.
// When the game turned on [Config.DevOverlay] and the script presses its key, the panel is in the
// pictures after that, with 0 for every rate and time so that a picture does not depend on the
// clock. It reports true when it handled the run, whether or not a picture was written.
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
	scale, err := envInt("GOJE_SHOT_SCALE")
	if err != nil {
		return true, err
	}
	at, err := parseAt(os.Getenv("GOJE_SHOT_AT"))
	if err != nil {
		return true, err
	}
	paths := []string{out}
	if len(at) > 0 {
		if ticks != 0 {
			return true, errors.New("goje shot: GOJE_SHOT_AT and GOJE_SHOT_TICKS cannot both be set")
		}
		paths = paths[:0]
		for _, tick := range at {
			paths = append(paths, shotPath(out, tick))
		}
	} else {
		at = []int{cmp.Or(ticks, len(script))}
	}
	inputs := make([]engine.Input, at[len(at)-1])
	copy(inputs, script) // Ticks past the script have nothing held; ticks fewer than it cut it.

	var overlay *driver.Overlay
	if config.DevOverlay != nil {
		if overlay, err = config.DevOverlay.newOverlay(); err != nil {
			return true, err
		}
		texture = overlay.Compose(texture, 0)
	}
	rt, err := engine.Start(scene)
	if err != nil {
		return true, fmt.Errorf("goje shot: %w", err)
	}
	defer func() { err = errors.Join(err, rt.Stop()) }()
	next := 0
	for tick := 0; ; tick++ {
		for next < len(at) && at[next] == tick {
			r := enginetest.NewRaster(texture, config.Width, config.Height, scale)
			if err := rt.Draw(r); err != nil {
				return true, fmt.Errorf("goje shot: draw after tick %d: %w", tick, err)
			}
			if overlay != nil {
				overlay.Still(r, rt, image.Pt(config.Width, config.Height), float64(max(scale, 1)))
			}
			if err := r.SavePNG(paths[next]); err != nil {
				return true, fmt.Errorf("goje shot: %w", err)
			}
			next++
		}
		if next == len(at) {
			return true, nil
		}
		if overlay != nil {
			overlay.Observe(inputs[tick])
		}
		if err := rt.Step(inputs[tick]); err != nil {
			return true, fmt.Errorf("goje shot: tick %d: %w", tick+1, err)
		}
	}
}

// shotStore reports whether the run is a screenshot, which keeps a game's saves in memory so that
// a picture does not depend on the developer's own files.
func shotStore() bool { return os.Getenv("GOJE_SHOT_OUT") != "" }

// shotPath is the file of the picture after tick: out with "-tick" before its extension, so that
// "shot.png" and 60 give "shot-60.png".
func shotPath(out string, tick int) string {
	ext := filepath.Ext(out)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(out, ext), tick, ext)
}

// parseAt reads a list of tick counts separated by commas, each from 0 to 2²⁴ and larger than the
// one before it, and nil when text is empty.
func parseAt(text string) ([]int, error) {
	if text == "" {
		return nil, nil
	}
	var at []int
	for field := range strings.SplitSeq(text, ",") {
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 || n > 1<<24 || len(at) > 0 && n <= at[len(at)-1] {
			return nil, fmt.Errorf(
				"goje shot: GOJE_SHOT_AT=%q is a list of increasing tick counts from 0 to %d", text, 1<<24)
		}
		at = append(at, n)
	}
	return at, nil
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
