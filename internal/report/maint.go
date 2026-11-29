package report

import "io"

// RenderMaintSummary renders an already collected maintenance summary.
func RenderMaintSummary(r *Report, w io.Writer) error { return RenderDomainText(r, w) }
