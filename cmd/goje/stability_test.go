package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// tierRow is one row of the table under "## Packages" in docs/stability.md.
type tierRow struct{ path, tier string }

// parseTiers reads the first Markdown table after the "## Packages" heading. A row is
// | `path` | Tier | note |, and a path ending in /... covers that package and everything below it.
func parseTiers(doc string) ([]tierRow, error) {
	_, after, found := strings.Cut(doc, "\n## Packages\n")
	if !found {
		return nil, errors.New("no \"## Packages\" heading")
	}
	var rows []tierRow
	for line := range strings.Lines(after) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			break
		}
		if !strings.HasPrefix(line, "|") {
			if len(rows) > 0 {
				break // The table has ended.
			}
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) < 2 {
			return nil, fmt.Errorf("malformed row %q", line)
		}
		path, tier := strings.TrimSpace(cells[0]), strings.TrimSpace(cells[1])
		if !strings.HasPrefix(path, "`") || !strings.HasSuffix(path, "`") {
			continue // The header and the separator.
		}
		switch tier {
		case "Stable", "Preview", "Not covered":
		default:
			return nil, fmt.Errorf("row %q has tier %q, want Stable, Preview, or Not covered", path, tier)
		}
		rows = append(rows, tierRow{strings.Trim(path, "`"), tier})
	}
	if len(rows) == 0 {
		return nil, errors.New("the \"## Packages\" table has no rows")
	}
	return rows, nil
}

func (r tierRow) covers(pkg string) bool {
	if prefix, ok := strings.CutSuffix(r.path, "/..."); ok {
		return pkg == prefix || strings.HasPrefix(pkg, prefix+"/")
	}
	return pkg == r.path
}

// tierProblems reports every package, as a path relative to the module root, that is
// outside any internal/ directory and covered by no row or by more than one, and every non-wildcard
// row that names no package.
func tierProblems(rows []tierRow, pkgs []string) []string {
	var problems []string
	for _, pkg := range pkgs {
		if slices.Contains(strings.Split(pkg, "/"), "internal") {
			continue
		}
		var tiers []string
		for _, row := range rows {
			if row.covers(pkg) {
				tiers = append(tiers, row.tier)
			}
		}
		switch len(tiers) {
		case 0:
			problems = append(problems, pkg+" is in no tier")
		case 1:
		default:
			problems = append(problems, fmt.Sprintf("%s is listed %d times: %v", pkg, len(tiers), tiers))
		}
	}
	for _, row := range rows {
		if strings.HasSuffix(row.path, "/...") {
			continue
		}
		named := false
		for _, pkg := range pkgs {
			named = named || pkg == row.path
		}
		if !named {
			problems = append(problems, row.path+" names no package")
		}
	}
	return problems
}

func TestTierCheckerFindsEachProblem(t *testing.T) {
	doc := "# Stability\n\n## Packages\n\n| Package | Tier | Note |\n| --- | --- | --- |\n" +
		"| `engine` | Stable | |\n| `engine/fixed` | Stable | |\n| `engine/steer` | Preview | |\n" +
		"| `examples/...` | Not covered | |\n| `cmd/...` | Preview | |\n\n## Next\n\n| `ignored` | Stable | |\n"
	rows, err := parseTiers(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 || rows[0] != (tierRow{"engine", "Stable"}) ||
		rows[3] != (tierRow{"examples/...", "Not covered"}) {
		t.Fatalf("rows = %v", rows)
	}
	ok := []string{
		"engine",
		"engine/fixed",
		"engine/steer",
		"examples/hero/arena",
		"cmd/goje",
		"internal/x",
	}
	if got := tierProblems(rows, ok); len(got) != 0 {
		t.Errorf("clean table has problems: %v", got)
	}
	for _, c := range []struct {
		name string
		rows []tierRow
		pkgs []string
		want string
	}{
		{"missing", rows, append([]string{"engine/rng"}, ok...), "engine/rng is in no tier"},
		{"twice", append([]tierRow{{"engine/fixed", "Preview"}}, rows...), ok, "engine/fixed is listed 2 times"},
		{"overlap", append([]tierRow{{"cmd/goje", "Stable"}}, rows...), ok, "cmd/goje is listed 2 times"},
		{"removed", rows, []string{"engine", "engine/steer", "examples/a", "cmd/goje"}, "engine/fixed names no package"},
	} {
		got := strings.Join(tierProblems(c.rows, c.pkgs), "\n")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: problems %q lack %q", c.name, got, c.want)
		}
	}
	for _, bad := range []string{"no heading", "## Packages\n\nno table\n", "\n## Packages\n\n| `a` | Beta | |\n"} {
		if _, err := parseTiers(bad); err == nil {
			t.Errorf("parseTiers(%q) succeeded", bad)
		}
	}
}

// TestEveryPackageHasOneTier checks the repository against docs/stability.md.
func TestEveryPackageHasOneTier(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "stability.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := parseTiers(string(doc))
	if err != nil {
		t.Fatal(err)
	}
	pkgs := listPackages(t)
	for _, problem := range tierProblems(rows, pkgs) {
		t.Error(problem)
	}
}

var (
	listOnce sync.Once
	listed   []string
)

// listPackages returns the module's packages, as paths relative to the module root, for the native
// target and for the browser target. Some commands build only for the browser, so the native list
// alone would miss them. The result is cached because two tests use it.
func listPackages(t *testing.T) []string {
	t.Helper()
	listOnce.Do(func() {
		for _, goos := range []string{"", "js"} {
			cmd := exec.CommandContext(context.Background(), "go", "list", "./...")
			cmd.Dir = filepath.Join("..", "..")
			cmd.Env = append(os.Environ(), "GOWORK=off")
			if goos != "" {
				cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH=wasm")
			}
			out, listErr := cmd.Output()
			if listErr != nil {
				t.Errorf("go list (GOOS=%q): %v", goos, listErr)
			}
			for line := range strings.Lines(string(out)) {
				if rel, ok := strings.CutPrefix(
					strings.TrimSpace(line),
					gojeModule+"/",
				); ok &&
					!slices.Contains(listed, rel) {
					listed = append(listed, rel)
				}
			}
		}
	})
	return listed
}
