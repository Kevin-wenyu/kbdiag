package probe

import (
	"slices"
	"strings"
	"testing"
)

func TestVacuumScopePredicate(t *testing.T) {
	t.Run("default excludes internal schemas only", func(t *testing.T) {
		pred, args := vacuumScopePredicate(nil, false)
		if !strings.Contains(pred, "<> all($1::text[])") || !strings.Contains(pred, `like p escape '\'`) {
			t.Fatalf("unexpected predicate: %s", pred)
		}
		if len(args) != 2 {
			t.Fatalf("expected 2 args, got %d", len(args))
		}
		exact := args[0].([]string)
		patterns := args[1].([]string)
		if !slices.Contains(patterns, `pg\_temp%`) || !slices.Contains(patterns, `pg\_toast\_temp%`) {
			t.Fatalf("expected escaped patterns, got %#v", patterns)
		}
		for _, sys := range []string{"pg_catalog", "sys_catalog", "sysmac", "sys_hm", "kdb_schedule"} {
			if !slices.Contains(exact, sys) {
				t.Errorf("default exclusions missing %s", sys)
			}
		}
		for _, user := range []string{"public", "sys_app", "kb_vac_day3"} {
			if slices.Contains(exact, user) {
				t.Errorf("user schema %s must not be in default exclusions", user)
			}
		}
	})

	t.Run("explicit schemas", func(t *testing.T) {
		pred, args := vacuumScopePredicate([]string{"app", "kb_vac_day3"}, false)
		if pred != "where s.schemaname::text = any($1::text[])" {
			t.Fatalf("unexpected predicate: %s", pred)
		}
		if len(args) != 1 || !slices.Equal(args[0].([]string), []string{"app", "kb_vac_day3"}) {
			t.Fatalf("unexpected args: %#v", args)
		}
	})

	t.Run("all schemas", func(t *testing.T) {
		pred, args := vacuumScopePredicate([]string{"ignored"}, true)
		if pred != "" || args != nil {
			t.Fatalf("expected empty predicate and nil args, got %q %#v", pred, args)
		}
	})
}
