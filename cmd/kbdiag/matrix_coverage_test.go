package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type manifestEntry struct {
	Path   string   `json:"path"`
	Hidden bool     `json:"hidden"`
	Flags  []string `json:"flags"`
}

type matrixCase struct {
	ID            string   `json:"id"`
	Domain        string   `json:"domain"`
	CommandPath   string   `json:"command_path"`
	FlagsCovered  []string `json:"flags_covered"`
	TargetRole    string   `json:"target_role"`
	DBUser        string   `json:"db_user"`
	DBName        string   `json:"db_name"`
	Args          []string `json:"args"`
	ExpectedExits []int    `json:"expected_exits"`
	AssertContain []string `json:"assert_contains"`
	Purpose       string   `json:"purpose"`
	PurposeZh     string   `json:"purpose_zh"`
	DocRef        string   `json:"doc_ref"`
}

func TestMECECommandMatrixCoverage(t *testing.T) {
	rawManifest, err := os.ReadFile(filepath.Join("testdata", "cli-manifest.json"))
	if err != nil {
		t.Fatalf("read cli-manifest.json: %v", err)
	}
	var manifest []manifestEntry
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("unmarshal cli-manifest.json: %v", err)
	}

	rawCases, err := os.ReadFile(filepath.Join("..", "..", "e2e", "matrix", "cases.json"))
	if err != nil {
		t.Fatalf("read e2e/matrix/cases.json: %v", err)
	}
	var cases []matrixCase
	if err := json.Unmarshal(rawCases, &cases); err != nil {
		t.Fatalf("unmarshal e2e/matrix/cases.json: %v", err)
	}

	globalFlags := map[string]bool{}
	for _, m := range manifest {
		if m.Path == "kbdiag" {
			for _, f := range m.Flags {
				globalFlags[f] = true
			}
			break
		}
	}

	seenIDs := map[string]bool{}
	seenTuples := map[string]bool{}
	byPath := map[string][]matrixCase{}
	globalCovered := map[string]bool{}

	for _, c := range cases {
		if c.ID == "" || c.Domain == "" || c.CommandPath == "" || c.Purpose == "" || c.PurposeZh == "" || c.DocRef == "" || len(c.ExpectedExits) == 0 {
			t.Fatalf("incomplete matrix case: %+v", c)
		}
		if seenIDs[c.ID] {
			t.Fatalf("duplicate matrix case id: %q", c.ID)
		}
		seenIDs[c.ID] = true

		tuple := strings.Join([]string{c.CommandPath, c.TargetRole, c.DBUser, c.DBName, strings.Join(c.Args, "\x00")}, "|")
		if seenTuples[tuple] {
			t.Fatalf("duplicate MECE scenario tuple (%s): %s", c.ID, tuple)
		}
		seenTuples[tuple] = true
		byPath[c.CommandPath] = append(byPath[c.CommandPath], c)

		for _, f := range c.FlagsCovered {
			norm := strings.TrimPrefix(f, "--")
			if norm == "-W" {
				norm = "password"
			}
			globalCovered[norm] = true
		}
	}

	// Verify 100% visible command paths and every command-specific flag are covered.
	for _, m := range manifest {
		if m.Hidden {
			continue
		}
		cs := byPath[m.Path]
		if len(cs) == 0 {
			t.Errorf("visible command %q has 0 cases in e2e/matrix/cases.json", m.Path)
			continue
		}
		coveredForCmd := map[string]bool{}
		for _, c := range cs {
			for _, f := range c.FlagsCovered {
				coveredForCmd[strings.TrimPrefix(f, "--")] = true
			}
		}
		for _, f := range m.Flags {
			if m.Path == "kbdiag" {
				if !globalCovered[f] {
					t.Errorf("global flag --%s on root kbdiag is not covered in matrix", f)
				}
				continue
			}
			if globalFlags[f] {
				continue // shared global flags are tested once cleanly in Domain A cross-cutting baseline
			}
			if !coveredForCmd[f] {
				t.Errorf("command %q specific flag --%s is not covered in matrix", m.Path, f)
			}
		}
	}
}
