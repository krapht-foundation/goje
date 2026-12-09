//go:build !wasm

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// runFunc is what a step does.
type runFunc = func(context.Context, *runner) error

// step is one line of a step file, parsed and ready to run.
type step struct {
	line int
	text string
	run  runFunc
}

// parseSteps reads a step file. Blank lines and everything after a # are ignored. Every line is
// checked before any browser starts, so a typo fails at once and not after a minute of play.
func parseSteps(r io.Reader) ([]step, error) {
	var steps []step
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		text, _, _ := strings.Cut(sc.Text(), "#")
		fields := strings.Fields(text)
		if len(fields) == 0 {
			continue
		}
		run, err := parseStep(fields[0], fields[1:])
		if err != nil {
			return nil, fmt.Errorf("line %d: %s: %w", n, fields[0], err)
		}
		steps = append(steps, step{line: n, text: strings.Join(fields, " "), run: run})
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read the steps: %w", err)
	}
	return steps, nil
}

// stepUsage is printed after a step file error.
const stepUsage = `steps, one per line (# starts a comment); X and Y are logical pixels, TICKS are 60 to a second:
  wait N | wait Nms        wait N ticks or N milliseconds
  key NAME [TICKS]         press and release a key, holding it for TICKS ticks (2 when omitted)
  keydown NAME | keyup NAME   hold and release a key across other steps
  move X Y                 move the mouse
  click X Y [right]        press and release a mouse button
  drag X1 Y1 X2 Y2         press at 1, move to 2 over eight ticks, release
  wheel X Y DY [DX]        turn the wheel at a point; DY is in pixels, negative scrolls up; waits 3 ticks
  touch X Y [X2 Y2]        tap, or touch at 1 and drag to 2 over eight ticks
  expect-hash-changed      the state hash differs from the one at the last hash expectation
  expect-hash-equal        the state hash equals the one at the last hash expectation
  expect-no-console-error  the page has logged no error since it loaded
  screenshot FILE.png      write the page to FILE.png in the -out directory
NAME is a KeyboardEvent code or its short form: ArrowLeft, Enter, Escape, Space, KeyA or a, Digit1 or 1, F1.`

func parseStep(verb string, args []string) (runFunc, error) {
	switch verb {
	case "wait":
		if len(args) != 1 {
			return nil, errArgs("N or Nms")
		}
		if ms, ok := strings.CutSuffix(args[0], "ms"); ok {
			n, err := strconv.Atoi(ms)
			if err != nil || n < 0 {
				return nil, errArgs("N or Nms")
			}
			return func(ctx context.Context, r *runner) error { return r.sleep(ctx, n) }, nil
		}
		n, err := ticks(args[0])
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, r *runner) error { return r.waitTicks(ctx, n) }, nil
	case "key", "keydown", "keyup":
		if len(args) < 1 || len(args) > 2 || (verb != "key" && len(args) != 1) {
			return nil, errArgs("NAME [TICKS]")
		}
		k, err := lookupKey(args[0])
		if err != nil {
			return nil, err
		}
		hold := 2
		if len(args) == 2 {
			if hold, err = ticks(args[1]); err != nil {
				return nil, err
			}
		}
		switch verb {
		case "keydown":
			return func(ctx context.Context, r *runner) error { return r.key(ctx, k, true) }, nil
		case "keyup":
			return func(ctx context.Context, r *runner) error { return r.key(ctx, k, false) }, nil
		}
		return func(ctx context.Context, r *runner) error {
			if err := r.key(ctx, k, true); err != nil {
				return err
			}
			if err := r.waitTicks(ctx, hold); err != nil {
				return err
			}
			return r.key(ctx, k, false)
		}, nil
	case "move", "click", "drag", "wheel", "touch":
		return parsePointer(verb, args)
	case "expect-hash-changed", "expect-hash-equal":
		if len(args) != 0 {
			return nil, errArgs("no arguments")
		}
		return func(ctx context.Context, r *runner) error { return r.expectHash(ctx, verb == "expect-hash-changed") }, nil
	case "expect-no-console-error":
		if len(args) != 0 {
			return nil, errArgs("no arguments")
		}
		return func(_ context.Context, r *runner) error { return r.expectNoErrors() }, nil
	case "screenshot":
		if len(args) != 1 || !strings.HasSuffix(args[0], ".png") {
			return nil, errArgs("FILE.png")
		}
		return func(ctx context.Context, r *runner) error { return r.screenshot(ctx, args[0]) }, nil
	}
	return nil, errors.New("unknown step")
}

func parsePointer(verb string, args []string) (runFunc, error) {
	numbers := func(n int) ([]float64, error) {
		v := make([]float64, 0, n)
		for _, a := range args[:min(n, len(args))] {
			f, err := strconv.ParseFloat(a, 64)
			if err != nil {
				return nil, fmt.Errorf("%q is not a number", a)
			}
			v = append(v, f)
		}
		return v, nil
	}
	switch {
	case verb == "move" && len(args) == 2:
		v, err := numbers(2)
		return func(ctx context.Context, r *runner) error { return r.pointer(ctx, "mouseMoved", v[0], v[1], "none") }, err
	case verb == "click" && (len(args) == 2 || len(args) == 3 && args[2] == "right"):
		v, err := numbers(2)
		button := "left"
		if len(args) == 3 {
			button = "right"
		}
		return func(ctx context.Context, r *runner) error { return r.click(ctx, v[0], v[1], button) }, err
	case verb == "drag" && len(args) == 4:
		v, err := numbers(4)
		return func(ctx context.Context, r *runner) error { return r.drag(ctx, v[0], v[1], v[2], v[3], false) }, err
	case verb == "wheel" && (len(args) == 3 || len(args) == 4):
		v, err := numbers(4)
		if len(v) == 3 {
			v = append(v, 0)
		}
		return func(ctx context.Context, r *runner) error { return r.wheel(ctx, v[0], v[1], v[3], v[2]) }, err
	case verb == "touch" && (len(args) == 2 || len(args) == 4):
		v, err := numbers(4)
		if len(v) == 2 {
			return func(ctx context.Context, r *runner) error { return r.tap(ctx, v[0], v[1]) }, err
		}
		return func(ctx context.Context, r *runner) error { return r.drag(ctx, v[0], v[1], v[2], v[3], true) }, err
	}
	return nil, errArgs(map[string]string{
		"move": "X Y", "click": "X Y [right]", "drag": "X1 Y1 X2 Y2", "wheel": "X Y DY [DX]", "touch": "X Y [X2 Y2]",
	}[verb])
}

func errArgs(want string) error { return fmt.Errorf("want %s", want) }

// ticks reads a count of 0 to 1,000,000 ticks.
func ticks(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 1_000_000 {
		return 0, fmt.Errorf("%q is not a tick count from 0 to 1000000", s)
	}
	return n, nil
}
