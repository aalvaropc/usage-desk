package render

import (
	"fmt"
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
	p.title("MODELOS USADOS", periodNote(r.Days))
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
		if h := strings.TrimSpace(strings.ToUpper(string(vendor)) + " " + accountLabel(row)); h != heading {
			heading = h
			p.line()
			p.line(p.style.paint(bold, cell(h, nameWidth)+number("PETICIONES", countWidth)+number("SALIDA", outputWidth)+number("CACHÉ", shareWidth)))
		}
		cache := noValue
		if v, ok := row.CacheShare(); ok {
			cache = share(v)
		}
		p.line(cell("  "+modelLabel(row), nameWidth), number(strconv.Itoa(row.Requests), countWidth), number(quantity(row.Output), outputWidth), number(cache, shareWidth))
	}
	gap, ok := r.Gaps[vendor]
	if !ok {
		return
	}
	if heading == "" {
		p.line()
		p.line(p.style.paint(bold, strings.ToUpper(string(vendor))))
	}
	p.line(p.style.paint(dim, "  "+gapText(gap)))
}

func (t Text) Projects(w io.Writer, r report.Projects) error {
	p := t.page()
	p.title("PROYECTOS", periodNote(r.Days))
	var last quota.Vendor
	for _, row := range r.Rows {
		if row.Vendor != last {
			last = row.Vendor
			p.line()
			p.line(p.style.paint(bold, cell(strings.ToUpper(string(last)), nameWidth)+number("PETICIONES", countWidth)+number("PARTE", shareWidth)+number("SALIDA", outputWidth)+number("SUBAGENTES", subagentWidth)))
		}
		subagents := noValue
		if row.Vendor == quota.Claude {
			subagents = share(row.SubagentShare())
		}
		part := float64(row.Requests) / float64(r.Requests(row.Vendor))
		p.line(cell("  "+row.Project, nameWidth), number(strconv.Itoa(row.Requests), countWidth), number(share(part), shareWidth), number(quantity(row.Output), outputWidth), number(subagents, subagentWidth))
	}
	p.footer(len(r.Rows))
	return p.flush(w)
}

func (t Text) Trend(w io.Writer, r report.Trend) error {
	p := t.page()
	p.title("EVOLUCIÓN SEMANAL", fmt.Sprintf("%% usado al final de cada día, %d días", r.Days))
	p.line()
	if len(r.Rows) == 0 {
		p.line("Aún no hay lecturas. Cada ejecución de usage guarda una.")
	}
	for _, row := range r.Rows {
		line := cell(trendLabel(row), trendNameWidth) + sparkline(row, r) + "  " + number(percent(row.Latest()), valueWidth)
		if row.Rate != nil {
			line += "  +" + decimal(*row.Rate) + " puntos/día"
		}
		p.line(line)
	}
	return p.flush(w)
}

func (p *page) footer(rows int) {
	p.line()
	if rows == 0 {
		p.line("No hay actividad registrada en ese periodo.")
		return
	}
	p.line(p.style.paint(dim, "Los tokens no equivalen al porcentaje del límite: cada modelo pesa distinto."))
}

func periodNote(days int) string {
	if days == 1 {
		return "último día, solo esta máquina"
	}
	return fmt.Sprintf("últimos %d días, solo esta máquina", days)
}

func accountLabel(row report.ModelRow) string {
	switch {
	case row.Vendor != quota.Claude:
		return ""
	case row.Account.ID == "":
		return "sin atribuir"
	case row.Account.Foreign:
		return "otra cuenta (" + row.Account.ID[:min(shortID, len(row.Account.ID))] + ")"
	}
	return row.Account.Name
}

func modelLabel(row report.ModelRow) string {
	if row.Effort == "" {
		return row.Model
	}
	return row.Model + " (" + row.Effort + ")"
}

func gapText(g history.Gap) string {
	var parts []string
	if g.Unidentified > 0 {
		parts = append(parts, fmt.Sprintf("%d registros sin identificar", g.Unidentified))
	}
	if g.Unreadable > 0 {
		parts = append(parts, fmt.Sprintf("%d archivos ilegibles", g.Unreadable))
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
