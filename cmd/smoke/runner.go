//go:build !wasm

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// pollEvery is how often a wait asks the page for its tick.
const pollEvery = 4 * time.Millisecond

// startTimeout is how long the page may take to download, compile, and start the game.
const startTimeout = 30 * time.Second

// state is what the page's window.gojeDebug reports.
type state struct {
	Tick          uint64 `json:"tick"`
	Hash          string `json:"hash"`
	Width, Height int
}

// runner plays steps on one page. Logical pixels in steps become CSS pixels by scale, because
// the page is sized to the logical size times scale, so the canvas fills it with no margin.
type runner struct {
	c        *cdp
	errs     *consoleErrors
	timeout  time.Duration // How long one wait or one step may take.
	scale    float64
	out      string
	base     string // The address of the server, with no slash at the end.
	query    string // Added to the page's query after debug=1.
	seed     []seedOp
	baseline string            // The hash at the last hash expectation, or at the start.
	expected bool              // A hash expectation has passed.
	values   map[string]string // The last value of each key at an expectation on it, or at the start.
	valueSet map[string]bool   // The keys that an expectation has passed on.
	modifier int
	buttons  int
	touch    bool // Touch emulation is on.
}

// seedOp is a change to local storage before the game loads: set key to the text, or clear all.
type seedOp struct {
	key, value string
	clear      bool
}

const readState = `({tick: gojeDebug.tick, hash: gojeDebug.hash, width: gojeDebug.width, height: gojeDebug.height})`

func (r *runner) state(ctx context.Context) (state, error) {
	var s state
	err := r.c.evaluate(ctx, readState, &s)
	return s, err
}

// start seeds local storage, opens the page with the hook on, sizes it, and takes the first hash.
func (r *runner) start(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for _, call := range []struct {
		method string
		params any
	}{
		{"Runtime.enable", nil},
		{"Log.enable", nil},
		{"Page.enable", nil},
		// The game pauses while its page lacks focus, which a headless page never has.
		{"Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true}},
	} {
		if err := r.c.call(ctx, call.method, call.params, nil); err != nil {
			return err
		}
	}
	if err := r.seedStorage(ctx); err != nil {
		return err
	}
	url := r.base + "/?debug=1"
	if r.query != "" {
		url += "&" + r.query
	}
	if err := r.c.call(ctx, "Page.navigate", map[string]any{"url": url}, nil); err != nil {
		return err
	}
	probe, err := r.waitReady(ctx)
	if err != nil {
		return err
	}
	err = r.c.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": int(float64(probe.Width) * r.scale), "height": int(float64(probe.Height) * r.scale),
		"deviceScaleFactor": 1, "mobile": false,
	}, nil)
	if err != nil {
		return err
	}
	if waitErr := r.waitTicksIn(ctx, 2); waitErr != nil {
		return waitErr
	}
	s, err := r.state(ctx)
	r.baseline = s.Hash
	if err != nil {
		return err
	}
	r.values, err = r.readValues(ctx)
	return err
}

// seedPage is a blank page of the server's origin, where local storage can be written before the
// game's page, which would read it, has loaded.
const seedPage = "/__smoke_seed"

func (r *runner) seedStorage(ctx context.Context) error {
	if len(r.seed) == 0 {
		return nil
	}
	if err := r.c.call(
		ctx,
		"Page.navigate",
		map[string]any{"url": r.base + seedPage},
		nil,
	); err != nil {
		return err
	}
	// Navigation may still be committing: wait until the page is the seed page.
	for ready := false; !ready; {
		if err := r.c.evaluate(ctx, `location.pathname === "`+seedPage+`"`, &ready); err != nil {
			return err
		}
		if !ready {
			if err := r.sleep(ctx, 10); err != nil {
				return err
			}
		}
	}
	for _, op := range r.seed {
		script := "localStorage.clear()"
		if !op.clear {
			args, err := json.Marshal([]string{op.key, op.value})
			if err != nil {
				return fmt.Errorf("storage set %s: %w", op.key, err)
			}
			script = "localStorage.setItem(..." + string(args) + ")"
		}
		if err := r.c.evaluate(ctx, script, nil); err != nil {
			return err
		}
	}
	return nil
}

