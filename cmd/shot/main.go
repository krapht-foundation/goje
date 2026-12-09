//go:build !wasm

// Command shot plays a game headlessly with scripted keys and pointer steps and writes a PNG of
// the last frame, or of several frames, to look at a game without a window. It builds the game's
// own main package with the goje_shot tag,
// which makes platform.Run draw the scene on a software canvas instead of opening a window, and
// runs it. The game needs no change, as long as its main package calls platform.Run. The picture
// is the reference picture of enginetest.Raster, not a GPU's, and sound is not played. The game's
// platform.NewStore keeps its values in memory, so the picture does not depend on saved files.
// See docs/testing.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/krapht-foundation/goje/engine/enginetest"
)

const usage = `usage: shot [-C DIR] [-ticks N | -at N,N,...] [-keys SCRIPT] [-scale N] [-out FILE.png] [PACKAGE [GAME ARGS...]]
PACKAGE is the game's main package, "." by default, built from DIR or the working directory.
-keys is a script such as "right:30 . space:2": see enginetest.ParseScript. -ticks is the number of
ticks to play, the length of the script by default. -at is a list of increasing tick counts, such as
60,120,300, that each get a picture, named shot-60.png, shot-120.png for -out shot.png.`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// run returns 0 when the picture was written, 1 when the game could not be built or run, and 2
// for a usage error.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("shot", flag.ContinueOnError)
	flags.SetOutput(stderr)
	ticks := flags.Int("ticks", 0, "ticks to play; the length of the script when 0")
	at := flags.String("at", "", "ticks after which to write a picture, such as \"60,120,300\"")
	keys := flags.String("keys", "", "key script, such as \"right:30 . space\"")
	scale := flags.Int("scale", 1, "physical pixels to a logical pixel")
	out := flags.String("out", "shot.png", "PNG file to write")
	dir := flags.String("C", "", "directory to build the game in")
	flags.Usage = func() { say(stderr, usage+"\n") }
	if err := flags.Parse(args); err != nil {
		return 2
	}
	_, err := enginetest.ParseScript(*keys)
	ats, atErr := parseAt(*at)
	if err == nil {
		err = atErr
	}
	if err == nil && *at != "" && *ticks != 0 {
		err = errors.New("-at and -ticks cannot be used together")
	}
	if err != nil || *ticks < 0 || *ticks > 1<<24 || *scale < 1 || *scale > 16 {
		if err != nil {
			say(stderr, fmt.Sprintf("shot: %v\n", err))
		}
		flags.Usage()
		return 2
	}
	pkg, gameArgs := ".", []string(nil)
	if flags.NArg() > 0 {
		pkg, gameArgs = flags.Arg(0), flags.Args()[1:]
	}
	target, err := filepath.Abs(*out)
	if err != nil {
		say(stderr, fmt.Sprintf("shot: %v\n", err))
		return 2
	}
	// The game writes to a scratch file, so that a game that exits before it calls platform.Run
	// cannot pass for success by leaving an old picture at the target.
	tmp, err := os.MkdirTemp("", "goje-shot-")
	if err != nil {
		say(stderr, fmt.Sprintf("shot: %v\n", err))
		return 1
	}
	defer func() {
		if rmErr := os.RemoveAll(tmp); rmErr != nil {
			slog.Warn("remove scratch directory", "error", rmErr)
		}
	}()
	picture := filepath.Join(tmp, "shot.png")

	goArgs := append([]string{"run", "-tags", "goje_shot", pkg}, gameArgs...)
	cmd := exec.CommandContext(
		context.Background(),
		"go",
		goArgs...) // #nosec G204 -- The user names the game.
	cmd.Dir = *dir
	cmd.Stdout, cmd.Stderr = stderr, stderr
	cmd.Env = append(os.Environ(),
		"GOJE_SHOT_OUT="+picture, "GOJE_SHOT_KEYS="+*keys,
		"GOJE_SHOT_TICKS="+strconv.Itoa(*ticks), "GOJE_SHOT_SCALE="+strconv.Itoa(*scale),
		"GOJE_SHOT_AT="+*at)
	if _, set := os.LookupEnv("CGO_ENABLED"); !set {
		// Nothing opens a window, so the host's C code is not needed, and a build without it is faster.
		cmd.Env = append(cmd.Env, "CGO_ENABLED=0")
	}
	if rerr := cmd.Run(); rerr != nil {
		say(stderr, fmt.Sprintf("shot: go run %s: %v\n", pkg, rerr))
		return 1
	}
	// A single picture goes to the output file as it is; a list gets the tick in each name.
	sources, names := []string{picture}, []string{target}
	if len(ats) > 0 {
		sources, names = sources[:0], names[:0]
		for _, tick := range ats {
			sources, names = append(
				sources,
				withTick(picture, tick),
			), append(
				names,
				withTick(target, tick),
			)
		}
	}
	for i, name := range names {
		data, err := os.ReadFile(sources[i]) // #nosec G304 -- Our own scratch directory.
		if err != nil {
			say(stderr, "shot: the game exited without calling platform.Run, so it drew nothing\n")
			return 1
		}
		werr := os.WriteFile(name, data, 0o600) // #nosec G703 -- The user names the output file.
		if werr != nil {
			say(stderr, fmt.Sprintf("shot: %v\n", werr))
			return 1
		}
		say(stdout, fmt.Sprintf("wrote %s (%d bytes)\n", name, len(data)))
	}
	return 0
}

func say(w io.Writer, text string) {
	if _, err := io.WriteString(w, text); err != nil {
		slog.Error("write output", "error", err)
	}
}

// parseAt reads the -at list: increasing tick counts from 0 to 2²⁴ separated by commas.
func parseAt(text string) ([]int, error) {
	if text == "" {
		return nil, nil
	}
	var at []int
	for field := range strings.SplitSeq(text, ",") {
		n, err := strconv.Atoi(field)
		if err != nil || n < 0 || n > 1<<24 || len(at) > 0 && n <= at[len(at)-1] {
			return nil, fmt.Errorf("-at %q must be increasing tick counts from 0 to %d", text, 1<<24)
		}
		at = append(at, n)
	}
	return at, nil
}

// withTick puts "-tick" before the extension of a file name, the rule of platform's shot hook.
func withTick(name string, tick int) string {
	ext := filepath.Ext(name)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), tick, ext)
}
