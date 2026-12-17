package facts

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

var (
	uriToken         = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://(?:[^\s"'/?]+@)?[^\s"';|&` + "`" + `?]+(?:\?[^\s"';|` + "`" + `]+)?`)
	credentialURI    = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@]*:)[^\s/"']+(@)`)
	credentialKey    = regexp.MustCompile(`(?i)^[a-z0-9_]*(?:password|passwd|pwd|passphrase|secret|token|api_key|access_key|secret_key)$`)
	credentialPrefix = regexp.MustCompile(`(?i)\b[a-z0-9_]*(?:password|passwd|pwd|passphrase|secret|token|api_key|access_key|secret_key)\s*=\s*` +
		`|(?:^|[\s'"])--(?:password|passwd|pwd|passphrase|secret|token|api[-_]key|access[-_]key|secret[-_]key)(?:\s*=\s*|\s+)`)
)

// RedactCredentials preserves connection/command structure, replacing credential values.
func RedactCredentials(s string) string {
	var b strings.Builder
	var outerQuote byte
	for pos := 0; pos < len(s); {
		rest := s[pos:]
		match := credentialPrefix.FindStringIndex(rest)
		uri := uriToken.FindStringIndex(rest)
		switch {
		case match == nil && uri == nil:
			b.WriteString(rest)
			pos = len(s)
		case match != nil && (uri == nil || match[0] <= uri[0]):
			prefix := rest[:match[1]]
			b.WriteString(prefix)
			outerQuote = advanceOuterQuote(outerQuote, prefix)
			vlen := scanCredentialValue(rest[match[1]:], outerQuote)
			if vlen > 0 {
				b.WriteString("<redacted>")
			}
			pos += match[1] + vlen
		default:
			lead := rest[:uri[0]]
			b.WriteString(lead)
			outerQuote = advanceOuterQuote(outerQuote, lead)
			u := rest[uri[0]:uri[1]]
			b.WriteString(redactURI(u))
			outerQuote = advanceOuterQuote(outerQuote, u)
			pos += uri[1]
		}
	}
	return b.String()
}

func advanceOuterQuote(quote byte, chunk string) byte {
	for i := 0; i < len(chunk); i++ {
		c := chunk[i]
		switch quote {
		case 0:
			if c == '\\' && i+1 < len(chunk) {
				i++
			} else if c == '\'' || c == '"' {
				quote = c
			}
		case '\'':
			if c == '\'' {
				quote = 0
			}
		case '"':
			if c == '\\' && i+1 < len(chunk) {
				i++
			} else if c == '"' {
				quote = 0
			}
		}
	}
	return quote
}

func scanCredentialValue(s string, outerQuote byte) int {
	if outerQuote != 0 {
		var inner byte
		i := 0
		for i < len(s) {
			c := s[i]
			if inner == 0 {
				if c == outerQuote || unicode.IsSpace(rune(c)) {
					break
				}
				if c != outerQuote && (c == '\'' || c == '"') && hasCloserBefore(s[i+1:], c, outerQuote) {
					inner = c
				} else if c == '\\' && i+1 < len(s) {
					i++
				}
			} else {
				if c == '\\' && i+1 < len(s) {
					i++
				} else if c == inner {
					inner = 0
				}
			}
			i++
		}
		return i
	}

	var inner byte
	i := 0
	for i < len(s) {
		c := s[i]
		if inner == 0 {
			if unicode.IsSpace(rune(c)) {
				break
			}
			if c == '\'' || c == '"' {
				inner = c
			} else if c == '\\' && i+1 < len(s) {
				i++
			}
		} else {
			if c == '\\' && i+1 < len(s) {
				i++
			} else if c == inner {
				inner = 0
			}
		}
		i++
	}
	return i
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

func hasCloserBefore(rest string, target, stop byte) bool {
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c == '\\' && i+1 < len(rest) {
			i++
			continue
		}
		if c == target {
			return true
		}
		if c == stop {
			return false
		}
	}
	return false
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
