package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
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

func TestDiagnosticPathsForbidWriteMethods(t *testing.T) {
	files := nonTestGoFiles(t, "../../cmd/kbdiag", "../../internal/conn", "../../internal/probe")
	if len(files) < 10 {
		t.Fatalf("scanned only %d diagnostic files; path drift?", len(files))
	}
	forbiddenMethods := map[string]bool{
		"Exec":      true,
		"CopyFrom":  true,
		"SendBatch": true,
	}
	fset := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if forbiddenMethods[sel.Sel.Name] {
				pos := fset.Position(sel.Pos())
				t.Errorf("%s:%d: diagnostic code calls forbidden write method .%s()", pos.Filename, pos.Line, sel.Sel.Name)
			}
			return true
		})
	}
}

var (
	sqlWriteKeywords = map[string]bool{
		"insert": true, "update": true, "delete": true, "merge": true,
		"create": true, "alter": true, "drop": true, "truncate": true,
		"grant": true, "revoke": true, "do": true, "call": true,
		"copy": true, "vacuum": true, "analyze": true, "reindex": true,
		"cluster": true, "lock": true, "set": true, "reset": true,
		"discard": true, "prepare": true, "execute": true, "deallocate": true,
		"refresh": true,
	}
	sqlWriteFunctions = []string{
		"pg_terminate_backend", "pg_cancel_backend",
		"sys_terminate_backend", "sys_cancel_backend",
		"pg_reload_conf", "pg_rotate_logfile",
		"pg_stat_reset", "pg_stat_reset_shared", "pg_stat_reset_single_table_counters",
		"pg_create_physical_replication_slot", "pg_create_logical_replication_slot",
		"pg_drop_replication_slot", "set_config",
	}
	sqlSelectIntoRe     = regexp.MustCompile(`(?i)\bselect\b[\s\S]*?\binto\b`)
	sqlExplainAnalyzeRe = regexp.MustCompile(`(?i)\bexplain\b(?:\s*\([^)]*\banalyze\b[^)]*\)|\s+\banalyze\b)`)
)

