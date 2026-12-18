package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// shellQuote preserves a collected identifier as one POSIX shell argument.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }

// Text escapes controls and non-ASCII identifiers in some layouts. Such escaped
// spellings cannot be pasted back as identifiers; obtain raw values via JSON.
func nextIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < 32 || c > 126 {
			return false
		}
	}
	return true
}

func tableTarget(schema, name string) string {
	if !nextIdentifier(schema) || !nextIdentifier(name) {
		return ""
	}
	quote := func(s string) string { return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\"" }
	return shellQuote(quote(schema) + "." + quote(name))
}

func isSimpleIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

// dbScopeArg preserves non-default -d <dbname> context for executable [NEXT]
// commands when no full connection target is attached.
func dbScopeArg(db string) string {
	if db == "" || db == "test" || !nextIdentifier(db) {
		return ""
	}
	if isSimpleIdentifier(db) {
		return " -d " + db
	}
	return " -d " + shellQuote(db)
}

func objScopeArgs(schemas []string, all bool) (string, bool) {
	return scopeArgs(schemas, all, nextIdentifier)
}

func scopeArgs(schemas []string, all bool, safe func(string) bool) (string, bool) {
	if all {
		return " --all-schemas", true
	}
	var args string
	for _, schema := range schemas {
		if !safe(schema) {
			return "", false
		}
		args += " --schema " + shellQuote(schema)
	}
	return args, true
}

func (r *Report) targetContext() facts.Context {
	if r == nil {
		return facts.Context{}
	}
	tc := r.connTarget
	if tc.Endpoint == "" && r.Context.Endpoint != "" {
		tc.Endpoint = r.Context.Endpoint
		tc.Location = r.Context.Location
		tc.User = r.Context.User
		tc.Database = r.Context.Database
	}
	if tc.Database == "" {
		tc.Database = r.Context.Database
	}
	return tc
}

// normalizePublicCommand rewrites legacy hidden aliases (such as "kbdiag ... freeze")
// to their public command paths in text rendering without mutating JSON findings.
func normalizePublicCommand(cmd string) string {
	if !strings.HasPrefix(cmd, "kbdiag ") {
		return cmd
	}
	toks := splitShellTokens(cmd)
	if len(toks) < 2 || toks[0] != "kbdiag" {
		return cmd
	}
	i := 1
	for i < len(toks) {
		t := toks[i]
		if !strings.HasPrefix(t, "-") {
			break
		}
		if strings.Contains(t, "=") {
			i++
			continue
		}
		switch t {
		case "-h", "--host", "-p", "--port", "-U", "--user", "-d", "--dbname", "--sslmode", "--timeout", "--total-timeout":
			if i+1 < len(toks) {
				i += 2
				continue
			}
		}
		i++
	}
	if i < len(toks) && toks[i] == "freeze" {
		out := make([]string, 0, len(toks)+1)
		out = append(out, toks[:i]...)
		out = append(out, "maint", "freeze")
		out = append(out, toks[i+1:]...)
		return strings.Join(out, " ")
	}
	return cmd
}

func normalizePublicNote(note string) string {
	return strings.ReplaceAll(note, "kbdiag -d <name> freeze", "kbdiag -d <name> maint freeze")
}

func (r *Report) formatNextCommand(cmd string) (string, bool) {
	cmd = normalizePublicCommand(cmd)
	if !strings.HasPrefix(cmd, "kbdiag ") {
		return cmd, true
	}
	tc := r.targetContext()
	if tc.Database != "" && !hasDatabaseFlag(cmd) && !nextIdentifier(tc.Database) {
		return "", false
	}
	if tc.Endpoint != "" {
		return withConnectionTarget(cmd, tc), true
	}
	return cmd, true
}

