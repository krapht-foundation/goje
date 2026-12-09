//go:build !wasm

// Command verify runs the tests of a Goje game on every target that matters and prints one table:
// natively, under WebAssembly with the test runner of the Go toolchain, and in a linux/amd64
// container. A pinned hash that holds on all of them shows that the rules do not depend on the
// machine. The WebAssembly and container runs are opt-in. The container needs nothing from the
// Goje checkout: it mounts the game's module and runs the official golang image at the version
// of the module's go.mod. See docs/testing.md.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"
)

const usage = `usage: verify [-C DIR] [-wasm] [-amd64] [-timeout D] [PACKAGE ...]
Runs "go test -count=1" for the packages, "./..." by default, in the module at DIR or the working
directory, natively; with -wasm under GOOS=js GOARCH=wasm with Node and go_js_wasm_exec; and with
-amd64 in docker on linux/amd64. Prints one row for each target. Exit status: 0 when every
requested target passed, 1 when one failed or could not run, 2 for a usage error.`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// Results of a target. A skipped target was requested and could not run: it counts as a failure,
// because the target was not verified.
const (
	pass    = "pass"
	fail    = "FAIL"
	skipped = "SKIPPED"
)

type result struct {
	target, status, note string
	took                 time.Duration
	output               string // The output of a failed run.
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	wasm := flags.Bool("wasm", false, "also run under GOOS=js GOARCH=wasm")
	amd64 := flags.Bool("amd64", false, "also run in docker on linux/amd64")
	dir := flags.String("C", ".", "the game's module directory")
	timeout := flags.Duration("timeout", 30*time.Minute, "longest time for one target")
	flags.Usage = func() { say(stderr, usage+"\n") }
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *timeout <= 0 {
		flags.Usage()
		return 2
	}
	packages := flags.Args()
	if len(packages) == 0 {
		packages = []string{"./..."}
	}
	abs, err := filepath.Abs(*dir)
	if err != nil {
		say(stderr, fmt.Sprintf("verify: %v\n", err))
		return 2
	}
	mod, err := os.ReadFile(filepath.Join(abs, "go.mod")) // #nosec G304 -- The user's module.
	if err != nil {
		say(stderr, fmt.Sprintf("verify: %v\nRun it in a Go module, or name one with -C.\n", err))
		return 2
	}

	targets := []func(context.Context) result{
		func(ctx context.Context) result { return native(ctx, abs, packages) },
	}
	if *wasm {
		targets = append(
			targets,
			func(ctx context.Context) result { return wasmTarget(ctx, abs, packages) },
		)
	}
	if *amd64 {
		targets = append(
			targets,
			func(ctx context.Context) result { return amd64Target(ctx, abs, mod, packages) },
		)
	}
	// One target at a time: they share the machine, and the container shares a build cache.
	var results []result
	for _, target := range targets {
		ctx, cancel := context.WithTimeout(context.Background(), *timeout)
		results = append(results, target(ctx))
		cancel()
	}
	return report(stdout, results)
}

func report(w io.Writer, results []result) int {
	var table bytes.Buffer
	tw := tabwriter.NewWriter(&table, 0, 4, 2, ' ', 0)
	rows := make([]string, 1, 1+len(results))
	rows[0] = "TARGET\tRESULT\tDURATION\tNOTE"
	code := 0
	for _, r := range results {
		rows = append(
			rows,
			strings.Join(
				[]string{r.target, r.status, r.took.Round(100 * time.Millisecond).String(), r.note},
				"\t",
			),
		)
		if r.status != pass {
			code = 1
		}
	}
	_, werr := tw.Write([]byte(strings.Join(rows, "\n") + "\n"))
	if ferr := tw.Flush(); werr != nil || ferr != nil { // Writes to a buffer cannot fail.
		slog.Error("format table", "error", errors.Join(werr, ferr))
	}
	say(w, table.String())
	for _, r := range results {
		if r.output != "" {
			say(
				w,
				fmt.Sprintf("\n--- %s: the last lines of the output ---\n%s", r.target, tail(r.output, 40)),
			)
		}
	}
	return code
}

// tail returns the last n lines of text.
func tail(text string, n int) string {
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > n+1 {
		lines = lines[len(lines)-n-1:]
	}
	return strings.Join(lines, "")
}

func say(w io.Writer, text string) {
	if _, err := io.WriteString(w, text); err != nil {
		slog.Error("write output", "error", err)
	}
}

// execute runs a command in dir with extra environment variables and returns its combined output.
func execute(
	ctx context.Context,
	dir string,
	env []string,
	name string,
	args ...string,
) (string, error) {
	cmd := exec.CommandContext(
		ctx,
		name,
		args...) // #nosec G204 -- The command and its arguments are built here.
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		err = fmt.Errorf("stopped by the timeout: %w", ctx.Err())
	}
	return string(out), err
}

