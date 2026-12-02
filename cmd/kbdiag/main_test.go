package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestExitCodesWithoutDatabase(t *testing.T) {
	sock := t.TempDir() // no KES socket here
	cases := []struct {
		name string
		args []string
		code int
		out  bool // anything on stdout
	}{
		{"help", []string{"--help"}, 0, true},
		{"status help", []string{"status", "--help"}, 0, true},
		{"host shorthand", []string{"-h", sock, "status"}, 69, false},
		{"host shorthand after command", []string{"status", "-h", sock}, 69, false},
		{"unknown command", []string{"nosuch"}, 64, false},
		{"unknown flag", []string{"sessions", "--nosuch"}, 64, false},
		{"bad flag value", []string{"sessions", "--limit", "x"}, 64, false},
		{"sessions --active is gone", []string{"sessions", "--active"}, 64, false},
		{"sessions --all cannot connect", []string{"sessions", "--all", "--host", sock}, 69, false},
		{"extra argument", []string{"sessions", "extra"}, 64, false},
		{"zero timeout would disable statement_timeout", []string{"sessions", "--timeout", "0s"}, 64, false},
		{"negative timeout", []string{"sessions", "--timeout", "-1s"}, 64, false},
		{"cannot connect", []string{"sessions", "--host", sock}, 69, false},
		{"cannot connect, json", []string{"sessions", "--json", "--host", sock}, 69, false},
		{"session without pid lists sessions", []string{"session", "--host", sock}, 69, false},
		{"session with two pids", []string{"session", "1", "2"}, 64, false},
		{"session pid not a number", []string{"session", "abc"}, 64, false},
		{"session pid zero", []string{"session", "0"}, 64, false},
		{"session pid negative", []string{"session", "--", "-5"}, 64, false},
		{"session pid overflows int32", []string{"session", "2147483648"}, 64, false},
		{"txn --xact-fail is gone", []string{"txn", "--xact-fail", "60"}, 64, false},
		{"txn --prepared-fail is gone", []string{"txn", "--prepared-fail", "60"}, 64, false},
		{"txn --prepared-warn cannot connect", []string{"txn", "--prepared-warn", "60", "--host", sock}, 69, false},
		{"status has no threshold flags", []string{"status", "--conn-warn", "80"}, 64, false},
		{"status has no conn-fail", []string{"status", "--conn-fail", "100"}, 64, false},
		{"status takes no argument", []string{"status", "x"}, 64, false},
		{"locks bad limit", []string{"locks", "--limit", "x"}, 64, false},
		{"waits takes no argument", []string{"waits", "x"}, 64, false},
		{"session cannot connect", []string{"session", "1", "--host", sock}, 69, false},
		{"locks cannot connect", []string{"locks", "--host", sock}, 69, false},
		{"txn cannot connect", []string{"txn", "--host", sock}, 69, false},
		{"waits cannot connect", []string{"waits", "--host", sock}, 69, false},
		{"status cannot connect", []string{"status", "--host", sock}, 69, false},
		{"slots cannot connect", []string{"slots", "--host", sock}, 69, false},
		{"space takes no argument", []string{"space", "x"}, 64, false},
		{"space cannot connect", []string{"space", "--host", sock}, 69, false},
		{"freeze cannot connect", []string{"freeze", "--host", sock}, 69, false},
		{"params cannot connect", []string{"params", "--host", sock}, 69, false},
		{"vacuum takes no argument", []string{"vacuum", "x"}, 64, false},
		{"archive takes no argument", []string{"archive", "x"}, 64, false},
		{"repl takes no argument", []string{"repl", "x"}, 64, false},
		{"cluster takes no argument", []string{"cluster", "x"}, 64, false},
		{"top-objects bad limit", []string{"top-objects", "--limit", "x"}, 64, false},
		{"progress takes no argument", []string{"progress", "x"}, 64, false},
		{"progress cannot connect", []string{"progress", "--host", sock}, 69, false},
		{"checkpoint takes no argument", []string{"checkpoint", "x"}, 64, false},
		{"checkpoint cannot connect", []string{"checkpoint", "--host", sock}, 69, false},
		{"wal takes no argument", []string{"wal", "x"}, 64, false},
		{"wal cannot connect", []string{"wal", "--host", sock}, 69, false},
		{"seq bad limit", []string{"seq", "--limit", "x"}, 64, false},
		{"seq cannot connect", []string{"seq", "--host", sock}, 69, false},
		{"freeze bad limit", []string{"freeze", "--limit", "x"}, 64, false},
		{"vacuum cannot connect", []string{"vacuum", "--host", sock}, 69, false},
		{"archive cannot connect", []string{"archive", "--host", sock}, 69, false},
		{"params has no pattern", []string{"params", "work_mem"}, 64, false},
		{"repl cannot connect", []string{"repl", "--host", sock}, 69, false},
		{"cluster cannot connect", []string{"cluster", "--host", sock}, 69, false},
		{"cluster -d cannot connect", []string{"cluster", "-d", "esrep", "--host", sock}, 69, false},
		{"top-objects cannot connect", []string{"top-objects", "--host", sock}, 69, false},
		{"table without a name", []string{"table"}, 64, false},
		{"table with an empty name", []string{"table", " "}, 64, false},
		{"table with two names", []string{"table", "a", "b"}, 64, false},
		{"table cannot connect", []string{"table", "t", "--host", sock}, 69, false},
		{"top bad order", []string{"top", "--by", "size"}, 64, false},
		{"top cannot connect", []string{"top", "--by", "mean", "--host", sock}, 69, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(c.args, &stdout, &stderr)
			if code != c.code {
				t.Errorf("exit = %d, want %d (stderr: %s)", code, c.code, stderr.String())
			}
			if got := stdout.Len() > 0; got != c.out {
				t.Errorf("stdout written = %v, want %v: %q", got, c.out, stdout.String())
			}
			if c.code != 0 && stderr.Len() == 0 {
				t.Error("error must be explained on stderr")
			}
		})
	}
}

func TestConnectErrorNamesKingbaseSocket(t *testing.T) {
	var stdout, stderr bytes.Buffer
	run([]string{"sessions", "--host", t.TempDir()}, &stdout, &stderr)
	if !strings.Contains(stderr.String(), ".s.KINGBASE.54321") {
		t.Errorf("stderr = %q", stderr.String())
	}
}