// splitShellTokens splits cmd on unquoted ASCII spaces while preserving quotes
// and repeated whitespace inside quoted identifiers/literals.
func splitShellTokens(cmd string) []string {
	var tokens []string
	var cur strings.Builder
	var quote byte
	for i := 0; i < len(cmd); i++ {
		c := cmd[i]
		if quote != 0 {
			cur.WriteByte(c)
			if quote == '\'' && c == '\'' {
				quote = 0
			} else if quote == '"' {
				if c == '\\' && i+1 < len(cmd) {
					i++
					cur.WriteByte(cmd[i])
				} else if c == '"' {
					quote = 0
				}
			}
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == '\\' && i+1 < len(cmd) {
			cur.WriteByte(c)
			i++
			cur.WriteByte(cmd[i])
			continue
		}
		if c == ' ' || c == '\t' {
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// wrapShellTokens breaks a long POSIX shell command only at unquoted spaces
// using backslash continuations so copy-pasted commands remain valid and quotes intact.
func wrapShellTokens(prefix, cmd, contIndent string, width int) []string {
	safe := escapeControl(cmd)
	if width <= 0 || displayWidth(prefix+safe) <= width {
		return []string{prefix + safe}
	}
	toks := splitShellTokens(safe)
	if len(toks) == 0 {
		return nil
	}
	// If prefix is an explanatory label (e.g. "  - inspect ...: ") or "  +- ",
	// emit the prefix label cleanly first so the executable command starts on an
	// unbroken line when possible without injecting a backslash on the label.
	if trimmed := strings.TrimRight(prefix, " "); strings.HasSuffix(trimmed, ":") || strings.HasSuffix(trimmed, "+-") {
		labelLines := wrapPlainText(trimmed, strings.Repeat(" ", len(trimmed)-len(strings.TrimLeft(trimmed, " ")))+"  ", width)
		cmdIndent := "    "
		if strings.HasSuffix(trimmed, "+-") {
			cmdIndent = "  "
		}
		if displayWidth(cmdIndent+safe) <= width || len(toks) == 1 {
			return append(labelLines, cmdIndent+safe)
		}
		return append(labelLines, wrapCommandTokens(cmdIndent, toks, "    ", width)...)
	}
	if len(toks) == 1 {
		return []string{prefix + toks[0]}
	}
	return wrapCommandTokens(prefix, toks, contIndent, width)
}

func wrapPlainText(text, contIndent string, width int) []string {
	if width <= 0 || displayWidth(text) <= width {
		return []string{text}
	}
	leadLen := len(text) - len(strings.TrimLeft(text, " "))
	lead := text[:leadLen]
	width = max(20, width)
	if displayWidth(contIndent) > width/2 {
		contIndent = "    "
	}
	var words []string
	if strings.Contains(text, `"`) && strings.Contains(text[leadLen:], "  ") {
		words = splitShellTokens(text)
	} else {
		words = strings.Fields(text)
	}
	if len(words) == 0 {
		return nil
	}
	var lines []string
	flushHard := func(s string) string {
		for displayWidth(s) > width {
			cut := 0
			w := 0
			for i, r := range s {
				rw := displayWidth(string(r))
				if w+rw > width && i > 0 {
					break
				}
				w += rw
				cut = i + len(string(r))
			}
			if cut <= 0 || cut >= len(s) {
				break
			}
			lines = append(lines, strings.TrimRight(s[:cut], " "))
			s = contIndent + strings.TrimLeft(s[cut:], " ")
		}
		return s
	}
	cur := flushHard(lead + words[0])
	for _, w := range words[1:] {
		if displayWidth(cur+" "+w) > width {
			lines = append(lines, strings.TrimRight(cur, " "))
			cur = flushHard(contIndent + w)
		} else {
			cur += " " + w
		}
	}
	return append(lines, strings.TrimRight(cur, " "))
}

func wrapCommandTokens(firstIndent string, toks []string, contIndent string, width int) []string {
	if len(toks) == 0 {
		return nil
	}
	if len(toks) == 1 {
		return []string{firstIndent + toks[0]}
	}
	var lines []string
	cur := firstIndent + toks[0]
	for idx, tok := range toks[1:] {
		// Only break if adding tok (plus a trailing " \" if more tokens remain) would exceed width.
		needSlash := idx < len(toks)-2
		candidate := cur + " " + tok
		checkWidth := displayWidth(candidate)
		if needSlash {
			checkWidth += 2
		}
		if width > 0 && checkWidth > width {
			lines = append(lines, cur+" \\")
			cur = contIndent + tok
		} else {
			cur = candidate
		}
	}
	return append(lines, cur)
}

func writeWrappedCommentLines(w io.Writer, comment, contPrefix string, width int) {
	text := strings.Join(strings.Fields(escapeControl(comment)), " ")
	if text == "" {
		return
	}
	for _, line := range wrapPlainText(text, "", width-displayWidth(contPrefix)) {
		fmt.Fprintln(w, contPrefix+line)
	}
}

func writeNextLine(w io.Writer, pal palette, r *Report, prefix, cmd, comment string, width int) {
	fullCmd, ok := r.formatNextCommand(cmd)
	if !ok {
		writeWrappedCommentLines(w, "target database name contains unsupported characters; inspect raw identifiers with --json", "  # ", width)
		return
	}
	writeRawShellNext(w, pal, prefix, fullCmd, comment, width)
}

func writeRawShellNext(w io.Writer, pal palette, prefix, cmd, comment string, width int) {
	safeCmd := escapeControl(cmd)
	cleanComment := strings.Join(strings.Fields(escapeControl(comment)), " ")
	if cleanComment == "" {
		for _, line := range wrapShellTokens(prefix, safeCmd, "    ", width) {
			fmt.Fprintln(w, line)
		}
		return
	}
	single := fmt.Sprintf("%s%s  # %s", prefix, safeCmd, cleanComment)
	if width <= 0 || displayWidth(single) <= width {
		fmt.Fprintln(w, single)
		return
	}
	for _, line := range wrapShellTokens(prefix, safeCmd, "    ", width) {
		fmt.Fprintln(w, line)
	}
	writeWrappedCommentLines(w, cleanComment, "    # ", width)
}
