package daycycle

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestPackageUsesNoFloatsClocksOrRandomness keeps the claim of the package comment true: the
// package imports a few standard packages, never reads the wall clock or a random number, and
// holds no float. A float on the path of a hash could differ between targets.
func TestPackageUsesNoFloatsClocksOrRandomness(t *testing.T) {
	allowed := map[string]bool{
		`"encoding/binary"`: true,
		`"errors"`:          true,
		`"image/color"`:     true,
		`"math"`:            true,
		`"strconv"`:         true,
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range f.Imports {
			if !allowed[spec.Path.Value] {
				t.Errorf("%s imports %s", name, spec.Path.Value)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if n.Name == "float32" || n.Name == "float64" {
					t.Errorf("%s uses %s", name, n.Name)
				}
			case *ast.SelectorExpr:
				// The package math is imported for the limits of the integers and nothing else.
				if id, ok := n.X.(*ast.Ident); ok && id.Name == "math" &&
					!strings.HasPrefix(n.Sel.Name, "Max") {
					t.Errorf("%s calls math.%s", name, n.Sel.Name)
				}
			}
			return true
		})
	}
}
