// Package report is the output contract (PRD §5): one Report per command,
// rendered as text or JSON, plus the verdict → exit code mapping.
package report

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/rule"
)

type Report struct {
	clusterEventsLimit *int
	xidBytes           int
	maintScope         maintScope
	Command            string           `json:"command"`
	Verdict            rule.Verdict     `json:"verdict"`
	Context            Context          `json:"context"`
	Data               map[string]Probe `json:"data"`
	Findings           []Finding        `json:"findings"`
	Redacted           []Redacted       `json:"redacted"`

	// text layouts that need more than Data; not part of JSON
	connTarget     facts.Context
	sessions       *sessionsView
	locks          *locksView
	session        *sessionView
	txn            *txnView
	slots          *slotsView
	statusActivity []facts.Wait
	layout         func(*Report, io.Writer) error // the v0.2 commands' text layouts
	// constitution renders the whole v2.5 text output (header, sections,
	// NEXT) for the ha/wal domain commands; when set it owns WriteTextAt.
	constitution func(*Report, io.Writer) error
}

type Context struct {
	Version      string `json:"version"`
	DatabaseMode string `json:"database_mode,omitempty"`
	Role         string `json:"role"`
	Location     string `json:"location"`
	User         string `json:"user"`
	Database     string `json:"database,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
	CollectedAt  string `json:"collected_at"`
}

type Probe struct {
	Status    facts.Status   `json:"status"`
	Reason    *string        `json:"reason"`
	Columns   []string       `json:"columns"`
	Rows      [][]any        `json:"rows"`
	Truncated int            `json:"truncated"`
	Meta      map[string]any `json:"meta,omitempty"`
}

type Finding struct {
	ID       string     `json:"id"`
	Level    rule.Level `json:"level"`
	Symptom  string     `json:"symptom"`
	Evidence []Evidence `json:"evidence"`
	Cause    *string    `json:"cause"`
	Next     []Next     `json:"next"`
}

type Evidence struct {
	ProbeID string         `json:"probe_id"`
	Fields  map[string]any `json:"fields"`
}

type Next struct {
	Kind    string `json:"kind"`
	Command string `json:"command,omitempty"`
	SQL     string `json:"sql,omitempty"`
	Note    string `json:"note"`
}

type Redacted struct {
	ProbeID      string `json:"probe_id"`
	Field        string `json:"field"`
	Reason       string `json:"reason"`
	RowsAffected int    `json:"rows_affected"`
}

func New(command string, c facts.Context, r rule.Result) *Report {
	rep := &Report{
		xidBytes:   c.Caps.XIDBytes,
		connTarget: c,
		Command:    command,
		Verdict:    r.Verdict,
		Context: Context{
			Version:      c.Version,
			DatabaseMode: c.Caps.DatabaseMode,
			Role:         c.Role,
			Location:     c.Location,
			User:         c.User,
			Database:     c.Database,
			Endpoint:     c.Endpoint,
			CollectedAt:  c.CollectedAt.Truncate(time.Second).Format(time.RFC3339),
		},
		Data:     map[string]Probe{},
		Findings: []Finding{},
		Redacted: []Redacted{},
	}
	if command == "inst.summary" {
		rep.constitution = RenderInstSummary
	}
	if command == "maint.summary" {
		rep.constitution = RenderMaintSummary
	}
	for _, f := range r.Findings {
		out := Finding{ID: f.ID, Level: f.Level, Symptom: f.Symptom, Cause: f.Cause, Evidence: []Evidence{}, Next: []Next{}}
		for _, e := range f.Evidence {
			out.Evidence = append(out.Evidence, Evidence{ProbeID: e.ProbeID, Fields: e.Fields})
		}
		for _, n := range f.Next {
			if f.ID == "slot.inactive" && n.Command == "kbdiag status" {
				out.Symptom += ". Check the downstream subscriber/consumer on its own host; downstream address unknown."
				continue
			}
			if (command != "repl" && command != "cluster") || !otherNode(n.Note) {
				n.Command = withConnectionTarget(n.Command, c)
			}
			out.Next = append(out.Next, Next(n))
		}
		rep.Findings = append(rep.Findings, out)
	}
	return rep
}

func withConnectionTarget(command string, c facts.Context) string {
	if c.Endpoint == "" || !strings.HasPrefix(command, "kbdiag ") {
		return command
	}

	var args []string
	host := c.Host
	if host == "" && c.Location == "local" {
		host = "/tmp"
	}
	if host != "" && !hasFlag(command, "-h", "--host") {
		args = append(args, "-h", shellWord(host))
	}
	if c.Port != 0 && !hasFlag(command, "-p", "--port") {
		args = append(args, "-p", fmt.Sprint(c.Port))
	}
	if c.User != "" && !hasFlag(command, "-U", "--user") {
		args = append(args, "-U", shellWord(c.User))
	}
	if c.Database != "" && !hasFlag(command, "-d", "--dbname") {
		args = append(args, "-d", shellWord(c.Database))
	}
	if c.SSLMode != "" && !hasFlag(command, "--sslmode") {
		args = append(args, "--sslmode", shellWord(c.SSLMode))
	}
	if len(args) == 0 {
		return command
	}
	return "kbdiag " + strings.Join(args, " ") + strings.TrimPrefix(command, "kbdiag")
}

func hasFlag(command string, names ...string) bool {
	for _, field := range splitShellTokens(command) {
		for _, name := range names {
			if field == name || strings.HasPrefix(field, name+"=") {
				return true
			}
		}
	}
	return false
}

func hasDatabaseFlag(command string) bool { return hasFlag(command, "-d", "--dbname") }

func shellWord(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// AddProbe records one probe's table. Rows beyond limit are counted in
// truncated, not shown; limit <= 0 shows everything. A probe that is not ok
// never carries rows (PRD §5).
func (r *Report) AddProbe(id string, st facts.Status, reason string, cols []string, rows [][]any, limit int) {
	p := Probe{Status: st, Columns: cols, Rows: [][]any{}}
	if reason != "" {
		p.Reason = &reason
	}
	if st == facts.StatusOK {
		if limit > 0 && len(rows) > limit {
			p.Truncated = len(rows) - limit
			rows = rows[:limit]
		}
		p.Rows = append(p.Rows, rows...)
	}
	r.Data[id] = p
}

// SetProbeMeta attaches optional additive metadata to an already recorded probe
// without modifying its columns or rows contract.
func (r *Report) SetProbeMeta(id string, meta map[string]any) {
	if len(meta) == 0 {
		return
	}
	p, ok := r.Data[id]
	if !ok {
		return
	}
	p.Meta = meta
	r.Data[id] = p
}

func (r *Report) AddRedacted(rs []facts.Redaction) {
	for _, x := range rs {
		r.Redacted = append(r.Redacted, Redacted(x))
	}
}

// ExitCode maps a verdict to the Nagios-style exit code (PRD §5).
func ExitCode(v rule.Verdict) int {
	switch v {
	case rule.VerdictOK:
		return 0
	case rule.VerdictWARN:
		return 1
	case rule.VerdictFAIL:
		return 2
	default:
		return 3
	}
}

const (
	ExitUsage       = 64
	ExitUnavailable = 69
)
