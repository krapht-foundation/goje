//go:build cgo && (darwin || linux || windows)

package main

import (
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/go-gl/glfw/v3.3/glfw"
)

const (
	toneHertz   = 440
	toneSeconds = 0.5
	sampleRate  = 48000
)

func main() {
	runtime.LockOSThread() // GLFW and OpenGL calls belong to the main thread
	seconds := flag.Float64("seconds", 20, "seconds to watch joysticks and keys before the report")
	out := flag.String("out", "goje-system-desktop.json", "file that receives the report")
	flag.Parse()
	if err := report(time.Duration(*seconds*float64(time.Second)), *out); err != nil {
		fmt.Fprintln(os.Stderr, "syscheck:", err)
		os.Exit(1)
	}
}

// report reads every fact it can, writes the JSON to standard output and to
// out, and returns an error only when it cannot write them. A fact that cannot
// be read, as on a machine without a display or sound, is null in the report.
func report(watch time.Duration, out string) error {
	r := newReport(time.Now())
	r.readSystem()
	readAudio(r)
	readWindow(r, watch)
	data, err := r.encode()
	if err != nil {
		return err
	}
	if _, err := os.Stdout.Write(data); err != nil {
		return fmt.Errorf("write standard output: %w", err)
	}
	if err := os.WriteFile(out, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", out, err)
	}
	fmt.Fprintln(os.Stderr, "syscheck: wrote", out)
	return nil
}

// readAudio lists the output devices and plays a tone. Whether it is audible is
// for the person to say; the report holds only whether the library reported an error.
func readAudio(r *Report) {
	// The backends of the desktop host: real outputs only, never miniaudio's Null.
	backends := []malgo.Backend{
		malgo.BackendWasapi, malgo.BackendDsound, malgo.BackendWinmm, malgo.BackendCoreaudio,
		malgo.BackendPulseaudio, malgo.BackendAlsa, malgo.BackendJack,
	}
	ctx, err := malgo.InitContext(backends, malgo.ContextConfig{}, nil)
	if err != nil {
		r.fail("audio", fmt.Errorf("initialize audio: %w", err))
		return
	}
	defer func() {
		if uninitErr := ctx.Uninit(); uninitErr != nil {
			r.fail("audio.shutdown", uninitErr)
		}
		ctx.Free()
	}()
	r.Audio = &Audio{}
	devices, err := ctx.Devices(malgo.Playback)
	if err != nil {
		r.fail("audio.devices", fmt.Errorf("list output devices: %w", err))
	} else {
		r.Audio.Devices = []AudioDevice{}
		for i := range devices {
			r.Audio.Devices = append(r.Audio.Devices,
				AudioDevice{Name: devices[i].Name(), Default: devices[i].IsDefault != 0})
		}
	}
	played := false
	r.Audio.TonePlayed = &played
	if err := playTone(ctx.Context); err != nil {
		r.fail("audio.tonePlayed", err)
		return
	}
	played = true
}

// playTone plays a sine of toneSeconds on the default output.
func playTone(ctx malgo.Context) error {
	config := malgo.DefaultDeviceConfig(malgo.Playback)
	config.SampleRate = sampleRate
	config.Playback.Format = malgo.FormatF32
	config.Playback.Channels = 2
	frame := 0
	device, err := malgo.InitDevice(ctx, config, malgo.DeviceCallbacks{
		Data: func(out, _ []byte, _ uint32) {
			for i := 0; i+8 <= len(out); i += 8 {
				var v float32
				if frame < toneSeconds*sampleRate {
					v = 0.2 * float32(math.Sin(2*math.Pi*toneHertz*float64(frame)/sampleRate))
				}
				frame++
				bits := math.Float32bits(v)
				binary.LittleEndian.PutUint32(out[i:], bits)
				binary.LittleEndian.PutUint32(out[i+4:], bits)
			}
		},
	})
	if err != nil {
		return fmt.Errorf("open output device: %w", err)
	}
	defer device.Uninit()
	if err := device.Start(); err != nil {
		return fmt.Errorf("start output device: %w", err)
	}
	time.Sleep(750 * time.Millisecond) // the tone and the device's own delay
	if err := device.Stop(); err != nil {
		return fmt.Errorf("stop output device: %w", err)
	}
	return nil
}

