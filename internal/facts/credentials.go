package facts

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	uriToken             = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s"';|&` + "`" + `?]+(?:\?[^\s"';|` + "`" + `]+)?`)
	credentialURI        = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]*:)[^\s/"']+(@)`)
	credentialKey        = regexp.MustCompile(`(?i)^[a-z0-9_]*(?:password|passwd|pwd|passphrase|secret|token|api_key|access_key|secret_key)$`)
	credentialAssignment = regexp.MustCompile(`(?i)(\b(?:[a-z0-9_]*(?:password|passwd|pwd|passphrase|secret|token|api_key|access_key|secret_key))\s*=\s*)((?:'(?:\\.|''|[^'\\])*(?:'|$)|"(?:\\.|[^"\\])*(?:"|$))(?:[^\s"']+|'(?:\\.|''|[^'\\])*'|"(?:\\.|[^"\\])*")*|(?:\\.|[^\s"'])+)`)
)

// RedactCredentials preserves connection/command structure, replacing credential values.
func RedactCredentials(s string) string {
	var b strings.Builder
	for pos := 0; pos < len(s); {
		rest := s[pos:]
		assign := credentialAssignment.FindStringSubmatchIndex(rest)
		uri := uriToken.FindStringIndex(rest)
		switch {
		case assign == nil && uri == nil:
			b.WriteString(rest)
			pos = len(s)
		case assign != nil && (uri == nil || assign[0] <= uri[0]):
			b.WriteString(rest[:assign[3]])
			b.WriteString("<redacted>")
			pos += assign[1]
		default:
			b.WriteString(rest[:uri[0]])
			b.WriteString(redactURI(rest[uri[0]:uri[1]]))
			pos += uri[1]
		}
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
		decoded, err := url.QueryUnescape(k)
		if err != nil {
			decoded = k
		}
		if ok && v != "" && credentialKey.MatchString(decoded) {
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