// waitReady waits until a game page that this run has not marked as old has defined the hook.
func (r *runner) waitReady(ctx context.Context) (*state, error) {
	var probe *state // Null until the game has started and the hook exists.
	for {
		if err := r.c.evaluate(
			ctx,
			`typeof gojeDebug === "object" && !window.smokeOld ? `+readState+` : null`,
			&probe,
		); err != nil {
			return nil, err
		}
		if probe != nil {
			return probe, nil
		}
		select {
		case <-ctx.Done():
			return nil, errors.New(
				"the page did not expose window.gojeDebug in " + startTimeout.String() + ": " +
					"the game must be built with a Goje release that has the debug hook and must call platform.Run" +
					errorsNote(r.errs.all()),
			)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// reload loads the page again with the same address and waits for the game to run two ticks. The
// local storage, the baselines, and the console errors so far stay.
func (r *runner) reload(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	// The old page keeps its hook until the new one commits, so mark it to tell the two apart.
	if err := r.c.evaluate(ctx, `window.smokeOld = true`, nil); err != nil {
		return err
	}
	if err := r.c.call(ctx, "Page.reload", nil, nil); err != nil {
		return err
	}
	if _, err := r.waitReady(ctx); err != nil {
		return err
	}
	return r.waitTicksIn(ctx, 2)
}

func (r *runner) sleep(ctx context.Context, ms int) error {
	select {
	case <-time.After(time.Duration(ms) * time.Millisecond):
		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait: %w", ctx.Err())
	}
}

func (r *runner) waitTicks(ctx context.Context, n int) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	return r.waitTicksIn(ctx, n)
}

func (r *runner) waitTicksIn(ctx context.Context, n int) error {
	s, err := r.state(ctx)
	if err != nil {
		return err
	}
	target := s.Tick + uint64(n) //nolint:gosec // n is a tick count of 0 to 1,000,000.
	for s.Tick < target {
		select {
		case <-ctx.Done():
			return fmt.Errorf(
				"the game stayed at tick %d, waiting for tick %d: it may have stopped or its page is hidden",
				s.Tick,
				target,
			)
		case <-time.After(pollEvery):
		}
		if s, err = r.state(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) key(ctx context.Context, k key, down bool) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	kind := "keyUp"
	if down {
		kind = "rawKeyDown"
		r.modifier |= k.modifier
	} else {
		r.modifier &^= k.modifier
	}
	return r.c.call(ctx, "Input.dispatchKeyEvent", map[string]any{
		"type":                  kind,
		"code":                  k.code,
		"key":                   k.value,
		"windowsVirtualKeyCode": k.vk,
		"modifiers":             r.modifier,
	}, nil)
}

func (r *runner) pointer(ctx context.Context, kind string, x, y float64, button string) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	switch kind {
	case "mousePressed":
		r.buttons |= buttonMask(button)
	case "mouseReleased":
		r.buttons &^= buttonMask(button)
	}
	return r.c.call(ctx, "Input.dispatchMouseEvent", map[string]any{
		"type": kind, "x": x * r.scale, "y": y * r.scale, "button": button,
		"buttons": r.buttons, "clickCount": 1, "modifiers": r.modifier,
	}, nil)
}

func buttonMask(button string) int {
	if button == "right" {
		return 2
	}
	return 1
}

func (r *runner) click(ctx context.Context, x, y float64, button string) error {
	for _, kind := range []string{"mouseMoved", "mousePressed", "", "mouseReleased"} {
		var err error
		if kind == "" {
			err = r.waitTicks(ctx, 2) // The game reads a press at a tick, so hold it past one.
		} else {
			err = r.pointer(ctx, kind, x, y, button)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// dragSteps is how many moves a drag makes, one tick apart.
const dragSteps = 8

func (r *runner) drag(ctx context.Context, x1, y1, x2, y2 float64, touch bool) error {
	if touch {
		if err := r.touchPoint(ctx, "touchStart", x1, y1); err != nil {
			return err
		}
	} else if err := r.pointer(ctx, "mouseMoved", x1, y1, "none"); err != nil {
		return err
	} else if err := r.pointer(ctx, "mousePressed", x1, y1, "left"); err != nil {
		return err
	}
	for i := 1; i <= dragSteps; i++ {
		if err := r.waitTicks(ctx, 1); err != nil {
			return err
		}
		x, y := x1+(x2-x1)*float64(i)/dragSteps, y1+(y2-y1)*float64(i)/dragSteps
		if touch {
			err := r.touchPoint(ctx, "touchMove", x, y)
			if err != nil {
				return err
			}
		} else if err := r.pointer(ctx, "mouseMoved", x, y, "left"); err != nil {
			return err
		}
	}
	if err := r.waitTicks(ctx, 1); err != nil {
		return err
	}
	if touch {
		return r.touchPoint(ctx, "touchEnd", x2, y2)
	}
	return r.pointer(ctx, "mouseReleased", x2, y2, "left")
}

func (r *runner) tap(ctx context.Context, x, y float64) error {
	if err := r.touchPoint(ctx, "touchStart", x, y); err != nil {
		return err
	}
	if err := r.waitTicks(ctx, 2); err != nil {
		return err
	}
	return r.touchPoint(ctx, "touchEnd", x, y)
}

func (r *runner) touchPoint(ctx context.Context, kind string, x, y float64) error {
	return r.touchPoints(ctx, kind, [2]float64{x, y})
}

// touchPoints sends a touch event with one finger for each point, numbered from 1. A touchEnd
// lifts every finger, so it sends none.
func (r *runner) touchPoints(ctx context.Context, kind string, at ...[2]float64) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	if !r.touch {
		if err := r.c.call(
			ctx,
			"Emulation.setTouchEmulationEnabled",
			map[string]any{"enabled": true},
			nil,
		); err != nil {
			return err
		}
		r.touch = true
	}
	points := []map[string]any{}
	if kind != "touchEnd" {
		for i, p := range at {
			points = append(points, map[string]any{"x": p[0] * r.scale, "y": p[1] * r.scale, "id": i + 1})
		}
	}
	return r.c.call(
		ctx,
		"Input.dispatchTouchEvent",
		map[string]any{"type": kind, "touchPoints": points},
		nil,
	)
}

// pinch puts two fingers on the same horizontal line, centered at the point and from apart, and
// moves them to to apart in dragSteps moves one tick apart.
func (r *runner) pinch(ctx context.Context, x, y, from, to float64) error {
	fingers := func(d float64) [][2]float64 {
		return [][2]float64{{x - d/2, y}, {x + d/2, y}}
	}
	if err := r.touchPoints(ctx, "touchStart", fingers(from)...); err != nil {
		return err
	}
	for i := 1; i <= dragSteps; i++ {
		if err := r.waitTicks(ctx, 1); err != nil {
			return err
		}
		d := from + (to-from)*float64(i)/dragSteps
		if err := r.touchPoints(ctx, "touchMove", fingers(d)...); err != nil {
			return err
		}
	}
	if err := r.waitTicks(ctx, 1); err != nil {
		return err
	}
	return r.touchPoints(ctx, "touchEnd")
}

func (r *runner) wheel(ctx context.Context, x, y, dx, dy float64) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	err := r.c.call(ctx, "Input.dispatchMouseEvent", map[string]any{
		"type": "mouseWheel", "x": x * r.scale, "y": y * r.scale, "deltaX": dx, "deltaY": dy,
		"modifiers": r.modifier,
	}, nil)
	if err != nil {
		return err
	}
	// The browser delivers a wheel event a frame or two after the call returns, and the game reads
	// it at its next tick, so a later expectation needs three ticks to see the effect.
	return r.waitTicksIn(ctx, 3)
}

// since says what a baseline is the value at.
func since(expected bool, what string) string {
	if expected {
		return "at the last " + what + " expectation"
	}
	return "when the page loaded, before any " + what + " expectation"
}

func (r *runner) expectHash(ctx context.Context, changed bool) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	s, err := r.state(ctx)
	then := since(r.expected, "hash")
	switch {
	case err != nil:
		return err
	case s.Hash == "":
		return fmt.Errorf(
			"the active scene has no state hash at tick %d (it does not implement engine.Hasher), "+
				"so there is nothing to compare", s.Tick,
		)
	case !changed && r.baseline == "":
		return fmt.Errorf(
			"the scene had no state hash %s, so the hash %s cannot equal it",
			then,
			s.Hash,
		)
	case changed && s.Hash == r.baseline:
		return fmt.Errorf("the state hash is still %s at tick %d, the same as %s", s.Hash, s.Tick, then)
	case !changed && s.Hash != r.baseline:
		return fmt.Errorf(
			"the state hash is %s at tick %d, not the %s it was %s",
			s.Hash,
			s.Tick,
			r.baseline,
			then,
		)
	}
	r.baseline, r.expected = s.Hash, true
	return nil
}

func (r *runner) expectTick(ctx context.Context, n int) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	s, err := r.state(ctx)
	if err != nil {
		return err
	}
	if s.Tick < uint64(n) { //nolint:gosec // n is a tick count of 0 to 1,000,000.
		return fmt.Errorf("the game is at tick %d, want at least %d", s.Tick, n)
	}
	return nil
}

// readValues asks the page for the values that the game publishes, nil when it publishes none.
func (r *runner) readValues(ctx context.Context) (map[string]string, error) {
	var v map[string]string
	err := r.c.evaluate(ctx, `gojeDebug.values || {}`, &v)
	return v, err
}

// value reads the current value of a key, and fails with the keys that exist when it has none.
func (r *runner) value(ctx context.Context, key string) (string, error) {
	v, err := r.readValues(ctx)
	if err != nil {
		return "", err
	}
	if got, ok := v[key]; ok {
		return got, nil
	}
	if len(v) == 0 {
		return "", errors.New("the game publishes no debug values: set platform.Config.Debug")
	}
	names := make([]string, 0, len(v))
	for k := range v {
		names = append(names, k)
	}
	slices.Sort(names)
	return "", fmt.Errorf("the game publishes no value %q, only %s", key, strings.Join(names, ", "))
}

// expectValue fails with the reason when ok rejects the value of the key.
func (r *runner) expectValue(ctx context.Context, key, reason string, ok func(string) bool) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	got, err := r.value(ctx, key)
	if err != nil {
		return err
	}
	if !ok(got) {
		return fmt.Errorf("the value of %s is %q, which %s", key, got, reason)
	}
	r.rebase(key, got)
	return nil
}

