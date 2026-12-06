package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func nonTestGoFiles(t *testing.T, dirs ...string) []string {
	t.Helper()
	var files []string
	for _, dir := range dirs {
		matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatalf("glob %s: %v", dir, err)
		}
		for _, f := range matches {
			if !strings.HasSuffix(f, "_test.go") {
				files = append(files, f)
			}
		}
	}
	return files
}

func TestRulePackageDoesNotImportDBLayers(t *testing.T) {
	files := nonTestGoFiles(t, "../../internal/rule")
	if len(files) < 5 {
		t.Fatalf("scanned only %d files in internal/rule; path drift?", len(files))
	}
	forbiddenExact := map[string]bool{
		"github.com/Kevin-wenyu/kbdiag/internal/conn":  true,
		"github.com/Kevin-wenyu/kbdiag/internal/probe": true,
		"database/sql": true,
	}
	fset := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse imports %s: %v", f, err)
		}
		for _, imp := range af.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", f, err)
			}
			if forbiddenExact[p] || strings.HasPrefix(p, "github.com/jackc/pgx") {
				t.Errorf("%s imports forbidden package %q", f, p)
			}
		}
	}
}

func TestDiagnosticPathsForbidWriteFunctions(t *testing.T) {
	// Explicitly scope to diagnostic executable paths (exclude cmd/kbdiag-lab,
	// which legitimately cleans up test fixtures via pg_terminate_backend).
	files := nonTestGoFiles(t, "../../cmd/kbdiag", "../../internal/conn", "../../internal/probe")
	if len(files) < 10 {
		t.Fatalf("scanned only %d diagnostic files; path drift?", len(files))
	}
	forbidden := []string{
		"pg_terminate_backend",
		"pg_cancel_backend",
		"sys_terminate_backend",
		"sys_cancel_backend",
		"explain analyze",
	}
	fset := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			lower := strings.ToLower(val)
			for _, bad := range forbidden {
				if strings.Contains(lower, bad) {
					pos := fset.Position(lit.Pos())
					t.Errorf("%s:%d: diagnostic code string contains forbidden write/analyze operation %q", pos.Filename, pos.Line, bad)
				}
			}
			return true
		})
	}
}
