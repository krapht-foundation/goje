//go:build !wasm

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scratch writes a module with one package and a test, and returns its directory.
func scratch(t *testing.T, wantFive int) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module scratch\n\ngo 1.27.4\n",
		"x.go":   "package scratch\n\nfunc Five() int { return 5 }\n",
		"x_test.go": "package scratch\n\nimport \"testing\"\n\nfunc TestFive(t *testing.T) {\n" +
			"\tif Five() != " + string(rune('0'+wantFive)) + " {\n\t\tt.Fatal(\"Five is not what the test expects\")\n\t}\n}\n",
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestNativePassAndFail(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	var out, errs bytes.Buffer
	if code := run([]string{"-C", scratch(t, 5)}, &out, &errs); code != 0 ||
		!strings.Contains(out.String(), "native") || !strings.Contains(out.String(), "pass") {
		t.Fatalf("passing module: run = %d\n%s%s", code, out.String(), errs.String())
	}
	out.Reset()
	code := run([]string{"-C", scratch(t, 4)}, &out, &errs)
	if code != 1 || !strings.Contains(out.String(), "FAIL") ||
		!strings.Contains(out.String(), "Five is not what the test expects") {
		t.Fatalf("failing module: run = %d\n%s", code, out.String())
	}
}

func TestMissingToolsAreNamedAndFail(t *testing.T) {
	dir := scratch(t, 5)
	// An empty PATH has neither docker nor node, and the native target needs the go command, so
	// the test runs the two opt-in targets only through their own functions.
	t.Setenv("PATH", t.TempDir())
	for _, r := range []result{
		wasmTarget(t.Context(), dir, []string{"./..."}),
		amd64Target(t.Context(), dir, []byte("module m\n"), []string{"./..."}),
	} {
		if r.status != skipped || r.note == "" {
			t.Errorf("%s: %+v, want a skipped target with a reason", r.target, r)
		}
	}
	if got := wasmTarget(t.Context(), dir, nil).note; !strings.Contains(got, "Node") {
		t.Errorf("wasm note %q does not name Node", got)
	}
	if got := amd64Target(t.Context(), dir, nil, nil).note; !strings.Contains(got, "docker") {
		t.Errorf("amd64 note %q does not name docker", got)
	}
	var out bytes.Buffer
	if code := report(
		&out,
		[]result{{target: "native", status: pass}, skip("js/wasm", "no Node")},
	); code != 1 ||
		!strings.Contains(out.String(), "SKIPPED") {
		t.Errorf("a skipped target must fail the run: %d\n%s", code, out.String())
	}
}

func TestDockerSetup(t *testing.T) {
	for mod, want := range map[string]string{
		"module m\n\ngo 1.27.4\n":                     "golang:1.27.4",
		"module m\n\ngo 1.27\n\ntoolchain go1.27.9\n": "golang:1.27.9",
		"module m\n\ngo 1.27\n":                       "golang:1.27",
		"module m\n":                                  "golang:latest",
		"module m\n\ngo 1.27.4\n// toolchain go1.1\n": "golang:1.27.4",
	} {
		if got := goImage([]byte(mod)); got != want {
			t.Errorf("goImage(%q) = %s, want %s", mod, got, want)
		}
	}
	for mod, want := range map[string]string{
		"module m\n":                                       "",
		"replace example.com/a => ../a\n":                  "../a",
		"replace (\n\texample.com/a v1.0.0 => /src/a\n)\n": "/src/a",
		"replace example.com/a => example.com/b v1.2.3\n":  "",
	} {
		if got := localReplace([]byte(mod)); got != want {
			t.Errorf("localReplace(%q) = %q, want %q", mod, got, want)
		}
	}
	args := strings.Join(dockerArgs("/g", "golang:1.27.4", []string{"./a", "./b"}), " ")
	for _, want := range []string{
		"--platform linux/amd64", "-v /g:/src:ro", "GOWORK=off", "CGO_ENABLED=0",
		"golang:1.27.4 go test -count=1 ./a ./b",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("docker arguments lack %q:\n%s", want, args)
		}
	}
}

func TestUsage(t *testing.T) {
	var out, errs bytes.Buffer
	for _, args := range [][]string{{"-bogus"}, {"-timeout", "0"}, {"-C", t.TempDir()}} {
		errs.Reset()
		if code := run(args, &out, &errs); code != 2 || errs.Len() == 0 {
			t.Errorf("%v: run = %d, stderr %q", args, code, errs.String())
		}
	}
}