// finish turns the outcome of a test command into a result.
func finish(target string, start time.Time, out string, err error) result {
	r := result{target: target, status: pass, took: time.Since(start)}
	if err != nil {
		r.status, r.output, r.note = fail, out, err.Error()
	}
	return r
}

func skip(target, why string) result { return result{target: target, status: skipped, note: why} }

func native(ctx context.Context, dir string, packages []string) result {
	if _, err := exec.LookPath("go"); err != nil {
		return skip("native", "the go command is not on PATH")
	}
	start := time.Now()
	out, err := execute(ctx, dir, nil, "go", append([]string{"test", "-count=1"}, packages...)...)
	return finish("native", start, out, err)
}

// wasmTarget needs Node on PATH and the go_js_wasm_exec helper that the toolchain ships.
func wasmTarget(ctx context.Context, dir string, packages []string) result {
	const target = "js/wasm"
	if _, err := exec.LookPath("node"); err != nil {
		return skip(target, "Node is not on PATH; go_js_wasm_exec needs it to run a WebAssembly test")
	}
	root, err := execute(ctx, dir, nil, "go", "env", "GOROOT")
	if err != nil {
		return skip(target, "go env GOROOT failed: "+strings.TrimSpace(root))
	}
	helper := filepath.Join(strings.TrimSpace(root), "lib", "wasm", "go_js_wasm_exec")
	if _, serr := os.Stat(helper); serr != nil {
		return skip(target, "the toolchain has no "+helper)
	}
	start := time.Now()
	out, err := execute(ctx, dir, []string{"GOOS=js", "GOARCH=wasm"},
		"go", append([]string{"test", "-count=1", "-exec", helper}, packages...)...)
	return finish(target, start, out, err)
}

func amd64Target(ctx context.Context, dir string, mod []byte, packages []string) result {
	const target = "linux/amd64"
	if _, err := exec.LookPath("docker"); err != nil {
		return skip(target, "docker is not on PATH")
	}
	if out, err := execute(
		ctx,
		dir,
		nil,
		"docker",
		"info",
		"--format",
		"{{.ServerVersion}}",
	); err != nil {
		return skip(target, "the docker daemon is not reachable: "+firstLine(out))
	}
	if local := localReplace(mod); local != "" {
		return skip(
			target,
			"go.mod replaces a module with the local path "+local+", which the container cannot see; build against a released version to verify on linux/amd64",
		)
	}
	start := time.Now()
	out, err := execute(ctx, "", nil, "docker", dockerArgs(dir, goImage(mod), packages)...)
	return finish(target, start, out, err)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

// dockerArgs is the docker command line. The module is mounted read-only, and a named volume holds
// the build and module caches, so that a second run is fast. CGO is off because the container has
// no window system, a go.work file is ignored because its paths name directories that the container
// does not have, and the Go toolchain may download the version that go.mod asks for.
func dockerArgs(dir, image string, packages []string) []string {
	args := append(make([]string, 0, 26+len(packages)), []string{
		"run", "--rm", "--platform", "linux/amd64",
		"-v", dir + ":/src:ro", "-v", "goje-verify-cache:/cache", "-w", "/src",
		"-e", "CGO_ENABLED=0", "-e", "GOTOOLCHAIN=auto", "-e", "GOCACHE=/cache/build",
		"-e", "GOMODCACHE=/cache/mod", "-e", "GOFLAGS=-buildvcs=false", "-e", "GOWORK=off",
		image, "go", "test", "-count=1",
	}...)
	return append(args, packages...)
}

var (
	toolchainLine = regexp.MustCompile(`(?m)^toolchain\s+go(\d+(?:\.\d+)*)`)
	goLine        = regexp.MustCompile(`(?m)^go\s+(\d+(?:\.\d+)*)`)
	replaceLocal  = regexp.MustCompile(`=>\s*(\.{1,2}(?:/\S*)?|/\S*)`)
)

// goImage returns the image of the official golang repository at the version of the module: the
// toolchain line when there is one, else the go line. A go line of two numbers, "1.27", gives the
// image of the latest 1.27 release.
func goImage(mod []byte) string {
	for _, re := range []*regexp.Regexp{toolchainLine, goLine} {
		if m := re.FindSubmatch(mod); m != nil {
			return "golang:" + string(m[1])
		}
	}
	return "golang:latest"
}

// localReplace returns the first replace target of go.mod that is a path on this machine.
func localReplace(mod []byte) string {
	if m := replaceLocal.FindSubmatch(mod); m != nil {
		return string(m[1])
	}
	return ""
}
