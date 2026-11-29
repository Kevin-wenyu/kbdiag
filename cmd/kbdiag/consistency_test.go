package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// nextCommand matches every "kbdiag ..." a finding's next step tells the
// reader to run, literal or built with fmt.Sprintf.
var nextCommand = regexp.MustCompile(`Command:\s*(?:fmt\.Sprintf\()?"(kbdiag[^"]*)"`)

// Every verify step points at a command and flags that exist: a renamed or
// removed flag would otherwise leave findings sending people to a usage
// error (stage 7 of the polish plan).
func TestNextStepsParse(t *testing.T) {
	var files []string
	for _, dir := range []string{"../../internal/rule", "../../internal/scenario"} {
		m, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range m {
			if !strings.HasSuffix(f, "_test.go") {
				files = append(files, f)
			}
		}
	}
	found := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range nextCommand.FindAllSubmatch(src, -1) {
			found++
			line := strings.ReplaceAll(string(m[1]), "%d", "123")
			args := strings.Fields(line)[1:]
			root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
			defer cleanup()
			cmd, rest, err := root.Find(args)
			if err != nil || cmd == root {
				t.Errorf("%s: %q is not a command: %v", f, line, err)
				continue
			}
			if err := cmd.ParseFlags(rest); err != nil {
				t.Errorf("%s: %q: %v", f, line, err)
				continue
			}
			if err := cmd.ValidateArgs(cmd.Flags().Args()); err != nil {
				t.Errorf("%s: %q: %v", f, line, err)
			}
		}
	}
	if found < 5 {
		t.Fatalf("found %d next commands; the pattern no longer matches the rule code", found)
	}
}

// mention is any "kbdiag <command> [--flag ...]" inside a string literal:
// finding notes and text hints ("kbdiag locks shows who holds it") as well
// as next steps. -d <db> may come first.
var mention = regexp.MustCompile(`kbdiag (?:-d \S+ )?([a-z][a-z-]*)((?: --[a-z-]+)*)`)

// Every command and flag named in the rule, scenario and report code exists
// (stage 12 of plan 2026-09-27: text hints were not covered before).
func TestMentionedCommandsExist(t *testing.T) {
	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	found := 0
	for _, dir := range []string{"../../internal/rule", "../../internal/scenario", "../../internal/report"} {
		m, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range m {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, lit := range regexp.MustCompile("\"(?:[^\"\\\n]|\\.)*\"").FindAllString(string(src), -1) {
				for _, x := range mention.FindAllStringSubmatch(lit, -1) {
					found++
					cmd, _, err := root.Find([]string{x[1]})
					if err != nil || cmd == root || (cmd.Name() != x[1] && !slices.Contains(cmd.Aliases, x[1])) {
						t.Errorf("%s: %q names no command", f, x[0])
						continue
					}
					for _, fl := range strings.Fields(x[2]) {
						if cmd.Flag(strings.TrimPrefix(fl, "--")) == nil {
							t.Errorf("%s: %q: %s has no flag %s", f, x[0], x[1], fl)
						}
					}
				}
			}
		}
	}
	if found < 20 {
		t.Fatalf("found %d mentions; the pattern no longer matches", found)
	}
}

// commandFlags lists a command's own flags as the README spells them.
func commandFlags(c *cobra.Command) []string {
	var out []string
	c.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
		if f.Name != "help" {
			out = append(out, "--"+f.Name)
		}
	})
	sort.Strings(out)
	return out
}

// Historical flat-command tables remain executable compatibility documentation.
// The current canonical tree is asserted separately in tree_test.go.
func TestDocsListTheRealCommands(t *testing.T) {
	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	row := regexp.MustCompile("(?m)^\\| `([a-z-]+)(?: <[a-z]+>)?` \\|.*\\| *([^|]*)\\|$")
	flag := regexp.MustCompile("`(--[a-z-]+)")
	tables := 0
	var english []string
	for _, part := range strings.Split(string(readme), "\n## ") {
		if !strings.HasPrefix(part, "Commands\n") && !strings.HasPrefix(part, "命令\n") {
			continue
		}
		matches := row.FindAllStringSubmatch(part, -1)
		if len(matches) == 0 {
			continue
		}
		tables++
		var names []string
		for _, m := range matches {
			names = append(names, m[1])
			cmd, rest, err := root.Find([]string{m[1]})
			if err != nil || cmd == root || len(rest) > 0 {
				t.Errorf("README lists unknown command %s", m[1])
				continue
			}
			for _, f := range flag.FindAllStringSubmatch(m[2], -1) {
				if cmd.Flag(strings.TrimPrefix(f[1], "--")) == nil {
					t.Errorf("README %s: unknown flag %s", m[1], f[1])
				}
			}
		}
		sort.Strings(names)
		if tables == 1 {
			english = names
		} else if !slices.Equal(english, names) {
			t.Error("README English/Chinese compatibility command lists differ")
		}
	}
	if tables != 2 {
		t.Errorf("found %d README command tables, want 2", tables)
	}
	prd, err := os.ReadFile("../../docs/PRD.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(prd)
	start := strings.Index(doc, "**v0.1 命令清单**")
	if start < 0 {
		t.Fatal("PRD command table missing")
	}
	end := strings.Index(doc[start:], "开关感知")
	if end < 0 {
		t.Fatal("PRD command table end missing")
	}
	var listed []string
	for _, m := range regexp.MustCompile("(?m)^\\| `([a-z-]+)").FindAllStringSubmatch(doc[start:start+end], -1) {
		listed = append(listed, m[1])
	}
	sort.Strings(listed)
	if !slices.Equal(english, listed) {
		t.Errorf("README compatibility list %v differs from PRD %v", english, listed)
	}
}
