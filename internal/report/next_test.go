package report

import (
	"os/exec"
	"strings"
	"testing"
)

func TestNextIdentifiersSurviveSQLAndShellQuoting(t *testing.T) {
	for _, name := range []string{"ordinary", "Ord-Item 1", "has'quote", `has"quote`, "$(printf unsafe);--"} {
		t.Run(name, func(t *testing.T) {
			target := tableTarget("KbAdv-Mix", name)
			out, err := exec.Command("sh", "-c", "printf '%s' "+target).Output()
			if err != nil {
				t.Fatal(err)
			}
			want := `"KbAdv-Mix"."` + strings.ReplaceAll(name, `"`, `""`) + `"`
			if string(out) != want {
				t.Fatalf("shell/SQL quoting lost identity: %q != %q", out, want)
			}
			scope, safe := objScopeArgs([]string{name}, false)
			if !safe {
				t.Fatal("printable schema rejected")
			}
			out, err = exec.Command("sh", "-c", "set -- "+scope+`; printf '%s' "$2"`).Output()
			if err != nil || string(out) != name {
				t.Fatalf("schema argument lost: %q %v", out, err)
			}
		})
	}
	for _, bad := range []string{"", "control\nname", "escape\x1b", "中文"} {
		if tableTarget("public", bad) != "" {
			t.Fatalf("offered escaped target %q", bad)
		}
		if _, safe := objScopeArgs([]string{bad}, false); safe {
			t.Fatalf("offered escaped schema %q", bad)
		}
	}
}

func TestDBScopeArg(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"test", ""},
		{"kbdiag_lab_shop", " -d kbdiag_lab_shop"},
		{"app-db.1", " -d app-db.1"},
		{"my db", " -d 'my db'"},
		{"bad\ndb", ""},
		{"中文库", ""},
	}
	for _, tc := range cases {
		if got := dbScopeArg(tc.in); got != tc.want {
			t.Errorf("dbScopeArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
