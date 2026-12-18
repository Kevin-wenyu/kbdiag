package main

import (
	"bytes"
	"encoding/json"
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

// TestDocsListTheRealCommands compares each language independently against
// visible Cobra routes, so compatibility aliases cannot satisfy the contract.
func TestDocsListTheRealCommands(t *testing.T) {
	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	var want []string
	for _, c := range root.Commands() {
		if !c.Hidden {
			want = append(want, c.Name())
		}
	}
	sort.Strings(want)
	if len(want) != 12 {
		t.Fatalf("canonical count = %d, want 12", len(want))
	}
	for _, tc := range []struct {
		file    string
		heading string
	}{
		{"../../README.md", "Commands"},
		{"../../README.zh-CN.md", "命令"},
	} {
		data, err := os.ReadFile(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		marker := "\n## " + tc.heading + "\n"
		_, section, ok := strings.Cut(string(data), marker)
		if !ok {
			t.Fatalf("%s: missing %s", tc.file, tc.heading)
		}
		section, _, _ = strings.Cut(section, "\n## ")
		var got []string
		for _, m := range regexp.MustCompile("(?m)^\\| `([a-z-]+)` \\|").FindAllStringSubmatch(section, -1) {
			got = append(got, m[1])
		}
		sort.Strings(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s %s commands %v, want %v", tc.file, tc.heading, got, want)
		}
	}
}

func TestCommandModes(t *testing.T) {
	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	want := map[string][]string{
		"triage":    {"session", "lock", "txn", "wal"},
		"inventory": {"server"},
		"both":      {"status", "sql", "space", "object", "maint", "ha", "check"},
	}
	seen := map[string]bool{}
	counts := map[string]int{}
	for _, entry := range CLIManifest(root) {
		if entry.Hidden || len(strings.Fields(entry.Path)) != 2 {
			continue
		}
		name := strings.Fields(entry.Path)[1]
		if seen[name] {
			t.Errorf("duplicate command %s", name)
		}
		seen[name] = true
		cmd, _, err := root.Find([]string{name})
		if err != nil {
			t.Fatal(err)
		}
		mode := cmd.Annotations["mode"]
		if entry.Mode != mode {
			t.Errorf("%s manifest mode = %q, want %q", name, entry.Mode, mode)
		}
		if !slices.Contains(want[mode], name) {
			t.Errorf("%s mode = %q, unexpected classification", name, mode)
		}
		counts[mode]++
		if !strings.HasSuffix(entry.Short, " ["+mode+"]") || mode == "" {
			t.Errorf("%s help lacks mode: %q", name, entry.Short)
		}
	}
	if len(commandModes) != 12 || len(seen) != 12 || counts["triage"] != 4 || counts["inventory"] != 1 || counts["both"] != 7 {
		t.Fatalf("mode coverage = %d, counts = %v; want 12, triage=4 inventory=1 both=7", len(seen), counts)
	}
	if len(root.Groups()) != 6 {
		t.Fatalf("help groups = %d, want 6", len(root.Groups()))
	}
}

// CLIManifest is generated from Cobra, including hidden compatibility paths,
// aliases, local/persistent/inherited flags, and workflow help groups.
func CLIManifest(root *cobra.Command) []ManifestCommand {
	var entries []ManifestCommand
	var walk func(*cobra.Command, bool)
	walk = func(c *cobra.Command, hidden bool) {
		hidden = hidden || c.Hidden
		flags := map[string]bool{}
		for _, fs := range []*pflag.FlagSet{c.LocalNonPersistentFlags(), c.PersistentFlags(), c.InheritedFlags()} {
			fs.VisitAll(func(f *pflag.Flag) { flags[f.Name] = true })
		}
		var names []string
		for name := range flags {
			names = append(names, name)
		}
		sort.Strings(names)

		localMap := map[string]ManifestFlag{}
		for _, fs := range []*pflag.FlagSet{c.LocalNonPersistentFlags(), c.PersistentFlags()} {
			fs.VisitAll(func(f *pflag.Flag) {
				if f.Name == "help" {
					return
				}
				localMap[f.Name] = ManifestFlag{
					Name:      f.Name,
					Shorthand: f.Shorthand,
					Type:      f.Value.Type(),
					Default:   f.DefValue,
					Usage:     f.Usage,
				}
			})
		}
		var localFlags []ManifestFlag
		for _, mf := range localMap {
			localFlags = append(localFlags, mf)
		}
		sort.Slice(localFlags, func(i, j int) bool { return localFlags[i].Name < localFlags[j].Name })

		var groups []ManifestGroup
		if c == root {
			for _, g := range root.Groups() {
				groups = append(groups, ManifestGroup{
					ID:    g.ID,
					Title: strings.TrimSuffix(g.Title, ":"),
				})
			}
		}

		entries = append(entries, ManifestCommand{
			Operations: manifestOperations(c),
			Path:       c.CommandPath(),
			Use:        c.Use,
			Short:      c.Short,
			Mode:       c.Annotations["mode"],
			Group:      c.GroupID,
			Hidden:     hidden,
			Aliases:    c.Aliases,
			Flags:      names,
			Groups:     groups,
			LocalFlags: localFlags,
		})
		for _, child := range c.Commands() {
			walk(child, hidden)
		}
	}
	walk(root, false)
	return entries
}

type ManifestGroup struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type ManifestFlag struct {
	Name      string `json:"name"`
	Shorthand string `json:"shorthand,omitempty"`
	Type      string `json:"type,omitempty"`
	Default   string `json:"default,omitempty"`
	Usage     string `json:"usage,omitempty"`
}

type ManifestCommand struct {
	Operations []string `json:"operations"`

	Path       string          `json:"path"`
	Use        string          `json:"use,omitempty"`
	Short      string          `json:"short,omitempty"`
	Mode       string          `json:"mode,omitempty"`
	Group      string          `json:"group"`
	Hidden     bool            `json:"hidden"`
	Aliases    []string        `json:"aliases"`
	Flags      []string        `json:"flags"`
	Groups     []ManifestGroup `json:"groups,omitempty"`
	LocalFlags []ManifestFlag  `json:"local_flags,omitempty"`
}

func TestCLIManifest(t *testing.T) {
	root, cleanup := newRoot(&bytes.Buffer{}, &bytes.Buffer{})
	defer cleanup()
	entries := CLIManifest(root)
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("KBDIAG_CLI_MANIFEST"); path != "" {
		if err := os.WriteFile(path, append(data, 10), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("KBDIAG_CLI_MANIFEST") == "" {
		expected, err := os.ReadFile("testdata/cli-manifest.json")
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(expected, append(data, 10)) {
			t.Fatal("CLI manifest drift: review routes/flags and regenerate with KBDIAG_CLI_MANIFEST=testdata/cli-manifest.json go test -run TestCLIManifest")
		}
	}
	for path, flags := range map[string][]string{
		"kbdiag check": {"html"}, "kbdiag object": {"schema", "all-schemas"},
		"kbdiag vacuum": {"schema", "all-schemas"}, "kbdiag freeze": {"schema", "all-schemas"},
		"kbdiag sql show": {"id", "sql-db", "sql-user"}, "kbdiag lock": {"tree", "table"},
	} {
		found := false
		for _, e := range entries {
			if e.Path == path {
				found = true
				for _, f := range flags {
					if !slices.Contains(e.Flags, f) {
						t.Errorf("%s missing %s", path, f)
					}
				}
				if path == "kbdiag lock" && !slices.Equal(e.Operations, []string{"locks"}) {
					t.Errorf("kbdiag lock operations = %v, want [locks]", e.Operations)
				}
			}
		}
		if !found {
			t.Errorf("missing manifest route %s", path)
		}
	}
}

// Operation IDs deliberately retain the v2.0 JSON vocabulary. Multiple IDs
// describe routes whose positional argument selects a different handler.
func manifestOperations(c *cobra.Command) []string {
	path := strings.TrimPrefix(c.CommandPath(), "kbdiag ")
	switch path {
	case "status sample":
		return []string{"profile"}
	case "space db", "space tablespace", "wal retention", "object partition":
		if path == "object partition" {
			return []string{"obj.partition"}
		}
		return []string{strings.ReplaceAll(path, " ", ".")}
	case "object", "object summary":
		return []string{"obj.summary"}
	case "object table":
		return []string{"obj.tables", "table"}
	case "object index":
		return []string{"obj.indexes"}
	case "object seq":
		return []string{"seq"}
	case "sql", "sql top", "top":
		return []string{"top"}
	case "sql show":
		return []string{"sql.show"}
	case "session":
		return []string{"sessions", "session"}
	case "lock", "locks":
		return []string{"locks"}
	case "server", "server summary", "inst", "inst summary":
		return []string{"inst.summary"}
	case "ha", "ha summary":
		return []string{"ha.summary"}
	case "maint", "maint summary":
		return []string{"maint.summary"}
	case "kbdiag":
		return nil
	}
	return []string{c.Name()}
}
