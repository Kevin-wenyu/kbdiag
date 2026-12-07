package scenario

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestQueriesDocumentRegistersProbeIDs(t *testing.T) {
	raw, err := os.ReadFile("../../docs/queries.md")
	if err != nil {
		t.Fatal(err)
	}
	probeID := regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
	registered := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			continue
		}
		for _, id := range strings.FieldsFunc(cells[2], func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '.')
		}) {
			if probeID.MatchString(id) {
				registered[id] = true
			}
		}
	}
	ids := map[string]bool{}
	for _, dir := range []string{"../../internal/facts", "../../internal/report"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("scan %s: files=%d, err=%v", dir, len(files), err)
		}
		count := 0
		for _, path := range files {
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.CONST {
					continue
				}
				for _, spec := range gen.Specs {
					value := spec.(*ast.ValueSpec)
					for i, name := range value.Names {
						if !name.IsExported() || !strings.HasSuffix(name.Name, "ID") {
							continue
						}
						if i >= len(value.Values) {
							t.Fatalf("%s: %s must declare its probe ID explicitly", path, name.Name)
						}
						literal, ok := value.Values[i].(*ast.BasicLit)
						if !ok || literal.Kind != token.STRING {
							continue
						}
						id, err := strconv.Unquote(literal.Value)
						if err != nil {
							t.Fatal(err)
						}
						if !probeID.MatchString(id) {
							continue
						}
						count++
						ids[id] = true
						if !registered[id] {
							t.Errorf("%s: probe_id %q (%s) is not registered in docs/queries.md", path, id, name.Name)
						}
					}
				}
			}
		}
		if count == 0 {
			t.Errorf("no probe ID constants parsed from %s", dir)
		}
	}
	if len(ids) < 56 {
		t.Errorf("incomplete probe ID collection: got %d, want at least 56", len(ids))
	}
}
