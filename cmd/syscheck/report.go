// Command syscheck reports what a desktop system provides to Goje: the operating
// system, the OpenGL renderer, the audio output devices, and the joysticks. It is
// the native counterpart of web/playground/system.html, and both write the same
// JSON object, the "goje-system-report" schema of specs/verification-m52.md.
//
// The report types and their rules are in this file, so that they are testable
// without a display. A fact that could not be read is null in its place and has
// an entry in Errors that names it. The report holds no name, address, account, or
// identifier of the person; it does hold the operating system version and the
// graphics renderer, which can identify a machine's model.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const (
	reportSchema  = "goje-system-report"
	reportVersion = 1
	kindDesktop   = "desktop"
)

// Report is the whole JSON object. Each group is a pointer, so that a group that
// could not be read is null. The web page writes the same keys.
type Report struct {
	Schema   string            `json:"schema"`
	Version  int               `json:"version"`
	Time     string            `json:"time"` // RFC 3339, UTC
	Kind     string            `json:"kind"` // "desktop" here, "web" in the page
	System   *System           `json:"system"`
	Graphics *Graphics         `json:"graphics"`
	Audio    *Audio            `json:"audio"`
	Input    *Input            `json:"input"`
	Observed *Observed         `json:"observed"`
	Errors   map[string]string `json:"errors"` // key (or "group.field") to the reason
}

// System is the operating system of the desktop report.
type System struct {
	OS        string  `json:"os"`
	Arch      string  `json:"arch"`
	GoVersion string  `json:"goVersion"`
	OSVersion *string `json:"osVersion"`
}

// Graphics is the OpenGL context of the desktop report.
type Graphics struct {
	Vendor   string `json:"vendor"`
	Renderer string `json:"renderer"`
	Version  string `json:"version"`
	Samples  int    `json:"samples"` // of the default framebuffer
}

// Audio lists the output devices and whether the test tone played.
type Audio struct {
	Devices    []AudioDevice `json:"devices"`
	TonePlayed *bool         `json:"tonePlayed"` // no error was reported; the ear decides the rest
}

// AudioDevice is one output device that the audio library lists.
type AudioDevice struct {
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// Input lists the joysticks that the window library reports.
type Input struct {
	Joysticks []Joystick `json:"joysticks"`
}

// Joystick is one present joystick. Standard is the window library's gamepad
// mapping, which the engine needs to treat the device as a gamepad.
type Joystick struct {
	Slot     int    `json:"slot"`
	Name     string `json:"name"`
	Standard bool   `json:"standard"`
	Buttons  int    `json:"buttons"`
	Axes     int    `json:"axes"`
}

// Observed is what a person did during the run.
type Observed struct {
	Gamepads []ObservedPad `json:"gamepads"`
	Touch    ObservedTouch `json:"touch"` // always empty on the desktop
	Keys     []string      `json:"keys"`  // "glfw-<key number>" on the desktop
}

// ObservedPad lists the buttons and axes of one gamepad that moved.
type ObservedPad struct {
	Index   int       `json:"index"`
	ID      string    `json:"id"`
	Buttons []Extreme `json:"buttons"`
	Axes    []Extreme `json:"axes"`
}

// Extreme is the smallest and the largest value that one button or axis had.
type Extreme struct {
	Index int     `json:"index"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
}

// ObservedTouch is the touch input seen: the most simultaneous points and each tap
// as fractions of the canvas.
type ObservedTouch struct {
	MaxPoints int   `json:"maxPoints"`
	Taps      []Tap `json:"taps"`
}

// Tap is the position of one tap in canvas fractions, from 0 to 1.
type Tap struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// newReport starts a report whose groups are all null until they are read.
func newReport(now time.Time) *Report {
	return &Report{
		Schema:  reportSchema,
		Version: reportVersion,
		Time:    now.UTC().Format(time.RFC3339),
		Kind:    kindDesktop,
		Errors:  map[string]string{},
	}
}

// fail records why the named key could not be read.
func (r *Report) fail(key string, err error) { r.Errors[key] = err.Error() }

// encode renders the report as indented JSON with a final newline.
func (r *Report) encode() ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetIndent("", "  ")
	if err := e.Encode(r); err != nil {
		return nil, fmt.Errorf("encode report: %w", err)
	}
	return b.Bytes(), nil
}

// readSystem fills System. An operating system version that cannot be read is null.
func (r *Report) readSystem() {
	r.System = &System{OS: runtime.GOOS, Arch: runtime.GOARCH, GoVersion: runtime.Version()}
	v, err := osVersion()
	if err != nil {
		r.fail("system.osVersion", err)
		return
	}
	r.System.OSVersion = &v
}

// osVersion asks the operating system for its version with what it ships.
func osVersion() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return run("sw_vers", "-productVersion")
	case "windows":
		return run("cmd", "/c", "ver")
	default:
		data, err := os.ReadFile("/etc/os-release")
		if err != nil {
			return "", fmt.Errorf("read os-release: %w", err)
		}
		return osReleaseName(string(data))
	}
}

func run(name string, args ...string) (string, error) {
	// The callers pass fixed commands.
	cmd := exec.CommandContext(context.Background(), name, args...) //nolint:gosec // G204
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("run %s: %w", name, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// osReleaseName returns PRETTY_NAME of an os-release file.
func osReleaseName(content string) (string, error) {
	for line := range strings.SplitSeq(content, "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(v, `"'`), nil
		}
	}
	return "", errors.New("os-release has no PRETTY_NAME")
}

// tracker accumulates, for each gamepad, the buttons and axes that moved and
// their extremes. A control that never left its first value is not reported.
type tracker struct{ pads map[int]*padTrack }

type padTrack struct {
	id            string
	buttons, axes []span
}

type span struct{ min, max float64 }

func newTracker() *tracker { return &tracker{pads: map[int]*padTrack{}} }

// observe records one sample of the gamepad at index.
func (t *tracker) observe(index int, id string, buttons, axes []float64) {
	p := t.pads[index]
	if p == nil {
		p = &padTrack{}
		t.pads[index] = p
	}
	p.id = id
	p.buttons = extend(p.buttons, buttons)
	p.axes = extend(p.axes, axes)
}

func extend(spans []span, values []float64) []span {
	for i, v := range values {
		if i == len(spans) {
			spans = append(spans, span{min: v, max: v})
		}
		spans[i].min = min(spans[i].min, v)
		spans[i].max = max(spans[i].max, v)
	}
	return spans
}

// gamepads lists the pads with at least one control that moved, by index.
func (t *tracker) gamepads() []ObservedPad {
	pads := []ObservedPad{}
	for index := range 64 {
		p := t.pads[index]
		if p == nil {
			continue
		}
		pad := ObservedPad{Index: index, ID: p.id, Buttons: moved(p.buttons), Axes: moved(p.axes)}
		if len(pad.Buttons)+len(pad.Axes) > 0 {
			pads = append(pads, pad)
		}
	}
	return pads
}

func moved(spans []span) []Extreme {
	out := []Extreme{}
	for i, s := range spans {
		if s.min != s.max {
			out = append(out, Extreme{Index: i, Min: s.min, Max: s.max})
		}
	}
	return out
}