// stripSQLCommentsAndStrings strips -- comments, /* */ comments, and '...'
// literals (handling escaped '') so SQL keyword scans ignore quoted values
// such as WHERE state = 'DELETE' or comment prose.
func stripSQLCommentsAndStrings(sql string) string {
	var b strings.Builder
	b.Grow(len(sql))
	n := len(sql)
	for i := 0; i < n; {
		if i+1 < n && sql[i] == '-' && sql[i+1] == '-' {
			i += 2
			for i < n && sql[i] != '\n' {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		if i+1 < n && sql[i] == '/' && sql[i+1] == '*' {
			i += 2
			for i+1 < n && !(sql[i] == '*' && sql[i+1] == '/') {
				i++
			}
			if i+1 < n {
				i += 2
			} else {
				i = n
			}
			b.WriteByte(' ')
			continue
		}
		if sql[i] == '\'' {
			i++
			for i < n {
				if sql[i] == '\'' {
					if i+1 < n && sql[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(" '' ")
			continue
		}
		b.WriteByte(sql[i])
		i++
	}
	return b.String()
}

// sqlTokens splits stripped SQL into lowercase word/punctuation tokens.
func sqlTokens(stripped string) []string {
	var toks []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			toks = append(toks, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}
	for i := 0; i < len(stripped); i++ {
		c := stripped[i]
		isWord := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
		if isWord {
			cur.WriteByte(c)
			continue
		}
		flush()
		if c == '(' || c == ')' || c == ';' || c == '.' {
			toks = append(toks, string(c))
		}
	}
	flush()
	return toks
}

func checkSQLWriteViolation(raw string) string {
	stripped := stripSQLCommentsAndStrings(raw)
	if sqlExplainAnalyzeRe.MatchString(stripped) {
		return "EXPLAIN ANALYZE"
	}
	if sqlSelectIntoRe.MatchString(stripped) {
		return "SELECT ... INTO"
	}

	toks := sqlTokens(stripped)
	// Check forbidden functions (including schema.func(...)).
	for i, tok := range toks {
		for _, fn := range sqlWriteFunctions {
			if tok == fn && i+1 < len(toks) && toks[i+1] == "(" {
				return fmt.Sprintf("forbidden function %s()", fn)
			}
		}
		// Statement-leading or parenthesized substatement (e.g. WITH d AS (DELETE ...)).
		// Ignore column/parameter/SQL-operator words like "set" after "(" unless it starts a statement
		// or follows ";", "as (", or starts the SQL string.
		if sqlWriteKeywords[tok] {
			prev := ""
			if i > 0 {
				prev = toks[i-1]
			}
			if i == 0 || prev == ";" || prev == "(" {
				// Allow PostgreSQL aggregate/filter "set" or "lock" when used as identifier/column,
				// e.g. "(lock)" or "set" inside non-statement parens; a real SET/LOCK statement
				// inside parens is invalid PG syntax anyway, whereas CTE writes are "(DELETE/INSERT/UPDATE ...)".
				if (prev == "(") && (tok == "set" || tok == "lock" || tok == "cluster" || tok == "analyze" || tok == "do" || tok == "execute") {
					continue
				}
				return fmt.Sprintf("forbidden SQL statement keyword %q", strings.ToUpper(tok))
			}
		}
	}
	return ""
}

func extractSQLString(expr ast.Expr) (string, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, lok := extractSQLString(e.X)
		right, rok := extractSQLString(e.Y)
		if lok && rok {
			return left + right, true
		}
		if lok {
			return left + " %s ", true
		}
		if rok {
			return " %s " + right, true
		}
		return "", false
	case *ast.CallExpr:
		if sel, ok := e.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Sprintf" && len(e.Args) > 0 {
			if s, ok := extractSQLString(e.Args[0]); ok {
				return s, true
			}
		}
	}
	return "", false
}

func TestDiagnosticSQLForbidsWrites(t *testing.T) {
	files := nonTestGoFiles(t, "../../internal/probe", "../../internal/conn")
	sqlFiles := map[string]bool{}
	fset := token.NewFileSet()

	queryCallees := map[string]bool{
		"Query": true, "QueryRow": true, "collect": true, "collectMeta": true, "queryRow": true,
	}

	for _, f := range files {
		af, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		inspectSQL := func(pos token.Pos, sqlText string) {
			sqlFiles[f] = true
			if msg := checkSQLWriteViolation(sqlText); msg != "" {
				p := fset.Position(pos)
				t.Errorf("%s:%d: SQL write violation (%s)", p.Filename, p.Line, msg)
			}
		}
		ast.Inspect(af, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.ValueSpec:
				for idx, name := range node.Names {
					low := strings.ToLower(name.Name)
					if (strings.Contains(low, "sql") || strings.Contains(low, "query")) && idx < len(node.Values) {
						if s, ok := extractSQLString(node.Values[idx]); ok {
							inspectSQL(node.Values[idx].Pos(), s)
						}
					}
				}
			case *ast.AssignStmt:
				for idx, lhs := range node.Lhs {
					ident, ok := lhs.(*ast.Ident)
					if !ok || idx >= len(node.Rhs) {
						continue
					}
					low := strings.ToLower(ident.Name)
					if strings.Contains(low, "sql") || strings.Contains(low, "query") {
						if s, ok := extractSQLString(node.Rhs[idx]); ok {
							inspectSQL(node.Rhs[idx].Pos(), s)
						}
					}
				}
			case *ast.CallExpr:
				var name string
				switch fn := node.Fun.(type) {
				case *ast.Ident:
					name = fn.Name
				case *ast.SelectorExpr:
					name = fn.Sel.Name
				}
				if queryCallees[name] {
					for _, arg := range node.Args {
						if s, ok := extractSQLString(arg); ok && strings.ContainsAny(s, " \t\n;()") {
							inspectSQL(arg.Pos(), s)
						}
					}
				}
			}
			return true
		})
	}
	if len(sqlFiles) < 25 {
		t.Fatalf("scanned SQL in only %d files (want >= 25 across internal/probe + internal/conn)", len(sqlFiles))
	}
}

func TestSQLWriteScannerDetectsViolationsAndAllowsSafeSQL(t *testing.T) {
	safe := []string{
		"SELECT pid, state FROM sys_stat_activity WHERE state <> 'DELETE'",
		"WITH x AS (SELECT 1) SELECT * FROM x -- UPDATE comment should be ignored",
		"/* DROP TABLE ignored in comment */ SELECT 'CREATE EXTENSION pg_stat_statements'",
		"SELECT coalesce(pg_get_userbyid(usesysid), '') FROM sys_shadow",
		"SHOW server_version",
	}
	for _, q := range safe {
		if v := checkSQLWriteViolation(q); v != "" {
			t.Errorf("safe SQL %q flagged as %s", q, v)
		}
	}

	unsafe := []string{
		"INSERT INTO t VALUES (1)",
		"UPDATE t SET a = 1",
		"DELETE FROM t WHERE id = 1",
		"WITH d AS (DELETE FROM t RETURNING id) SELECT * FROM d",
		"SELECT * INTO t2 FROM t1",
		"DO $$ BEGIN PERFORM 1; END $$",
		"CALL my_proc()",
		"EXPLAIN (ANALYZE true) SELECT 1",
		"SELECT pg_catalog.pg_terminate_backend(123)",
		"SELECT 1; DROP TABLE users",
		"SET default_transaction_read_only = off",
	}
	for _, q := range unsafe {
		if v := checkSQLWriteViolation(q); v == "" {
			t.Errorf("unsafe SQL %q was NOT flagged", q)
		}
	}
}
