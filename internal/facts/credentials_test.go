package facts

import (
	"strings"
	"testing"
)

func TestRedactCredentials(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"host=db password=secret123 port=5432", "host=db password=<redacted> port=5432"},
		{"AWS_SECRET_ACCESS_KEY=awssecret ksql", "AWS_SECRET_ACCESS_KEY=<redacted> ksql"},
		{"PGPASSWORD=supersecret ksql", "PGPASSWORD=<redacted> ksql"},
		{"KINGBASE_PASSWORD='two words' ksql", "KINGBASE_PASSWORD=<redacted> ksql"},
		{`password='a\'b' host=db`, "password=<redacted> host=db"},
		{`PASSWORD="a b" host=db`, "PASSWORD=<redacted> host=db"},
		{`PGPASSWORD=a\ b ksql`, "PGPASSWORD=<redacted> ksql"},
		{"postgres://u:secret@host/db?password=another&sslmode=require", "postgres://u:<redacted>@host/db?password=<redacted>&sslmode=require"},
		{"kingbase://u:p%40ss@host/db", "kingbase://u:<redacted>@host/db"},
		{`PGPASSWORD='quoted'plain"tail" ksql`, "PGPASSWORD=<redacted> ksql"},
		{`PGPASSWORD=plain"TAILSECRET" ksql`, "PGPASSWORD=<redacted> ksql"},
		{"password='unterminated", "password=<redacted>"},
		{"PGPASSWORD=\"unterminated", "PGPASSWORD=<redacted>"},
		{"postgres://u:a@b@host/db", "postgres://u:<redacted>@host/db"},
		{"password=first;SECRETTAIL host=db", "password=<redacted> host=db"},
		{"host=db password=first&SECRETTAIL port=54321", "host=db password=<redacted> port=54321"},
		{"host=db password=&SECRETTAIL port=54321", "host=db password=<redacted> port=54321"},
		{"host=db password=first|SECRETTAIL port=54321", "host=db password=<redacted> port=54321"},
		{"host=db password=first`SECRETTAIL port=54321", "host=db password=<redacted> port=54321"},
		{"host=db password=https://SECRETTAIL port=54321", "host=db password=<redacted> port=54321"},
		{"host=db password='https://QURISECRET' port=54321", "host=db password=<redacted> port=54321"},
		{"postgresql://:URISECRET@db/app", "postgresql://:<redacted>@db/app"},
		{"postgres://u@host/db?%70assword=PCTSECRET&sslmode=require", "postgres://u@host/db?%70assword=<redacted>&sslmode=require"},
		{"curl https://backup.example/ping;PGPASSWORD=SEMISECRET ksql -c 'select 1'", "curl https://backup.example/ping;PGPASSWORD=<redacted> ksql -c 'select 1'"},
		{"curl https://backup.example/ping|PGPASSWORD=PIPESECRET ksql", "curl https://backup.example/ping|PGPASSWORD=<redacted> ksql"},
		{"curl https://backup.example/ping&PGPASSWORD=AMPSECRET ksql", "curl https://backup.example/ping&PGPASSWORD=<redacted> ksql"},
		{"curl https://backup.example/ping`PGPASSWORD=BTSECRET ksql", "curl https://backup.example/ping`PGPASSWORD=<redacted> ksql"},
		{"'host=db password=secret123' host2='ok'", "'host=db password=<redacted>' host2='ok'"},
		{`"host=db password='secret123'" host2="ok"`, `"host=db password=<redacted>" host2="ok"`},
		{`"host=db password=a'b" host2="ok"`, `"host=db password=<redacted>" host2="ok"`},
		{`sh -c 'PGPASSWORD="HEAD TAILSECRET" ksql'`, `sh -c 'PGPASSWORD=<redacted> ksql'`},
		{"'postgresql://u:HEAD&TAILSECRET@db/app'", "'postgresql://u:<redacted>@db/app'"},
		{"'postgresql://u:HEAD;TAILSECRET@db/app'", "'postgresql://u:<redacted>@db/app'"},
		{"host=db sslmode=require", "host=db sslmode=require"},
	} {
		if got := RedactCredentials(tt.in); got != tt.want {
			t.Errorf("redaction: got %q want %q", got, tt.want)
		}
	}
}

func TestRedactParamsCopiesAndRetainsStructure(t *testing.T) {
	secret := "password=secret host=db"
	p := ParamsChanged{Rows: []Param{{Name: "primary_conninfo", Setting: &secret, BootVal: &secret, ResetVal: &secret}}}
	clean := RedactParams(p)
	for _, v := range []*string{clean.Rows[0].Setting, clean.Rows[0].BootVal, clean.Rows[0].ResetVal} {
		if strings.Contains(*v, "secret") || !strings.Contains(*v, "host=db") {
			t.Fatal("credential or structure changed incorrectly")
		}
	}
	if *p.Rows[0].Setting != secret {
		t.Fatal("input mutated")
	}
	algorithm := "scram-sha-256"
	if *PrivateSetting("password_encryption", &algorithm) != algorithm {
		t.Fatal("algorithm hidden")
	}
	if PrivateSetting("password", nil) != nil {
		t.Fatal("nil changed")
	}
	bare := "credential"
	if *PrivateSetting("extension.api_token", &bare) != "<redacted>" {
		t.Fatal("bare credential exposed")
	}
	on := "on"
	if *PrivateSetting("ssl_passphrase_command_supports_reload", &on) != "on" {
		t.Fatal("boolean reload setting wrongly redacted")
	}
}

func TestRedactCredentialFlags(t *testing.T) {
	for _, flag := range strings.Fields("--password --passwd --pwd --passphrase --secret --token --api-key --api_key --access-key --access_key --secret-key --secret_key --TOKEN") {
		in := flag + ` 'two words' --token "a\" b" --password TEST_SECRET %p %f`
		if got := RedactCredentials(in); got != flag+" <redacted> --token <redacted> --password <redacted> %p %f" {
			t.Errorf("%s: %q", flag, got)
		}
	}
	for _, safe := range []string{
		"cp -p %p /backup/%f",
		"mkdir -p /archive && cp -p %p /archive/%f",
		"ssh -p 22 user@host 'cat > /archive/%f'",
		"cp --password-file config /tmp/--token name -P 123 --preserve %p",
	} {
		if got := RedactCredentials(safe); got != safe {
			t.Errorf("unexpected redaction for %q: got %q", safe, got)
		}
	}
}
