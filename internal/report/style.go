package report

import (
	"io"
	"os"
	"strconv"
	"strings"
)

// termWidth detects the live terminal width in columns for adaptive SQL
// truncation. Order: TTY ioctl -> COLUMNS env -> fallback (120 for non-TTY).
func termWidth(w io.Writer) int {
	if f, ok := w.(*os.File); ok {
		if fi, err := f.Stat(); err == nil && (fi.Mode()&os.ModeCharDevice) != 0 {
			if cols := ttyWidth(f.Fd()); cols > 0 {
				return cols
			}
		}
	}
	if s := os.Getenv("COLUMNS"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 40 {
			return n
		}
	}
	return 120
}

// palette emits standard 16-color ANSI codes only when writing to a real
// interactive terminal (and neither NO_COLOR nor TERM=dumb is set).
// Every structural glyph in kbdiag is strictly 7-bit ASCII so non-UTF-8
// terminals (LANG=C, GBK/GB18030, bastion web terminals) never garble.
type palette struct {
	on bool
}

func paletteFor(w io.Writer) palette {
	if os.Getenv("NO_COLOR") != "" || strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return palette{on: false}
	}
	f, ok := w.(*os.File)
	if !ok {
		return palette{on: false}
	}
	fi, err := f.Stat()
	if err != nil {
		return palette{on: false}
	}
	return palette{on: (fi.Mode() & os.ModeCharDevice) != 0}
}

func (p palette) wrap(code, s string) string {
	if !p.on || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p palette) bold(s string) string   { return p.wrap("1", s) }
func (p palette) dim(s string) string    { return p.wrap("2", s) }
func (p palette) red(s string) string    { return p.wrap("1;31", s) }
func (p palette) green(s string) string  { return p.wrap("1;32", s) }
func (p palette) yellow(s string) string { return p.wrap("1;33", s) }
func (p palette) cyan(s string) string   { return p.wrap("1;36", s) }

func (p palette) verdict(v string) string {
	switch v {
	case "OK":
		return p.green(v)
	case "WARN":
		return p.yellow(v)
	case "FAIL":
		return p.red(v)
	default:
		return p.cyan(v)
	}
}
