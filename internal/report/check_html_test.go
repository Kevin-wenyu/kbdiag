package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

func htmlFixture() *Report {
	r := New("check", facts.Context{Version: "V9", Role: "primary", User: "dbadmin", Location: "localhost", Database: "app", CollectedAt: time.Now()}, rule.Result{Verdict: rule.VerdictWARN})
	r.Findings = []Finding{{ID: "disk", Level: rule.LevelWARN, Symptom: "<img src=x onerror=alert(1)>", Evidence: []Evidence{{ProbeID: "space.disk", Fields: map[string]any{"host": "<svg onload=alert(2)>", "query": "select private_data"}}}, Next: []Next{{Kind: "verify", Command: "kbdiag space", Note: "inspect"}}}}
	r.Data[CheckDomainsID] = Probe{Status: facts.StatusOK, Columns: CheckDomainColumns, Rows: [][]any{{"disk", "redacted", "WARN", "<script>alert(3)</script>", "kbdiag space"}, {"txn", "not_applicable", "OK", "none", "kbdiag txn"}}}
	r.Data["session.activity"] = Probe{Status: facts.StatusOK, Columns: []string{"query", "application_name", "datname", "sql_text"}, Rows: [][]any{{"select * from t where password = 'hunter2'", "<svg onload=alert(4)>", "appdb_kept", "select unquoted_secret"}}}
	r.Redacted = []Redacted{{ProbeID: "session.activity", Field: "client_addr, state", Reason: facts.ReasonInsufficientPrivilege, RowsAffected: 7}}
	return r
}

func TestWriteCheckHTMLSecurityAndRedaction(t *testing.T) {
	fix := htmlFixture()
	var b bytes.Buffer
	if err := WriteCheckHTML(&b, fix, CheckHTMLOptions{}); err != nil {
		t.Fatal(err)
	}
	s := b.String()
	for _, v := range []string{"default-src 'none'; style-src 'unsafe-inline'; img-src 'none'; script-src 'none'", "Coverage", "Findings", "not_applicable", "&lt;redacted&gt;", "appdb_kept", "Redacted fields (insufficient privilege)", "client_addr, state", "FAIL", "WARN"} {
		if !strings.Contains(s, v) {
			t.Errorf("missing %q", v)
		}
	}
	// Non-SQL probe cells and source Report rows must remain intact after HTML redaction.
	if got := fix.Data["session.activity"].Rows[0][0]; got != "select * from t where password = 'hunter2'" {
		t.Fatalf("input report probe mutated: %v", got)
	}
	for _, secret := range []string{"<script>", "<img src=x", "<svg onload", "hunter2", "select * from t", "unquoted_secret", "private_data", "javascript:"} {
		if strings.Contains(strings.ToLower(s), strings.ToLower(secret)) {
			t.Fatalf("unsafe/unredacted HTML contains %q: %s", secret, s)
		}
	}
	if strings.Contains(s, "[REDACTED SQL LITERAL]") {
		t.Fatalf("unsafe/unredacted HTML: %s", s)
	}
	if !strings.Contains(s, "&lt;img") || !strings.Contains(s, "&lt;svg") {
		t.Fatalf("XSS payload not escaped: %s", s)
	}
}

func TestWriteCheckHTMLIncludeRawSQLExplicit(t *testing.T) {
	var b bytes.Buffer
	err := WriteCheckHTML(&b, htmlFixture(), CheckHTMLOptions{IncludeRawSQL: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "hunter2") || !strings.Contains(b.String(), "unquoted_secret") || !strings.Contains(b.String(), "private_data") {
		t.Fatal("explicit raw SQL option not applied")
	}
}

func TestWriteCheckHTMLFilePrivateAtomicAndRejectsTargets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.html")
	if err := WriteCheckHTMLFile(path, htmlFixture(), CheckHTMLOptions{}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte("Content-Security-Policy")) {
		t.Fatalf("bad file %v", err)
	}
	link := filepath.Join(dir, "link.html")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteCheckHTMLFile(link, htmlFixture(), CheckHTMLOptions{}); err == nil {
		t.Fatal("symlink accepted")
	}
	if err := WriteCheckHTMLFile(dir, htmlFixture(), CheckHTMLOptions{}); err == nil {
		t.Fatal("directory accepted")
	}
	if err := WriteCheckHTMLFile(filepath.Join(dir, "bad"), nil, CheckHTMLOptions{}); err == nil {
		t.Fatal("nil report accepted")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".kbdiag-check-") {
			t.Fatalf("temp file leaked: %s", e.Name())
		}
	}
}

