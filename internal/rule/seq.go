package rule

import (
	"fmt"
	"math/big"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
)

// SeqLeft is how many more values nextval can hand out before the sequence
// passes its limit, and how much of its range is used. Exact arithmetic:
// bigint sequences span the whole int64 range. ok is false for a sequence
// never called (or not readable).
func SeqLeft(s facts.Sequence) (left *big.Int, used float64, ok bool) {
	if s.LastValue == nil || s.IncrementBy == 0 {
		return nil, 0, false
	}
	last, inc := big.NewInt(*s.LastValue), big.NewInt(s.IncrementBy)
	var room, span *big.Int
	if s.IncrementBy > 0 {
		room = new(big.Int).Sub(big.NewInt(s.MaxValue), last)
		span = new(big.Int).Sub(big.NewInt(s.MaxValue), big.NewInt(s.StartValue))
	} else {
		room = new(big.Int).Sub(last, big.NewInt(s.MinValue))
		span = new(big.Int).Sub(big.NewInt(s.StartValue), big.NewInt(s.MinValue))
		inc.Neg(inc)
	}
	if room.Sign() < 0 {
		room.SetInt64(0)
	}
	left = new(big.Int).Quo(room, inc)
	if span.Sign() <= 0 {
		return left, 1, true
	}
	r, _ := new(big.Float).Quo(new(big.Float).SetInt(new(big.Int).Sub(span, room)), new(big.Float).SetInt(span)).Float64()
	// a value before the start (a cycle wrapped, a setval below it) counts
	// as nothing used
	return left, min(1, max(0, r)), true
}

// Seq fails a sequence that cannot hand out another value: nextval errors,
// so every insert that uses it fails now. The line is the sequence's own
// limit. One that cycles wraps instead. How close is too close has no
// objective line and is only shown. Not judged on a standby: its copy of a
// sequence is the WAL record, written up to 32 values ahead of the
// primary's, so it can read "at the limit" while the primary still has
// values, and a standby inserts nothing anyway.
func Seq(l facts.SeqList, role string) Result {
	judge, unknown := collected(l.Status)
	if !judge {
		return Result{Verdict: verdictOf(nil, unknown)}
	}
	unknown = len(l.Redacted()) > 0
	if role == "standby" {
		return Result{Verdict: verdictOf(nil, unknown)}
	}
	var fs []Finding
	for _, s := range l.Rows {
		left, _, ok := SeqLeft(s)
		if !ok || s.Cycle || left.Sign() > 0 {
			continue
		}
		name := s.Schemaname + "." + s.Sequencename
		limit := s.MaxValue
		if s.IncrementBy < 0 {
			limit = s.MinValue
		}
		symptom := fmt.Sprintf("sequence %s (%s) is at %d, its limit is %d: nextval fails, so inserts that use it fail",
			name, s.DataType, *s.LastValue, limit)
		evFields := map[string]any{
			"schemaname": s.Schemaname, "sequencename": s.Sequencename, "data_type": s.DataType, "last_value": *s.LastValue,
			"min_value": s.MinValue, "max_value": s.MaxValue, "increment_by": s.IncrementBy,
		}
		if s.CacheSize > 1 {
			symptom = fmt.Sprintf("sequence %s (%s) reached %d (limit %d, cache_size=%d): new nextval allocations fail; existing sessions may still use cached values until exhausted",
				name, s.DataType, *s.LastValue, limit, s.CacheSize)
			evFields["cache_size"] = s.CacheSize
		}
		cause, next := seqFix(s)
		f := Finding{
			ID:       "seq.exhausted",
			Level:    LevelFAIL,
			Symptom:  symptom,
			Evidence: []Evidence{{ProbeID: facts.SeqListID, Fields: evFields}},
		}
		if cause != "" {
			f.Cause = &cause
		}
		if next != nil {
			f.Next = []Next{*next}
		}
		fs = append(fs, f)
	}
	return Result{Verdict: verdictOf(fs, unknown), Findings: fs}
}

// seqFix moves the limit that stops the sequence: its own MAXVALUE
// (MINVALUE descending) when it was set short of the type's bound, else the
// type, int and smallint to bigint (the column behind them first). When a
// bigint sequence has reached int64's bound, no valid ALTER SEQUENCE exists,
// so seqFix returns an explanation for Finding.Cause and a nil Next to keep
// every JSON findings[].next[] entry compliant with the PRD action contract.
func seqFix(s facts.Sequence) (cause string, next *Next) {
	name, note := qualified(s.Schemaname, s.Sequencename), ""
	if hasControl(s.Schemaname + s.Sequencename) {
		name, note = "<sequence>", "the name has control characters and is shown escaped: take it from kbdiag object seq --json; "
	}
	lo, hi := typeBounds(s.DataType)
	own := s.IncrementBy > 0 && s.MaxValue < hi || s.IncrementBy < 0 && s.MinValue > lo
	if !own && s.DataType != "bigint" {
		return "", &Next{Kind: "fix", SQL: "ALTER SEQUENCE " + name + " AS bigint", Note: note + "the column it feeds must become bigint first (ALTER TABLE ... ALTER COLUMN ... TYPE bigint rewrites the table)"}
	}
	clause, what := "MAXVALUE <higher>", "its MAXVALUE"
	if s.IncrementBy < 0 {
		clause, what = "MINVALUE <lower>", "its MINVALUE"
	}
	if !own {
		bound := "int64 max (9223372036854775807)"
		if s.IncrementBy < 0 {
			bound = "int64 min (-9223372036854775808)"
		}
		return note + "a bigint sequence has reached " + bound + " and cannot be extended further: plan a new key", nil
	}
	return "", &Next{Kind: "fix", SQL: "ALTER SEQUENCE " + name + " " + clause, Note: note + "it stops at " + what + ", short of what its type allows"}
}

// typeBounds are the ranges of the sequence types.
func typeBounds(t string) (lo, hi int64) {
	switch t {
	case "smallint":
		return -1 << 15, 1<<15 - 1
	case "integer":
		return -1 << 31, 1<<31 - 1
	}
	return -1 << 63, 1<<63 - 1
}
