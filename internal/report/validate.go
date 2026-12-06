package report

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// ValidateJSONContract checks a serialized kbdiag JSON report against the
// structural and enum invariants of PRD §5 (exact envelope, non-null arrays,
// row/column alignment, valid verdicts/statuses, and nullable reason/cause).
func ValidateJSONContract(raw []byte) error {
	var top map[string]any
	if err := json.Unmarshal(raw, &top); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	requiredTop := []string{"command", "verdict", "context", "data", "findings", "redacted"}
	for _, k := range requiredTop {
		if _, ok := top[k]; !ok {
			return fmt.Errorf("missing top-level key %q", k)
		}
	}
	if len(top) != len(requiredTop) {
		return fmt.Errorf("unexpected top-level key count %d, want %d", len(top), len(requiredTop))
	}

	if cmd, ok := top["command"].(string); !ok || cmd == "" {
		return fmt.Errorf("command must be a non-empty string, got %T (%v)", top["command"], top["command"])
	}
	verdict, ok := top["verdict"].(string)
	if !ok || (verdict != "OK" && verdict != "WARN" && verdict != "FAIL" && verdict != "UNKNOWN") {
		return fmt.Errorf("invalid verdict %v", top["verdict"])
	}

	ctxObj, ok := top["context"].(map[string]any)
	if !ok {
		return fmt.Errorf("context must be an object, got %T", top["context"])
	}
	for _, ck := range []string{"version", "role", "location", "user"} {
		if _, ok := ctxObj[ck].(string); !ok {
			return fmt.Errorf("context.%s must be a string, got %T", ck, ctxObj[ck])
		}
	}
	collectedAt, ok := ctxObj["collected_at"].(string)
	if !ok || collectedAt == "" {
		return fmt.Errorf("context.collected_at must be a non-empty string, got %v", ctxObj["collected_at"])
	}
	if _, err := time.Parse(time.RFC3339, collectedAt); err != nil {
		return fmt.Errorf("context.collected_at %q is not RFC3339: %w", collectedAt, err)
	}

	dataObj, ok := top["data"].(map[string]any)
	if !ok {
		return fmt.Errorf("data must be an object, got %T", top["data"])
	}
	for pid, pv := range dataObj {
		pm, ok := pv.(map[string]any)
		if !ok {
			return fmt.Errorf("data[%q] must be an object, got %T", pid, pv)
		}
		st, ok := pm["status"].(string)
		if !ok || (st != "ok" && st != "skipped" && st != "error" && st != "not_applicable") {
			return fmt.Errorf("data[%q].status invalid: %v", pid, pm["status"])
		}
		if reason, exists := pm["reason"]; !exists {
			return fmt.Errorf("data[%q] missing reason", pid)
		} else if reason != nil {
			if _, ok := reason.(string); !ok {
				return fmt.Errorf("data[%q].reason must be string or null, got %T", pid, reason)
			}
		}
		colsRaw, ok := pm["columns"].([]any)
		if !ok {
			return fmt.Errorf("data[%q].columns must be a non-null array, got %T", pid, pm["columns"])
		}
		for i, c := range colsRaw {
			cs, ok := c.(string)
			if !ok || cs == "" {
				return fmt.Errorf("data[%q].columns[%d] must be a non-empty string, got %v", pid, i, c)
			}
		}
		rowsRaw, ok := pm["rows"].([]any)
		if !ok {
			return fmt.Errorf("data[%q].rows must be a non-null array, got %T", pid, pm["rows"])
		}
		if st != "ok" && len(rowsRaw) > 0 {
			return fmt.Errorf("data[%q] with status %q must not carry %d rows", pid, st, len(rowsRaw))
		}
		for ri, rv := range rowsRaw {
			row, ok := rv.([]any)
			if !ok {
				return fmt.Errorf("data[%q].rows[%d] must be an array, got %T", pid, ri, rv)
			}
			if len(row) != len(colsRaw) {
				return fmt.Errorf("data[%q].rows[%d] width %d != columns %d", pid, ri, len(row), len(colsRaw))
			}
		}
		trunc, ok := pm["truncated"].(float64)
		if !ok || trunc < 0 || trunc != math.Trunc(trunc) {
			return fmt.Errorf("data[%q].truncated must be a non-negative integer, got %v", pid, pm["truncated"])
		}
		if meta, hasMeta := pm["meta"]; hasMeta && meta != nil {
			if _, ok := meta.(map[string]any); !ok {
				return fmt.Errorf("data[%q].meta must be an object, got %T", pid, meta)
			}
		}
	}

	findingsRaw, ok := top["findings"].([]any)
	if !ok {
		return fmt.Errorf("findings must be a non-null array, got %T", top["findings"])
	}
	for i, fv := range findingsRaw {
		fm, ok := fv.(map[string]any)
		if !ok {
			return fmt.Errorf("findings[%d] must be an object, got %T", i, fv)
		}
		if id, ok := fm["id"].(string); !ok || id == "" {
			return fmt.Errorf("findings[%d].id must be non-empty string, got %v", i, fm["id"])
		}
		if lvl, ok := fm["level"].(string); !ok || (lvl != "OK" && lvl != "WARN" && lvl != "FAIL") {
			return fmt.Errorf("findings[%d].level invalid: %v", i, fm["level"])
		}
		if sym, ok := fm["symptom"].(string); !ok || sym == "" {
			return fmt.Errorf("findings[%d].symptom must be non-empty string, got %v", i, fm["symptom"])
		}
		if cause, exists := fm["cause"]; !exists {
			return fmt.Errorf("findings[%d] missing cause", i)
		} else if cause != nil {
			if _, ok := cause.(string); !ok {
				return fmt.Errorf("findings[%d].cause must be string or null, got %T", i, cause)
			}
		}
		evRaw, ok := fm["evidence"].([]any)
		if !ok {
			return fmt.Errorf("findings[%d].evidence must be a non-null array, got %T", i, fm["evidence"])
		}
		for j, ev := range evRaw {
			em, ok := ev.(map[string]any)
			if !ok {
				return fmt.Errorf("findings[%d].evidence[%d] must be an object", i, j)
			}
			if pid, ok := em["probe_id"].(string); !ok || pid == "" {
				return fmt.Errorf("findings[%d].evidence[%d].probe_id must be non-empty string", i, j)
			}
			if fields, exists := em["fields"]; !exists {
				return fmt.Errorf("findings[%d].evidence[%d] missing fields", i, j)
			} else if fields != nil {
				if _, ok := fields.(map[string]any); !ok {
					return fmt.Errorf("findings[%d].evidence[%d].fields must be object or null, got %T", i, j, fields)
				}
			}
		}
		nextRaw, ok := fm["next"].([]any)
		if !ok {
			return fmt.Errorf("findings[%d].next must be a non-null array, got %T", i, fm["next"])
		}
		for j, nv := range nextRaw {
			nm, ok := nv.(map[string]any)
			if !ok {
				return fmt.Errorf("findings[%d].next[%d] must be an object", i, j)
			}
			if kind, ok := nm["kind"].(string); !ok || (kind != "verify" && kind != "fix") {
				return fmt.Errorf("findings[%d].next[%d].kind invalid: %v", i, j, nm["kind"])
			}
			if note, ok := nm["note"].(string); !ok || note == "" {
				return fmt.Errorf("findings[%d].next[%d].note must be non-empty string", i, j)
			}
		}
	}

	redactedRaw, ok := top["redacted"].([]any)
	if !ok {
		return fmt.Errorf("redacted must be a non-null array, got %T", top["redacted"])
	}
	for i, rv := range redactedRaw {
		rm, ok := rv.(map[string]any)
		if !ok {
			return fmt.Errorf("redacted[%d] must be an object", i)
		}
		for _, rk := range []string{"probe_id", "field", "reason"} {
			if v, ok := rm[rk].(string); !ok || v == "" {
				return fmt.Errorf("redacted[%d].%s must be non-empty string", i, rk)
			}
		}
		n, ok := rm["rows_affected"].(float64)
		if !ok || n < 0 || n != math.Trunc(n) {
			return fmt.Errorf("redacted[%d].rows_affected must be a non-negative integer", i)
		}
	}
	return nil
}
