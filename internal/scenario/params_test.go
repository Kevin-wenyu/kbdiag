package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

// paramsFacts rebuilds params.changed from the stage 0 capture of every
// non-default row, keeping what the probe keeps.
func paramsFacts(t *testing.T, name string) facts.ParamsChanged {
	t.Helper()
	p := facts.ParamsChanged{Status: facts.StatusOK}
	for _, m := range loadKsql(t, name).rows {
		pending := kBool(m["pending_restart"])
		if !pending {
			switch *m["source"] {
			case "default", "override", "client", "session":
				continue
			}
		}
		var line *int32
		if n := kI64(t, m["sourceline"]); n != nil {
			x := int32(*n)
			line = &x
		}
		p.Rows = append(p.Rows, facts.Param{Name: *m["name"], Setting: m["setting"], Unit: m["unit"], Source: *m["source"], Sourcefile: m["sourcefile"],
			Sourceline: line, BootVal: m["boot_val"], ResetVal: m["reset_val"], Context: *m["context"], PendingRestart: kBool(m["pending_restart"])})
	}
	return p
}

func TestParamsText(t *testing.T) {
	rep := Params(v02Context("primary", "system", "local"), paramsFacts(t, "params_node1_sys_nondefault"))
	assertGolden(t, "params_primary", rep)
	if rep.Verdict != rule.VerdictOK {
		t.Errorf("verdict = %s", rep.Verdict)
	}
	rep = Params(v02Context("primary", "kbdiag_ro", "remote"), paramsFacts(t, "params_node1_ro_nondefault"))
	assertGolden(t, "params_ro", rep)
	if rep.Verdict != rule.VerdictUNKNOWN {
		t.Errorf("verdict = %s", rep.Verdict)
	}
}

// A change waiting for a restart, a per-database and a per-role setting,
// an empty value, a hostile value, and a probe that failed.
func TestParamsTextEdges(t *testing.T) {
	file, line := "/home/kingbase/data/kingbase.auto.conf", int32(9)
	p := facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{
		{Name: "max_connections", Setting: str("100"), Source: "configuration file", Sourcefile: &file, Sourceline: &line, Context: "kingbase", PendingRestart: true},
		{Name: "search_path", Setting: str("app, public"), Source: "database", Context: "user"},
		{Name: "work_mem", Setting: str("65536"), Unit: str("kB"), Source: "user", Context: "user"},
		{Name: "application_name", Setting: str(""), Source: "environment variable", Context: "user"},
		{Name: "log_line_prefix", Setting: str("%t \x1b[31m"), Source: "command line", Context: "sighup"},
	}}
	rep := Params(v02Context("primary", "system", "local"), p)
	assertGolden(t, "params_edges", rep)
	if rep.Verdict != rule.VerdictWARN || len(rep.Findings) != 1 {
		t.Errorf("verdict=%s findings=%d", rep.Verdict, len(rep.Findings))
	}
	if rep := Params(v02Context("primary", "system", "local"), facts.ParamsChanged{Status: facts.StatusError, Reason: "XX000: boom"}); rep.Verdict != rule.VerdictUNKNOWN {
		t.Errorf("verdict=%s", rep.Verdict)
	}
}

func TestParamsTwoFindingsLongValueRestrictedAnd80Cols(t *testing.T) {
	t.Setenv("COLUMNS", "80")
	file1, line1 := "/data/kingbase/data/kingbase.conf", int32(12)
	file2, line2 := "/data/kingbase/data/kingbase.auto.conf", int32(4)
	longLibs := "plugin_alpha, plugin_beta, plugin_gamma, plugin_delta, plugin_epsilon_tail_marker"
	p := facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{
		{Name: "shared_preload_libraries", Setting: &longLibs, Source: "configuration file", Sourcefile: &file1, Sourceline: &line1, Context: "kingbase", PendingRestart: true},
		{Name: "max_connections", Setting: str("200"), Source: "configuration file", Sourcefile: &file2, Sourceline: &line2, Context: "kingbase", PendingRestart: true},
	}}
	rep := Params(v02Context("primary", "system", "local"), p)
	var buf bytes.Buffer
	if err := rep.WriteText(&buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "ALTER SYSTEM SET") || !strings.Contains(out, "boot_val") || !strings.Contains(out, "reset_val") {
		t.Fatal(out)
	}
	joined := strings.NewReplacer("\n    ", "", "\n  ", "").Replace(out)
	if !strings.Contains(joined, "plugin_epsilon_tail_marker") {
		t.Errorf("long value tail clipped in:\n%s", out)
	}
	if !strings.Contains(joined, "where name = 'shared_preload_libraries'") || !strings.Contains(joined, "where name = 'max_connections'") {
		t.Errorf("missing verification for second pending parameter in:\n%s", out)
	}
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if len(line) > 80 {
			t.Errorf("line exceeds 80 cols (%d): %q", len(line), line)
		}
	}

	restrictedRep := Params(v02Context("primary", "kbdiag_ro", "local"), facts.ParamsChanged{Status: facts.StatusOK, Restricted: true})
	if text := adversarialText(t, restrictedRep); !strings.Contains(text, "limited privileges") || strings.Contains(text, "masked=0") {
		t.Fatal(text)
	}
	if restrictedRep.Verdict != rule.VerdictUNKNOWN || len(restrictedRep.Redacted) == 0 {
		t.Errorf("expected UNKNOWN + Redacted for restricted empty params, got verdict=%s redacted=%+v", restrictedRep.Verdict, restrictedRep.Redacted)
	}
}

