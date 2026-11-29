package report

import "io"

// RenderInstSummary renders version/mode, parameters and license evidence.
func RenderInstSummary(r *Report, w io.Writer) error { return RenderDomainText(r, w) }
