package render

import (
	"cmp"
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
		p.line(cell(tool.Name, toolWidth), clean(cmp.Or(tool.Path, p.tr("no está instalado"))))
	}
	for _, place := range r.Locations {
		p.line(cell(p.tr(place.Name), toolWidth), clean(place.Path))
	}
	p.line()
	for _, s := range r.Limits.Sources {
		p.line(cell(s.Name, sourceWidth), cell(p.doctorStatus(s), statusWidth), p.format("%d límites  ", len(s.Windows)), clean(p.sourceMessage(s)))
	}
	return p.flush(w)
}

func (p locale) doctorStatus(s quota.Source) string {
	switch {
	case s.Stale:
		return p.tr("dato antiguo")
	case s.Status == quota.StatusOK:
		return "ok"
	}
	return p.tr(statusNames[s.Status])
}
