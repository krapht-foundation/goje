package main

import (
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// interfaceMethods are the methods that implement a standard interface and may go without a
// comment.
var interfaceMethods = []string{"Error", "String", "Len", "Less", "Swap", "Unwrap", "Is"}

// docProblems parses the non-test Go files of the directory dir and reports, prefixed with rel,
// each documentation rule that the library package in it breaks. A command (package main) has no
// API and reports nothing. Files are parsed whatever their build constraints, so a package with
// files for one target only is checked as a whole.
func docProblems(dir, rel string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	fset := token.NewFileSet()
	byName := map[string][]*ast.File{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", name, parseErr)
		}
		byName[file.Name.Name] = append(byName[file.Name.Name], file)
	}
	seen := map[string]bool{}
	var problems []string
	add := func(format string, args ...any) {
		if msg := rel + ": " + fmt.Sprintf(format, args...); !seen[msg] {
			seen[msg] = true
			problems = append(problems, msg)
		}
	}
	for name, files := range byName {
		if name == "main" {
			continue
		}
		pkg, docErr := doc.NewFromFiles(fset, files, rel)
		if docErr != nil {
			return nil, fmt.Errorf("document %s: %w", rel, docErr)
		}
		if !hasPackagePrefix(pkg.Doc, name) {
			add("package %s has no package comment starting with \"Package %s\"", name, name)
		}
		for _, f := range pkg.Funcs {
			if f.Doc == "" {
				add("func %s has no doc comment", f.Name)
			}
		}
		valueProblems(pkg.Consts, "const", add)
		valueProblems(pkg.Vars, "var", add)
		for _, typ := range pkg.Types {
			if typ.Doc == "" {
				add("type %s has no doc comment", typ.Name)
			}
			valueProblems(typ.Consts, "const", add)
			valueProblems(typ.Vars, "var", add)
			for _, f := range typ.Funcs {
				if f.Doc == "" {
					add("func %s has no doc comment", f.Name)
				}
			}
			for _, m := range typ.Methods {
				if m.Doc == "" && !slices.Contains(interfaceMethods, m.Name) {
					add("method %s.%s has no doc comment", typ.Name, m.Name)
				}
			}
		}
	}
	slices.Sort(problems)
	return problems, nil
}

// hasPackagePrefix reports whether the comment begins "Package NAME" as a whole word.
func hasPackagePrefix(comment, name string) bool {
	rest, ok := strings.CutPrefix(comment, "Package "+name)
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_'
}

// valueProblems reports each exported name of the const or var declarations that has neither a
// group comment nor a comment on its own spec.
func valueProblems(values []*doc.Value, kind string, add func(string, ...any)) {
	for _, v := range values {
		if v.Doc != "" {
			continue
		}
		for _, spec := range v.Decl.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || vs.Doc.Text() != "" {
				continue
			}
			for _, name := range vs.Names {
				if name.IsExported() {
					add("%s %s has no doc comment", kind, name.Name)
				}
			}
		}
	}
}

// readCorpus joins the Markdown files that make a package reachable: README.md and every file
// under docs/ and specs/ of the module at root.
func readCorpus(root string) (string, error) {
	var sb strings.Builder
	add := func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		sb.Write(data)
		sb.WriteByte('\n')
		return nil
	}
	if err := add(filepath.Join(root, "README.md")); err != nil {
		return "", err
	}
	for _, dir := range []string{"docs", "specs"} {
		err := filepath.WalkDir(
			filepath.Join(root, dir),
			func(path string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
					return err
				}
				return add(path)
			},
		)
		if err != nil {
			return "", fmt.Errorf("walk %s: %w", dir, err)
		}
	}
	return sb.String(), nil
}

// reachable reports whether corpus names the package by its import path, or by its package name
// followed by a dot and an identifier.
func reachable(corpus, importPath, name string) bool {
	// The import path must end at a boundary, so that a mention of engine/fixed does not name engine.
	return regexp.MustCompile(regexp.QuoteMeta(importPath) + `($|[^\w/-])|\b` + regexp.QuoteMeta(name) + `\.[A-Za-z_]`).
		MatchString(corpus)
}