func TestParamsCredentialsAllOutputs(t *testing.T) {
	secret := `PGPASSWORD=supersecret PGPASSWORD=plain"TAILSECRET" ksql 'host=db password=secret123' password=first;SECRETTAIL postgresql://:URISECRET@host/db?password=QPARAMSECRET&%70assword=PCTSECRET&sslmode=require`
	conninfo := "host=db password=first&AMPSECRET|PIPESECRET`BTSECRET port=54321"
	uriConn := "host=db password=https://URIVALSECRET password='https://QURISECRET' port=54321"
	quotedConn := `'host=db password=QOUTER1' host2='ok1' "host=db password='QOUTER2'" host2="ok2" sh -c 'PGPASSWORD="HEAD TAILSECRET" ksql'`
	uriChain := "curl https://backup.example/ping;PGPASSWORD=SHELLSEMI curl https://backup.example/ping|PGPASSWORD=SHELLPIPE curl https://backup.example/ping&PGPASSWORD=SHELLAMP curl https://backup.example/ping`PGPASSWORD=SHELLBT ksql 'postgresql://u:UAMP&TAIL@db/app' 'postgresql://u:USEMI;TAIL@db/app'"
	enc := "scram-sha-256"
	on := "on"
	p := facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{
		{Name: "restore_command", Setting: &secret, BootVal: &secret, ResetVal: &secret, PendingRestart: true},
		{Name: "primary_conninfo", Setting: &conninfo, BootVal: &conninfo, ResetVal: &conninfo, PendingRestart: true},
		{Name: "primary_conninfo", Setting: &uriConn, BootVal: &uriConn, ResetVal: &uriConn},
		{Name: "primary_conninfo", Setting: &quotedConn, BootVal: &quotedConn, ResetVal: &quotedConn},
		{Name: "archive_command", Setting: &uriChain, BootVal: &uriChain, ResetVal: &uriChain},
		{Name: "password_encryption", Setting: &enc, BootVal: &enc, ResetVal: &enc},
		{Name: "ssl_passphrase_command_supports_reload", Setting: &on, BootVal: &on, ResetVal: &on},
	}}
	rep := Params(v02Context("primary", "system", "local"), p)
	for i, write := range []func(*bytes.Buffer) error{
		func(b *bytes.Buffer) error { return rep.WriteText(b) },
		func(b *bytes.Buffer) error { return rep.WriteJSON(b) },
	} {
		var out bytes.Buffer
		if err := write(&out); err != nil {
			t.Fatal(err)
		}
		unwrapped := strings.Join(strings.Fields(out.String()), " ")
		for _, password := range []string{"supersecret", "TAILSECRET", "secret123", "first", "SECRETTAIL", "URISECRET", "QPARAMSECRET", "PCTSECRET", "AMPSECRET", "PIPESECRET", "BTSECRET", "URIVALSECRET", "QURISECRET", "QOUTER1", "QOUTER2", "HEAD", "UAMP", "USEMI", "TAIL", "SHELLSEMI", "SHELLPIPE", "SHELLAMP", "SHELLBT"} {
			if strings.Contains(out.String(), password) || strings.Contains(unwrapped, password) {
				t.Fatalf("credential leaked: %s", out.String())
			}
		}
		wantQ1, wantQ2 := "'host=db password=<redacted>' host2='ok1'", `"host=db password=<redacted>" host2="ok2"`
		if i == 1 {
			wantQ2 = `\"host=db password=<redacted>\" host2=\"ok2\"`
		}
		for _, keep := range []string{
			"PGPASSWORD=<redacted> ksql", "host=db password=<redacted> port=54321",
			"host=db password=<redacted> password=<redacted> port=54321", "sslmode=require",
			wantQ1, wantQ2, "sh -c 'PGPASSWORD=<redacted> ksql'",
			"https://backup.example/ping;PGPASSWORD=<redacted>",
			"https://backup.example/ping|PGPASSWORD=<redacted>",
			"https://backup.example/ping&PGPASSWORD=<redacted>",
			"https://backup.example/ping`PGPASSWORD=<redacted>",
			"'postgresql://u:<redacted>@db/app'",
		} {
			if !strings.Contains(unwrapped, keep) {
				t.Fatalf("connection structure %q removed: %s", keep, out.String())
			}
		}
		if !strings.Contains(out.String(), "password_encryption") || !strings.Contains(out.String(), "scram-sha-256") {
			t.Fatal("password_encryption wrongly redacted")
		}
		if !strings.Contains(out.String(), "ssl_passphrase_command_supports_reload") || !strings.Contains(out.String(), "on") {
			t.Fatal("boolean ssl_passphrase_command_supports_reload wrongly redacted")
		}
		if strings.Contains(unwrapped, "ALTER SYSTEM SET") {
			t.Fatalf("redacted pending_restart parameters must not emit ALTER SYSTEM SET: %s", out.String())
		}
		if !strings.Contains(unwrapped, "select setting from sys_settings where name = 'primary_conninfo'") {
			t.Fatalf("missing safe verify SQL for redacted pending_restart parameter: %s", out.String())
		}
	}
	if *p.Rows[0].Setting != secret {
		t.Fatal("source facts mutated")
	}
}
