package report

import "strings"

// shellQuote preserves a collected identifier as one POSIX shell argument.
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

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

// dbScopeArg preserves non-default -d <dbname> context for executable [NEXT] commands.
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
	if all {
		return " --all-schemas", true
	}
	var args string
	for _, schema := range schemas {
		if !nextIdentifier(schema) {
			return "", false
		}
		args += " --schema " + shellQuote(schema)
	}
	return args, true
}