// readWindow opens a window like the desktop host's, reads the graphics strings,
// then watches joysticks and keys for watch and fills Graphics, Input, and Observed.
func readWindow(r *Report, watch time.Duration) {
	if err := glfw.Init(); err != nil {
		for _, key := range []string{"graphics", "input", "observed"} {
			r.fail(key, fmt.Errorf("initialize GLFW: %w", err))
		}
		return
	}
	defer glfw.Terminate()

	keys := []string{}
	window, err := openWindow()
	if err != nil {
		r.fail("graphics", err)
	} else {
		defer window.Destroy()
		r.Graphics = &Graphics{
			Vendor:   gl.GoStr(gl.GetString(gl.VENDOR)),
			Renderer: gl.GoStr(gl.GetString(gl.RENDERER)),
			Version:  gl.GoStr(gl.GetString(gl.VERSION)),
		}
		var samples int32
		gl.GetIntegerv(gl.SAMPLES, &samples)
		r.Graphics.Samples = int(samples)
		window.SetKeyCallback(
			func(_ *glfw.Window, key glfw.Key, _ int, a glfw.Action, _ glfw.ModifierKey) {
				if name := fmt.Sprintf(
					"glfw-%d",
					int(key),
				); a == glfw.Press &&
					!slices.Contains(keys, name) {
					keys = append(keys, name)
				}
			},
		)
	}

	t := newTracker()
	deadline := time.Now().Add(watch)
	for next := time.Now(); time.Now().Before(deadline); {
		glfw.PollEvents()
		var live []string
		for j := glfw.Joystick1; j <= glfw.JoystickLast; j++ {
			if !j.Present() {
				continue
			}
			buttons, axes := floats(j.GetButtons()), j.GetAxes()
			t.observe(int(j), j.GetName(), buttons, widen(axes))
			live = append(live, describe(j, buttons, axes))
		}
		if window != nil {
			gl.ClearColor(0.08, 0.11, 0.16, 1)
			gl.Clear(gl.COLOR_BUFFER_BIT)
			window.SwapBuffers()
			if window.ShouldClose() {
				break
			}
		}
		if time.Now().After(next) {
			next = next.Add(250 * time.Millisecond)
			fmt.Fprintf(
				os.Stderr,
				"\r%s\033[K",
				strings.Join(append(live, "keys "+strings.Join(keys, ",")), " | "),
			)
		}
		time.Sleep(10 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr)

	r.Input = &Input{Joysticks: []Joystick{}}
	for j := glfw.Joystick1; j <= glfw.JoystickLast; j++ {
		if j.Present() {
			r.Input.Joysticks = append(r.Input.Joysticks, Joystick{
				Slot: int(j), Name: j.GetName(), Standard: j.IsGamepad(),
				Buttons: len(j.GetButtons()), Axes: len(j.GetAxes()),
			})
		}
	}
	r.Observed = &Observed{Gamepads: t.gamepads(), Touch: ObservedTouch{Taps: []Tap{}}, Keys: keys}
}

// openWindow creates the OpenGL 3.3 core window of the desktop host and makes it current.
func openWindow() (*glfw.Window, error) {
	glfw.DefaultWindowHints()
	glfw.WindowHint(glfw.ContextVersionMajor, 3)
	glfw.WindowHint(glfw.ContextVersionMinor, 3)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True) // Cocoa needs it for 3.2 and up
	window, err := glfw.CreateWindow(640, 360, "Goje system check", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("create window: %w", err)
	}
	if window == nil {
		return nil, errors.New("create window: GLFW returned no window")
	}
	window.MakeContextCurrent()
	if err := gl.InitWithProcAddrFunc(glfw.GetProcAddress); err != nil {
		window.Destroy()
		return nil, fmt.Errorf("load OpenGL 3.3 core: %w", err)
	}
	return window, nil
}

func floats(actions []glfw.Action) []float64 {
	out := make([]float64, len(actions))
	for i, a := range actions {
		out[i] = float64(a)
	}
	return out
}

func widen(values []float32) []float64 {
	out := make([]float64, len(values))
	for i, v := range values {
		out[i] = float64(v)
	}
	return out
}

// describe is the live line of one joystick: its pressed buttons and its axes.
func describe(j glfw.Joystick, buttons []float64, axes []float32) string {
	var down []string
	for i, v := range buttons {
		if v != 0 {
			down = append(down, strconv.Itoa(i))
		}
	}
	a := make([]string, 0, len(axes))
	for i, v := range axes {
		a = append(a, fmt.Sprintf("%d:%+.2f", i, v))
	}
	return fmt.Sprintf(
		"pad %d %s buttons [%s] axes [%s]",
		int(j),
		j.GetName(),
		strings.Join(down, " "),
		strings.Join(a, " "),
	)
}
