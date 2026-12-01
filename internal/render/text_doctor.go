package render

import (
	"cmp"
	"fmt"
	"io"

	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/report"
)

const (
	toolWidth   = 13
	sourceWidth = 27
	statusWidth = 15
)

func (t Text) Doctor(w io.Writer, r report.Doctor) error {
	p := t.page()
	for _, tool := range r.Tools {
		p.line(cell(tool.Name, toolWidth), clean(cmp.Or(tool.Path, "no está instalado")))
	}
	for _, place := range r.Locations {
		p.line(cell(place.Name, toolWidth), clean(place.Path))
	}
	p.line()
	for _, s := range r.Limits.Sources {
		p.line(cell(s.Name, sourceWidth), cell(doctorStatus(s), statusWidth), fmt.Sprintf("%d límites  ", len(s.Windows)), clean(s.Message))
	}
	return p.flush(w)
}

func doctorStatus(s quota.Source) string {
	switch {
	case s.Stale:
		return "dato antiguo"
	case s.Status == quota.StatusOK:
		return "ok"
	}
	return statusNames[s.Status]
}
