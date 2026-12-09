//go:build !wasm

// Command smoke plays the web build of a game in a headless browser, to check what a unit test
// cannot: that the page starts, that the keys, the mouse, and touch reach the game, and that the
// game changes state when it should. It serves the output of `goje build -target web` on a
// loopback port, drives a locally installed Chrome, Chromium, or Edge over the DevTools Protocol
// with no other dependency, and reads the tick and the state hash from window.gojeDebug, which the
// web host publishes when the address has ?debug=1. It exits with 1 at the first step that
// fails. See docs/testing.md and specs/smoke-tool-v1.md.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"
)

const usage = `usage: smoke [-web DIR] [-browser PROGRAM] [-scale N] [-out DIR] [-timeout D] STEPS.txt
DIR is the game's web build, dist/web by default, from "goje build -target web". The browser is a
Chrome, Chromium, or Edge that the system has. STEPS.txt lists what to do and what to expect:

` + stepUsage + `

exit status: 0 all steps passed, 1 a step or the browser failed, 2 a usage or step file error,
3 no browser was found.`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("smoke", flag.ContinueOnError)
	flags.SetOutput(stderr)
	web := flags.String("web", filepath.Join("dist", "web"), "the game's web build")
	program := flags.String(
		"browser",
		"",
		"Chromium-based browser to start; found automatically when empty",
	)
	scale := flags.Int("scale", 1, "CSS pixels to a logical pixel; also the size of screenshots")
	out := flags.String("out", ".", "directory for screenshots and failure.png")
	timeout := flags.Duration("timeout", 20*time.Second, "longest a wait or other step may take")
	flags.Usage = func() { say(stderr, usage+"\n") }
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 1 || *scale < 1 || *scale > 8 || *timeout <= 0 {
		flags.Usage()
		return 2
	}
	text, err := os.ReadFile(flags.Arg(0))
	if err != nil {
		say(stderr, fmt.Sprintf("smoke: %v\n", err))
		return 2
	}
	steps, err := parseSteps(bytes.NewReader(text))
	if err != nil {
		say(stderr, fmt.Sprintf("smoke: %s: %v\n%s\n", flags.Arg(0), err, stepUsage))
		return 2
	}
	for _, name := range []string{"index.html", "game.wasm"} {
		if _, statErr := os.Stat(filepath.Join(*web, name)); statErr != nil {
			say(
				stderr,
				fmt.Sprintf("smoke: %s has no %s: run `goje build -target web` first\n", *web, name),
			)
			return 2
		}
	}
	browserPath, err := findBrowser(*program)
	if err != nil {
		say(stderr, fmt.Sprintf("smoke: %v\n", err))
		return 3
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := play(ctx, steps, *web, browserPath, *out, *scale, *timeout, stdout); err != nil {
		say(stderr, fmt.Sprintf("smoke: %v\n", err))
		return 1
	}
	say(stdout, fmt.Sprintf("smoke: %d steps passed\n", len(steps)))
	return 0
}

// play serves the build, starts the browser, and runs the steps in order.
func play(
	ctx context.Context, steps []step, web, browserPath, out string, scale int,
	timeout time.Duration, stdout io.Writer,
) (err error) {
	listener, err := new(net.ListenConfig).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	server := &http.Server{
		Handler:           http.FileServer(http.Dir(web)),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if serveErr := server.Serve(listener); !errors.Is(serveErr, http.ErrServerClosed) {
			slog.Error("serve the game", "error", serveErr)
		}
	}()
	defer func() { err = errors.Join(err, server.Close()) }()

	b, err := startBrowser(ctx, browserPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, b.close()) }()
	conn, err := dialWS(ctx, b.wsURL)
	if err != nil {
		return err
	}
	errs := &consoleErrors{}
	c := newCDP(conn, errs.onEvent)
	defer func() { err = errors.Join(err, conn.close()) }()
	if err := c.attach(ctx); err != nil {
		return err
	}
	r := &runner{c: c, errs: errs, timeout: timeout, scale: float64(scale), out: out}
	if err := r.start(ctx, "http://"+listener.Addr().String()+"/?debug=1"); err != nil {
		return fmt.Errorf("start the page: %w", err)
	}
	for i, s := range steps {
		if err := s.run(ctx, r); err != nil {
			failure := filepath.Join(out, "failure.png")
			if shotErr := r.screenshot(ctx, "failure.png"); shotErr == nil {
				err = fmt.Errorf("%w\n  the page at the failure: %s", err, failure)
			}
			return fmt.Errorf("step %d, line %d, %q: %w", i+1, s.line, s.text, err)
		}
		say(stdout, fmt.Sprintf("ok   %2d  %s\n", i+1, s.text))
	}
	return nil
}

func say(w io.Writer, text string) {
	if _, err := io.WriteString(w, text); err != nil {
		slog.Error("write output", "error", err)
	}
}
