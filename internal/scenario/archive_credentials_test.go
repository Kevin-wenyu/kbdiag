package scenario

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Kevin-wenyu/kbdiag/internal/facts"
	"github.com/Kevin-wenyu/kbdiag/internal/report"
)

func TestArchiveCredentialFlags(t *testing.T) {
	c := v02Context("primary", "system", "local")
	cmd := `archive-helper --password TEST_SECRET --token "TEST_TOKEN" %p`
	s := facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{{Mode: "on", Command: &cmd}}}
	ready := facts.ArchiveReady{Status: facts.StatusOK}
	for name, r := range map[string]*report.Report{"archive": Archive(c, s, ready), "ha": HASummary(c, HASummaryData{Archive: s, Ready: ready})} {
		var out bytes.Buffer
		if err := r.WriteText(&out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "TEST_SECRET") || strings.Contains(out.String(), "TEST_TOKEN") {
			t.Errorf("%s text leaked:\n%s", name, out.String())
		}
		out.Reset()
		if err := r.WriteJSON(&out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "TEST_SECRET") || strings.Contains(out.String(), "TEST_TOKEN") || !strings.Contains(out.String(), "archive-helper --password <redacted> --token <redacted> %p") {
			t.Errorf("%s JSON leaked or malformed:\n%s", name, out.String())
		}
	}
	for _, safe := range []string{"cp -p %p /backup/%f", "ssh -p 22 user@host"} {
		cmdCopy := safe
		sSafe := facts.ArchiveStatus{Status: facts.StatusOK, Rows: []facts.Archiver{{Mode: "on", Command: &cmdCopy}}}
		r := Archive(c, sSafe, ready)
		var out bytes.Buffer
		if err := r.WriteJSON(&out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), safe) || strings.Contains(out.String(), "<redacted>") {
			t.Errorf("safe command %q wrongly redacted in JSON:\n%s", safe, out.String())
		}
	}
}
