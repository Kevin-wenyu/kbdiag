package facts

import (
	"regexp"
	"strings"
)

var credentialAssignment = regexp.MustCompile(`(?i)(\b(?:[a-z0-9_]*(?:password|passwd|pwd|passphrase|secret|token|api_key|access_key|secret_key))\s*=\s*)((?:'(?:\\.|''|[^'\\])*(?:'|$)|"(?:\\.|[^"\\])*(?:"|$)|(?:\\.|[^\s"'&|` + "`" + `])+)+)`)
var credentialURI = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]*:)[^\s/"']+(@)`)

// RedactCredentials preserves connection/command structure, replacing credential values.
func RedactCredentials(s string) string {
	s = credentialURI.ReplaceAllString(s, "${1}<redacted>${2}")
	return credentialAssignment.ReplaceAllString(s, "${1}<redacted>")
}

// PrivateSetting also covers bare secret values in extension-defined settings.
func PrivateSetting(name string, value *string) *string {
	if value == nil {
		return nil
	}
	s := RedactCredentials(*value)
	n := strings.ToLower(name)
	if n != "password_encryption" && !strings.HasSuffix(n, "_command") && !strings.HasSuffix(n, "_supports_reload") && (strings.Contains(n, "password") || strings.Contains(n, "passphrase") || strings.Contains(n, "secret") || strings.Contains(n, "token") || strings.HasSuffix(n, "api_key") || strings.HasSuffix(n, "access_key") || strings.HasSuffix(n, "secret_key")) && s != "" {
		s = "<redacted>"
	}
	return &s
}

func RedactParams(p ParamsChanged) ParamsChanged {
	p.Rows = append([]Param(nil), p.Rows...)
	for i := range p.Rows {
		x := &p.Rows[i]
		x.Setting = PrivateSetting(x.Name, x.Setting)
		x.BootVal = PrivateSetting(x.Name, x.BootVal)
		x.ResetVal = PrivateSetting(x.Name, x.ResetVal)
	}
	return p
}

func RedactArchive(a ArchiveStatus) ArchiveStatus {
	a.Rows = append([]Archiver(nil), a.Rows...)
	for i := range a.Rows {
		a.Rows[i].Command = PrivateSetting("archive_command", a.Rows[i].Command)
	}
	return a
}