func (r *runner) expectChanged(ctx context.Context, key string, changed bool) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	got, err := r.value(ctx, key)
	if err != nil {
		return err
	}
	then := since(r.valueSet[key], key)
	before, had := r.values[key]
	switch {
	case changed && had && got == before:
		return fmt.Errorf("the value of %s is still %q, the same as %s", key, got, then)
	case !changed && !had:
		return fmt.Errorf("the game published no value %s %s, so %q is not unchanged", key, then, got)
	case !changed && got != before:
		return fmt.Errorf("the value of %s is %q, not the %q it was %s", key, got, before, then)
	}
	r.rebase(key, got)
	return nil
}

func (r *runner) rebase(key, value string) {
	if r.values == nil {
		r.values, r.valueSet = map[string]string{}, map[string]bool{}
	}
	if r.valueSet == nil {
		r.valueSet = map[string]bool{}
	}
	r.values[key], r.valueSet[key] = value, true
}

func (r *runner) expectNoErrors() error {
	if errs := r.errs.all(); len(errs) > 0 {
		return fmt.Errorf("the page logged %d error(s)%s", len(errs), errorsNote(errs))
	}
	return nil
}

func (r *runner) screenshot(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	var shot struct{ Data string }
	if err := r.c.call(
		ctx,
		"Page.captureScreenshot",
		map[string]any{"format": "png"},
		&shot,
	); err != nil {
		return err
	}
	png, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return fmt.Errorf("decode the screenshot: %w", err)
	}
	path := filepath.Join(r.out, filepath.FromSlash(name))
	//nolint:gosec // The user's own step file names the path.
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("screenshot: %w", err)
	}
	//nolint:gosec // The user's own step file names the path.
	if err := os.WriteFile(
		path,
		png,
		0o600,
	); err != nil { // #nosec G703 -- The user's step file names it.
		return fmt.Errorf("screenshot: %w", err)
	}
	return nil
}

// errorsNote lists the first few errors, for the end of a message.
func errorsNote(errs []string) string {
	const shown = 5
	var b strings.Builder
	for _, e := range errs[:min(len(errs), shown)] {
		b.WriteString("\n    " + e)
	}
	if len(errs) > shown {
		fmt.Fprintf(&b, "\n    … and %d more", len(errs)-shown)
	}
	return b.String()
}
