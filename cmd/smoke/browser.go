//go:build !wasm

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// errNoBrowser means that no Chromium-family browser was found to start.
var errNoBrowser = errors.New(
	"no Chromium-based browser found: install Chrome, Chromium, or Edge, " +
		"or name one with -browser",
)

// findBrowser returns the named program, or the first Chrome, Chromium, or Edge that the
// system has, looking at the PATH names first and the usual install places after.
func findBrowser(named string) (string, error) {
	if named != "" {
		path, err := exec.LookPath(named)
		if err != nil {
			return "", fmt.Errorf("-browser %q: %w", named, err)
		}
		return path, nil
	}
	for _, name := range []string{
		"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome",
		"microsoft-edge", "microsoft-edge-stable", "msedge",
	} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	var places []string
	switch runtime.GOOS {
	case "darwin":
		for _, app := range []string{"Google Chrome", "Chromium", "Microsoft Edge"} {
			places = append(places, "/Applications/"+app+".app/Contents/MacOS/"+app)
		}
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			root := os.Getenv(env)
			if root == "" {
				continue
			}
			places = append(places,
				filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"))
		}
	}
	for _, p := range places {
		//nolint:gosec // The paths are the fixed install places and environment roots listed above.
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p, nil
		}
	}
	return "", errNoBrowser
}

// browser is a headless browser process with a fresh profile.
type browser struct {
	cmd     *exec.Cmd
	profile string
	wsURL   string
	exited  chan struct{}
	waitErr error // How the process ended, valid once exited is closed.
}

// startBrowser runs the program headless on a free debugging port and waits until it reports
// the DevTools address in its profile directory.
func startBrowser(ctx context.Context, program string) (*browser, error) {
	profile, err := os.MkdirTemp("", "goje-smoke-")
	if err != nil {
		return nil, fmt.Errorf("make a profile directory: %w", err)
	}
	args := []string{
		"--headless=new", "--remote-debugging-port=0", "--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check", "--mute-audio", "--hide-scrollbars",
		// A page that is not in front must still run its frames, or the game's ticks stop.
		"--disable-background-timer-throttling", "--disable-renderer-backgrounding",
		"--disable-backgrounding-occluded-windows",
		// The game needs WebGL 2, which a machine without a GPU has only in software.
		"--enable-unsafe-swiftshader", "--ignore-gpu-blocklist",
	}
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		args = append(args, "--no-sandbox") // The sandbox cannot start for root, as in a container.
	}
	cmd := exec.CommandContext(
		ctx,
		program,
		append(args, "about:blank")...) // #nosec G204 -- The user's browser.
	b := &browser{cmd: cmd, profile: profile, exited: make(chan struct{})}
	if err := cmd.Start(); err != nil {
		return nil, errors.Join(err, os.RemoveAll(profile))
	}
	go func() { b.waitErr = cmd.Wait(); close(b.exited) }()
	deadline := time.After(20 * time.Second)
	for {
		// The file holds the port on the first line and the browser's path on the second.
		//nolint:gosec // A file of the temporary profile that this command made.
		if data, err := os.ReadFile(
			filepath.Join(profile, "DevToolsActivePort"),
		); err == nil {
			if port, path, ok := strings.Cut(strings.TrimSpace(string(data)), "\n"); ok {
				b.wsURL = "ws://127.0.0.1:" + port + strings.TrimSpace(path)
				return b, nil
			}
		}
		select {
		case <-b.exited:
			return nil, errors.Join(fmt.Errorf("%s exited before it was ready", program), b.close())
		case <-deadline:
			return nil, errors.Join(
				fmt.Errorf("%s did not report a debugging port in 20 seconds", program),
				b.close(),
			)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// close stops the process and deletes its profile.
func (b *browser) close() error {
	killErr := b.cmd.Process.Kill()
	if errors.Is(killErr, os.ErrProcessDone) {
		killErr = nil
	}
	<-b.exited
	// Helper processes may still be writing into the profile for a moment after the main one dies.
	var removeErr error
	for range 40 {
		if removeErr = os.RemoveAll(b.profile); removeErr == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if removeErr != nil {
		slog.Warn(
			"remove the browser profile",
			"error",
			removeErr,
		) // A leftover temp directory is no failure.
	}
	return killErr
}