func TestDocProblemsFindsEachRule(t *testing.T) {
	write := func(files map[string]string) string {
		dir := t.TempDir()
		for name, src := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	clean := "// Package p does things.\npackage p\n\n// F does a thing.\nfunc F() {}\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // Empty means no problem.
	}{
		{"clean", map[string]string{"p.go": clean}, ""},
		{"no package comment", map[string]string{"p.go": "package p\n"}, "no package comment"},
		{"wrong first words", map[string]string{"p.go": "// Things for p.\npackage p\n"}, "no package comment"},
		{"prefix of a longer name", map[string]string{"p.go": "// Package pq does things.\npackage p\n"}, "no package comment"},
		{"func", map[string]string{"p.go": clean + "\nfunc G() {}\n"}, "func G has no doc comment"},
		{"type", map[string]string{"p.go": clean + "\ntype T int\n"}, "type T has no doc comment"},
		{"method", map[string]string{"p.go": clean + "\n// T is a type.\ntype T int\n\nfunc (T) M() {}\n"}, "method T.M has no doc comment"},
		{"constructor", map[string]string{"p.go": clean + "\n// T is a type.\ntype T int\n\nfunc NewT() T { return 0 }\n"}, "func NewT has no doc comment"},
		{"const", map[string]string{"p.go": clean + "\nconst C = 1\n"}, "const C has no doc comment"},
		{"var in a group", map[string]string{"p.go": clean + "\nvar (\n\t// A is documented.\n\tA = 1\n\tB = 2\n)\n"}, "var B has no doc comment"},
		{"typed const", map[string]string{"p.go": clean + "\n// T is a type.\ntype T int\n\nconst K T = 1\n"}, "const K has no doc comment"},
		{"group comment", map[string]string{"p.go": clean + "\n// Both are documented.\nconst (\n\tA = 1\n\tB = 2\n)\n"}, ""},
		{"spec comment", map[string]string{"p.go": clean + "\nconst (\n\t// A is documented.\n\tA = 1\n\t// B is documented.\n\tB = 2\n)\n"}, ""},
		{"unexported", map[string]string{"p.go": clean + "\nfunc g() {}\n\ntype t int\n\nfunc (t) M() {}\n"}, ""},
		{
			"interface methods",
			map[string]string{"p.go": clean + "\n// T is a type.\ntype T int\n\nfunc (T) Error() string { return \"\" }\n" +
				"func (T) String() string { return \"\" }\nfunc (T) Len() int { return 0 }\nfunc (T) Less(i, j int) bool { return false }\n" +
				"func (T) Swap(i, j int) {}\nfunc (T) Unwrap() error { return nil }\nfunc (T) Is(error) bool { return false }\n"},
			"",
		},
		{"command", map[string]string{"p.go": "package main\n\nfunc F() {}\n"}, ""},
		{"test file", map[string]string{"p.go": clean, "p_test.go": "package p\n\nfunc G() {}\n"}, ""},
		{"tagged file", map[string]string{"p.go": clean, "p_js.go": "//go:build js\n\npackage p\n\nfunc G() {}\n"}, "func G has no doc comment"},
	} {
		got, err := docProblems(write(c.files), "p")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		joined := strings.Join(got, "\n")
		switch {
		case c.want == "" && len(got) != 0, c.want != "" && !strings.Contains(joined, c.want):
			t.Errorf("%s: problems %q, want %q", c.name, joined, c.want)
		}
	}
}

func TestReachable(t *testing.T) {
	const corpus = "Import `example.com/m/engine/fixed` and call `rng.New` here."
	for _, c := range []struct {
		path, name string
		want       bool
	}{
		{"engine/fixed", "fixed", true},
		{"engine/rng", "rng", true},
		{"engine", "engine", false},
		{"engine/save", "save", false},
	} {
		if got := reachable(corpus, "example.com/m/"+c.path, c.name); got != c.want {
			t.Errorf("reachable(%s) = %v, want %v", c.path, got, c.want)
		}
	}
}

// TestPublicPackagesAreDocumented checks the Stable and Preview library packages of
// docs/stability.md for package comments and doc comments, and the Stable ones for a mention in
// the documentation.
func TestPublicPackagesAreDocumented(t *testing.T) {
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, "docs", "stability.md"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := parseTiers(string(data))
	if err != nil {
		t.Fatal(err)
	}
	corpus, err := readCorpus(root)
	if err != nil {
		t.Fatal(err)
	}
	pkgs := listPackages(t)
	for _, row := range rows {
		if row.tier == "Not covered" || strings.HasSuffix(row.path, "/...") ||
			!slices.Contains(pkgs, row.path) {
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(row.path))
		problems, docErr := docProblems(dir, row.path)
		if docErr != nil {
			t.Error(docErr)
			continue
		}
		for _, p := range problems {
			t.Error(p)
		}
		if row.tier == "Stable" && !isCommand(t, dir) &&
			!reachable(corpus, gojeModule+"/"+row.path, filepath.Base(row.path)) {
			t.Errorf("%s: Stable package is named in no file under docs/, README.md, or specs/", row.path)
		}
	}
}

// isCommand reports whether the package in dir is package main, which has no importable API.
func isCommand(t *testing.T, dir string) bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(token.NewFileSet(), f, nil, parser.PackageClauseOnly)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		return file.Name.Name == "main"
	}
	return false
}