func TestCheckHTMLParameterAndArchiveCredentials(t *testing.T) {
	secret := `PGPASSWORD=supersecret KINGBASE_PASSWORD=kbsecret PGPASSWORD=plain"TAILSECRET" ksql password=first;SECRETTAIL postgresql://:URISECRET@host/db?password=QPARAMSECRET&%70assword=PCTSECRET&sslmode=require`
	conninfo := "host=db password=first&AMPSECRET|PIPESECRET`BTSECRET port=54321"
	uriConn := "host=db password=https://URIVALSECRET password='https://QURISECRET' port=54321"
	quotedConn := `'host=db password=QOUTER1' host2='ok1' "host=db password='QOUTER2'" host2="ok2" sh -c 'PGPASSWORD="HEAD TAILSECRET" ksql'`
	uriChain := "curl https://backup.example/ping;PGPASSWORD=SHELLSEMI curl https://backup.example/ping|PGPASSWORD=SHELLPIPE curl https://backup.example/ping&PGPASSWORD=SHELLAMP curl https://backup.example/ping`PGPASSWORD=SHELLBT ksql 'postgresql://u:UAMP&TAIL@db/app' 'postgresql://u:USEMI;TAIL@db/app'"
	enc := "scram-sha-256"
	on := "on"
	r := htmlFixture()
	r.Findings = append(r.Findings, Finding{Symptom: secret, Cause: &secret, Evidence: []Evidence{{Fields: map[string]any{"name": "restore_command", "setting": &secret}}}, Next: []Next{{SQL: secret, Command: secret, Note: secret}}})
	r.Data[facts.ParamsChangedID] = Probe{Status: facts.StatusOK, Columns: facts.ParamColumns, Rows: [][]any{
		{"restore_command", &secret, nil, "file", nil, nil, &secret, secret, "sighup", false},
		{"primary_conninfo", &conninfo, nil, "file", nil, nil, &conninfo, conninfo, "sighup", false},
		{"primary_conninfo", &uriConn, nil, "file", nil, nil, &uriConn, uriConn, "sighup", false},
		{"primary_conninfo", &quotedConn, nil, "file", nil, nil, &quotedConn, quotedConn, "sighup", false},
		{"password_encryption", &enc, nil, "configuration file", nil, nil, &enc, enc, "user", false},
		{"ssl_passphrase_command_supports_reload", &on, nil, "default", nil, nil, &on, on, "sighup", false},
	}}
	r.Data[facts.ArchiveStatusID] = Probe{Status: facts.StatusOK, Columns: []string{"archive_command"}, Rows: [][]any{{secret}, {uriChain}}}
	for _, raw := range []bool{false, true} {
		var out bytes.Buffer
		if err := WriteCheckHTML(&out, r, CheckHTMLOptions{IncludeRawSQL: raw}); err != nil {
			t.Fatal(err)
		}
		for _, password := range []string{"supersecret", "kbsecret", "TAILSECRET", "first", "SECRETTAIL", "URISECRET", "QPARAMSECRET", "PCTSECRET", "AMPSECRET", "PIPESECRET", "BTSECRET", "URIVALSECRET", "QURISECRET", "QOUTER1", "QOUTER2", "HEAD", "UAMP", "USEMI", "TAIL", "SHELLSEMI", "SHELLPIPE", "SHELLAMP", "SHELLBT"} {
			if strings.Contains(out.String(), password) {
				t.Fatalf("credential leaked: %s", out.String())
			}
		}
		for _, keep := range []string{
			"ksql", "host=db password=&lt;redacted&gt; port=54321", "sslmode=require",
			"password_encryption", "scram-sha-256", "ssl_passphrase_command_supports_reload", "on",
			"&#39;host=db password=&lt;redacted&gt;&#39; host2=&#39;ok1&#39;",
			"&#34;host=db password=&lt;redacted&gt;&#34; host2=&#34;ok2&#34;",
			"sh -c &#39;PGPASSWORD=&lt;redacted&gt; ksql&#39;",
			"https://backup.example/ping;PGPASSWORD=&lt;redacted&gt;",
			"https://backup.example/ping|PGPASSWORD=&lt;redacted&gt;",
			"https://backup.example/ping&amp;PGPASSWORD=&lt;redacted&gt;",
			"https://backup.example/ping`PGPASSWORD=&lt;redacted&gt;",
			"&#39;postgresql://u:&lt;redacted&gt;@db/app&#39;",
		} {
			if !strings.Contains(out.String(), keep) {
				t.Fatalf("non-credential %q stripped from HTML: %s", keep, out.String())
			}
		}
		if !strings.Contains(out.String(), "host/db") {
			t.Fatal("connection structure lost")
		}
		if strings.Contains(out.String(), "ALTER SYSTEM SET") {
			t.Fatalf("redacted parameter emitted ALTER SYSTEM SET in HTML: %s", out.String())
		}
	}
	// End-to-end params rule -> HTML: ensure redacted PendingRestart never renders ALTER SYSTEM SET <redacted>.
	redactedParams := facts.RedactParams(facts.ParamsChanged{Status: facts.StatusOK, Rows: []facts.Param{
		{Name: "primary_conninfo", Setting: &conninfo, Source: "configuration file", Context: "kingbase", PendingRestart: true},
	}})
	paramRes := rule.Params(redactedParams)
	paramRep := New("check", facts.Context{Version: "KES V9", Role: "primary", User: "system", Location: "local"}, paramRes)
	var paramHTML bytes.Buffer
	if err := WriteCheckHTML(&paramHTML, paramRep, CheckHTMLOptions{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(paramHTML.String(), "ALTER SYSTEM SET") || !strings.Contains(paramHTML.String(), "select setting from sys_settings where name = &#39;primary_conninfo&#39;") {
		t.Fatalf("HTML params finding unsafe or missing verify guidance: %s", paramHTML.String())
	}
	if r.Data[facts.ArchiveStatusID].Rows[0][0] != secret {
		t.Fatal("source report mutated")
	}
}
