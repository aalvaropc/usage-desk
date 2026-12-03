package render

import (
	"io"
	"strconv"
	"strings"

	"github.com/aalvaropc/usage-desk/internal/history"
	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/report"
)

const (
	nameWidth      = 40
	countWidth     = 11
	outputWidth    = 11
	shareWidth     = 8
	subagentWidth  = 12
	trendNameWidth = 34
	shortID        = 4
)

var sparks = []rune("▁▂▃▄▅▆▇█")

func (t Text) Models(w io.Writer, r report.Models) error {
	p := t.page()
	p.title(p.tr("MODELOS USADOS"), p.periodNote(r.Days))
	for _, vendor := range quota.Vendors {
		p.vendorModels(vendor, r)
	}
	p.footer(len(r.Rows))
	return p.flush(w)
}

func (p *page) vendorModels(vendor quota.Vendor, r report.Models) {
	heading := ""
	for _, row := range r.Rows {
		if row.Vendor != vendor {
			continue
		}
		if h := strings.TrimSpace(strings.ToUpper(string(vendor)) + " " + p.accountLabel(row)); h != heading {
			heading = h
			p.line()
			p.line(p.style.paint(bold, cell(h, nameWidth)+number(p.tr("PETICIONES"), countWidth)+number(p.tr("SALIDA"), outputWidth)+number(p.tr("CACHÉ"), shareWidth)))
		}
		cache := noValue
		if v, ok := row.CacheShare(); ok {
			cache = share(v)
		}
		p.line(cell("  "+modelLabel(row), nameWidth), number(strconv.Itoa(row.Requests), countWidth), number(p.quantity(row.Output), outputWidth), number(cache, shareWidth))
	}
	gap, ok := r.Gaps[vendor]
	if !ok {
		return
	}
	if heading == "" {
		p.line()
		p.line(p.style.paint(bold, strings.ToUpper(string(vendor))))
	}
	p.line(p.style.paint(dim, "  "+p.gapText(gap)))
}

func (t Text) Projects(w io.Writer, r report.Projects) error {
	p := t.page()
	p.title(p.tr("PROYECTOS"), p.periodNote(r.Days))
	var last quota.Vendor
	for _, row := range r.Rows {
		if row.Vendor != last {
			last = row.Vendor
			p.line()
			p.line(p.style.paint(bold, cell(strings.ToUpper(string(last)), nameWidth)+number(p.tr("PETICIONES"), countWidth)+number(p.tr("PARTE"), shareWidth)+number(p.tr("SALIDA"), outputWidth)+number(p.tr("SUBAGENTES"), subagentWidth)))
		}
		subagents := noValue
		if row.Vendor == quota.Claude {
			subagents = share(row.SubagentShare())
		}
		part := float64(row.Requests) / float64(r.Requests(row.Vendor))
		p.line(cell("  "+row.Project, nameWidth), number(strconv.Itoa(row.Requests), countWidth), number(share(part), shareWidth), number(p.quantity(row.Output), outputWidth), number(subagents, subagentWidth))
	}
	p.footer(len(r.Rows))
	return p.flush(w)
}

func (t Text) Trend(w io.Writer, r report.Trend) error {
	p := t.page()
	p.title(p.tr("EVOLUCIÓN SEMANAL"), p.format("%% usado al final de cada día, %d días", r.Days))
	p.line()
	if len(r.Rows) == 0 {
		p.line(p.tr("Aún no hay lecturas. Cada ejecución de usage guarda una."))
	}
	for _, row := range r.Rows {
		line := cell(trendLabel(row), trendNameWidth) + sparkline(row, r) + "  " + number(percent(row.Latest()), valueWidth)
		if row.Rate != nil {
			line += "  +" + p.decimal(*row.Rate) + p.tr(" puntos/día")
		}
		p.line(line)
	}
	return p.flush(w)
}

func (p *page) footer(rows int) {
	p.line()
	if rows == 0 {
		p.line(p.tr("No hay actividad registrada en ese periodo."))
		return
	}
	p.line(p.style.paint(dim, p.tr("Los tokens no equivalen al porcentaje del límite: cada modelo pesa distinto.")))
}

func (p locale) periodNote(days int) string {
	if days == 1 {
		return p.tr("último día, solo esta máquina")
	}
	return p.format("últimos %d días, solo esta máquina", days)
}

func (p locale) accountLabel(row report.ModelRow) string {
	switch {
	case row.Vendor != quota.Claude:
		return ""
	case row.Account.ID == "":
		return p.tr("sin atribuir")
	case row.Account.Foreign:
		return p.format("otra cuenta (%s)", row.Account.ID[:min(shortID, len(row.Account.ID))])
	}
	return row.Account.Name
}

func modelLabel(row report.ModelRow) string {
	if row.Effort == "" {
		return row.Model
	}
	return row.Model + " (" + row.Effort + ")"
}

func (p locale) gapText(g history.Gap) string {
	var parts []string
	if g.Unidentified > 0 {
		parts = append(parts, p.format("%d registros sin identificar", g.Unidentified))
	}
	if g.Unreadable > 0 {
		parts = append(parts, p.format("%d archivos ilegibles", g.Unreadable))
	}
	return strings.Join(parts, ", ")
}

func trendLabel(row report.TrendRow) string {
	if row.Model == "" {
		return row.Name
	}
	return row.Name + " · " + row.Model
}

func sparkline(row report.TrendRow, r report.Trend) string {
	var b strings.Builder
	for i := r.Days - 1; i >= 0; i-- {
		used, ok := row.UsedOn(r.At.AddDate(0, 0, -i).Format(report.DayLayout))
		if !ok {
			b.WriteRune('·')
			continue
		}
		top := len(sparks) - 1
		b.WriteRune(sparks[max(0, min(top, int(used/percentScale*float64(top)+0.5)))])
	}
	return b.String()
}
