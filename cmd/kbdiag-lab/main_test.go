package main

import (
	"strings"
	"testing"
)

func TestKingbaseSocketPath(t *testing.T) {
	got := kingbaseSocketPath("/tmp/.s.PGSQL.54321")
	if got != "/tmp/.s.KINGBASE.54321" {
		t.Fatalf("got %q", got)
	}
}

func TestParseMemAvailableMiB(t *testing.T) {
	sample := "MemTotal:        3565156 kB\nMemFree:         2400120 kB\nMemAvailable:    2560000 kB\n"
	got, err := parseMemAvailableMiB(sample)
	if err != nil || got != 2500 {
		t.Fatalf("got=(%d,%v), want (2500,nil)", got, err)
	}
	if _, err := parseMemAvailableMiB("MemTotal: 1000 kB\n"); err == nil {
		t.Fatal("expected error when MemAvailable is absent")
	}
}

func TestParseFaults(t *testing.T) {
	all, err := parseFaults("all")
	if err != nil || len(all) != len(validFaults) {
		t.Fatalf("all=(%v,%v)", all, err)
	}
	none, err := parseFaults("none")
	if err != nil || len(none) != 0 {
		t.Fatalf("none=(%v,%v)", none, err)
	}
	sub, err := parseFaults("ddl, 2pc, slot")
	if err != nil || !sub["ddl"] || !sub["2pc"] || !sub["slot"] || sub["temp"] {
		t.Fatalf("sub=(%v,%v)", sub, err)
	}
	if _, err := parseFaults("ddl,bogus"); err == nil {
		t.Fatal("expected error on unknown fault")
	}
}

func TestScaleAndOwnershipGuards(t *testing.T) {
	s, err := scalePreset("small")
	if err != nil || s.Orders != 150000 || s.Items != 300000 {
		t.Fatalf("small=%+v err=%v", s, err)
	}
	if _, err := scalePreset("huge"); err == nil {
		t.Fatal("expected error on invalid scale")
	}
	for _, owned := range []string{shopDB, crmDB, roleOrder, roleSettle, roleBI, roleMon, slotName, gidShop, gidCRM} {
		if !isLabOwned(owned) {
			t.Fatalf("%q missing %q ownership prefix", owned, labPrefix)
		}
	}
	if strings.Contains(labCleanTerminateSQL, "application_name") {
		t.Fatal("labCleanTerminateSQL must not terminate unrelated sessions by generic application_name")
	}
	for _, cond := range []string{labCleanTerminateSQL, labPrefixCondition2PC, labPrefixConditionSlots, labPrefixConditionRoles} {
		if strings.Contains(strings.ToUpper(cond), " LIKE ") {
			t.Fatalf("lab ownership predicate must use literal prefix comparison, not unescaped LIKE: %s", cond)
		}
	}
}

func TestRunCLIHelp(t *testing.T) {
	if code := runCLI([]string{"--help"}); code != 0 {
		t.Fatalf("runCLI(--help) = %d, want 0", code)
	}
}
