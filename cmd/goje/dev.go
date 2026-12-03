package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// exitStatus is the exit status of a game that goje dev ran. main passes it on.
type exitStatus int

func (s exitStatus) Error() string { return fmt.Sprintf("the game exited with status %d", int(s)) }

// devOptions is the parsed command line of goje dev.
type devOptions struct {
	target, assets, addr, pkg string
}

// parseDev reads and validates the arguments of goje dev. goos is the host system.
func parseDev(args []string, goos string) (devOptions, error) {
	var opts devOptions
	set := flag.NewFlagSet("goje dev", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	set.StringVar(&opts.target, "target", "web", "web or desktop")
	set.StringVar(&opts.assets, "assets", "", "assets directory; defaults to the package's assets")
	set.StringVar(&opts.addr, "addr", "127.0.0.1:8090", "loopback address of the web server")
	if err := set.Parse(args); err != nil {
		return devOptions{}, fmt.Errorf("%w: %w", errUsage, err)
	}
	switch set.NArg() {
	case 0:
		opts.pkg = "."
	case 1:
		opts.pkg = set.Arg(0)
	default:
		return devOptions{}, fmt.Errorf(
			"%w: expected at most one package, got %d",
			errUsage,
			set.NArg(),
		)
	}
	switch opts.target {
	case "web":
	case "desktop":
		if err := desktopSupported(goos); err != nil {
			return devOptions{}, err
		}
	default:
		return devOptions{}, fmt.Errorf("%w: -target %q must be web or desktop", errUsage, opts.target)
	}
	if err := checkLoopback(opts.addr); err != nil {
		return devOptions{}, err
	}
	return opts, nil
}

// checkLoopback accepts only an IP address on this machine's loopback interface and a port, so
// that the development server never listens on a network.
func checkLoopback(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("%w: -addr %q must be HOST:PORT: %w", errUsage, addr, err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.IsLoopback() {
		return fmt.Errorf("%w: -addr %q must use a loopback IP address such as 127.0.0.1 or [::1]",
			errUsage, addr)
	}
	if _, err = strconv.ParseUint(port, 10, 16); err != nil {
		return fmt.Errorf("%w: -addr %q has an invalid port", errUsage, addr)
	}
	return nil
}

// dev implements goje dev: it builds the package with the tag goje_dev and runs it on desktop, or
// serves it to a browser, with its assets read from a directory.
func dev(ctx context.Context, args []string, log io.Writer) (err error) {
	opts, err := parseDev(args, runtime.GOOS)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "goje-dev-")
	if err != nil {
		return fmt.Errorf("create build directory: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(tmp)) }()
	g, err := resolve(ctx, options{
		command: "dev", out: tmp, name: "dev", version: "0.0.0", tags: "goje_dev", pkg: opts.pkg,
		web: opts.target == "web", desktop: opts.target == "desktop",
	})
	if err != nil {
		return err
	}
	dir, err := devAssets(g.dir, opts.assets)
	if err != nil {
		return err
	}
	if !g.desktop {
		if buildErr := g.buildWeb(ctx); buildErr != nil {
			return buildErr
		}
		return serve(ctx, opts.addr, filepath.Join(tmp, "web"), dir, log)
	}
	return g.runDesktop(ctx, tmp, dir)
}

// devAssets returns the absolute assets directory: the one named, else the package directory if
// it holds the manifest, else its assets subdirectory.
func devAssets(pkgDir, chosen string) (string, error) {
	dir := chosen
	if dir == "" {
		dir = filepath.Join(pkgDir, "assets")
		if _, err := os.Stat(filepath.Join(pkgDir, "assets.json")); err == nil {
			dir = pkgDir
		}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve assets directory: %w", err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", fmt.Errorf("the assets directory %s does not exist", dir)
	}
	return dir, nil
}

// runDesktop builds the game into tmp and runs it with GOJE_ASSETS set, forwarding its status.
func (g *game) runDesktop(ctx context.Context, tmp, assetsDir string) error {
	goos, _, _ := strings.Cut(g.platform, "-")
	exe := filepath.Join(tmp, "game")
	if goos == "windows" {
		exe += ".exe"
	}
	env := []string{"CGO_ENABLED=1"}
	if goos == "darwin" {
		env = append(env, "MACOSX_DEPLOYMENT_TARGET="+minMacOS)
	}
	if err := g.goBuild(ctx, exe, goos, env...); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe) // #nosec G204 G702 -- The game that was just built.
	cmd.Env = append(os.Environ(), "GOJE_ASSETS="+assetsDir)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return nil //nolint:nilerr // An interrupt stops the game, which is how a developer ends it.
	case errors.As(err, &exit):
		return exitStatus(max(exit.ExitCode(), 1))
	}
	return fmt.Errorf("run the game: %w", err)
}

// devFiles are the files of the generic page that the development server serves. The service
// worker is left out: it would keep an old game.wasm and old assets across reloads.
var devFiles = []string{"game.wasm", "wasm_exec.js", "manifest.webmanifest", "icon-512.png"}

// devHandler serves the page in web, which holds the output of buildWeb, and the assets
// directory under /assets/. It answers only HEAD and GET and lets nothing be cached.
func devHandler(web, assets string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		// The game reads the assets location from its page's query, before it starts.
		if !r.URL.Query().Has("assets") {
			http.Redirect(w, r, "/?assets=/assets/", http.StatusFound)
			return
		}
		http.ServeFile(w, r, filepath.Join(web, "index.html"))
	})
	for _, name := range devFiles {
		mux.HandleFunc("/"+name, func(w http.ResponseWriter, r *http.Request) {
			http.ServeFile(w, r, filepath.Join(web, name))
		})
	}
	mux.Handle("/assets/", http.StripPrefix("/assets", http.FileServer(http.Dir(assets))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// serve runs the development server until ctx ends.
func serve(ctx context.Context, addr, web, assets string, log io.Writer) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	if _, err = fmt.Fprintf(
		log,
		"goje: serving http://%s/ with assets from %s\n",
		ln.Addr(),
		assets,
	); err != nil {
		return errors.Join(fmt.Errorf("write note: %w", err), ln.Close())
	}
	server := &http.Server{Handler: devHandler(web, assets), ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()
	select {
	case err = <-done:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = server.Shutdown(stop); err != nil {
		return fmt.Errorf("stop the server: %w", err)
	}
	return nil
}
