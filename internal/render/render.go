package render

import (
	"io"

	"github.com/aalvaropc/usage-desk/internal/report"
)

type Renderer interface {
	Limits(w io.Writer, r report.Limits) error
	Models(w io.Writer, r report.Models) error
	Projects(w io.Writer, r report.Projects) error
	Trend(w io.Writer, r report.Trend) error
	Doctor(w io.Writer, r report.Doctor) error
}
