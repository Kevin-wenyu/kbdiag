package facts

import (
	"regexp"
	"strings"
)

var (
	uriToken             = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"']+`)
	credentialURI        = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]*:)[^\s/"']+(@)`)
	credentialKey        = regexp.MustCompile(`(?i)^[a-z0-9_]*(?:password|passwd|pwd|passphrase|secret|token|api_key|access_key|secret_key)$`)
	credentialAssignment = regexp.MustCompile(`(?i)(\b(?:[a-z0-9_]*(?:password|passwd|pwd|passphrase|secret|token|api_key|access_key|secret_key))\s*=\s*)((?:'(?:\\.|''|[^'\\])*(?:'|$)|"(?:\\.|[^"\\])*(?:"|$)|(?:\\.|[^\s"'])+)+)`)
)

// RedactCredentials preserves connection/command structure, replacing credential values.
func RedactCredentials(s string) string {
	var b strings.Builder
	last := 0
	for _, loc := range uriToken.FindAllStringIndex(s, -1) {
		if loc[0] > last {
			b.WriteString(credentialAssignment.ReplaceAllString(s[last:loc[0]], "${1}<redacted>"))
		}
		b.WriteString(redactURI(s[loc[0]:loc[1]]))
		last = loc[1]
	}
	if last < len(s) {
		b.WriteString(credentialAssignment.ReplaceAllString(s[last:], "${1}<redacted>"))
	}
	return b.String()
}

func redactURI(u string) string {
	u = credentialURI.ReplaceAllString(u, "${1}<redacted>${2}")
	beforeFrag, frag, hasFrag := strings.Cut(u, "#")
	base, query, hasQuery := strings.Cut(beforeFrag, "?")
	if !hasQuery {
		return u
	}
	parts := strings.Split(query, "&")
	for i, part := range parts {
		k, v, ok := strings.Cut(part, "=")
		if ok && v != "" && credentialKey.MatchString(k) {
			parts[i] = k + "=<redacted>"
		}
	}
	out := base + "?" + strings.Join(parts, "&")
	if hasFrag {
		out += "#" + frag
	}
	return out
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
