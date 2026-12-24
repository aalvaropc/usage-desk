package render

import (
	"cmp"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/report"
)

const (
	tagWidth   = 12
	labelWidth = 20
	leftWidth  = 18
	soonWidth  = 17
	whenWidth  = 20
	valueWidth = 4
	headWidth  = labelWidth + leftWidth + soonWidth + whenWidth
	noticeAge  = 20 * time.Second
	noValue    = "–"
)

var stateNames = map[quota.State]string{
	quota.StateUnknown:   "sin datos",
	quota.StateAvailable: "disponible",
	quota.StateLow:       "poco margen",
	quota.StateCritical:  "casi agotado",
	quota.StateExhausted: "agotado",
}

var statusNames = map[quota.Status]string{
	quota.StatusUnconfigured: "por configurar",
	quota.StatusNoSession:    "sin sesión",
	quota.StatusError:        "no disponible",
}

var outlookNames = map[quota.Outlook]string{
	quota.OutlookUnknown: noValue,
	quota.OutlookEnough:  "alcanza",
	quota.OutlookTight:   "va justo",
	quota.OutlookShort:   "no alcanza",
}

var outlookColors = map[quota.Outlook]color{
	quota.OutlookUnknown: dim,
	quota.OutlookEnough:  green,
	quota.OutlookTight:   yellow,
	quota.OutlookShort:   yellow,
}

func (t Text) Limits(w io.Writer, r report.Limits) error {
	p := t.page()
	stamp := p.date(r.At) + " " + r.At.Format(clockLayout)
	if age := oldestAnswer(r); age >= noticeAge {
		stamp += p.format(" · datos de %s", p.ago(age))
	}
	p.title(p.tr("TUS SUSCRIPCIONES"), stamp)
	p.line()
	p.summary(r)
	p.suggestions(r.Summary.Suggestions, r.At)
	p.line()
	p.line(p.style.paint(dim, cell("", labelWidth)+cell(p.tr("TE QUEDA"), leftWidth)+cell(p.tr("SE RENUEVA"), soonWidth+whenWidth)+p.tr("A ESTE PASO")))
	for _, s := range r.Sources {
		p.line()
		p.source(s, r.At)
	}
	return p.flush(w)
}

func (p *page) summary(r report.Limits) {
	if r.Refreshing {
		p.tag(p.tr("ACTUALIZANDO"), cyan, p.tr("Mostrando la última lectura. Ejecuta usage de nuevo en unos segundos o usa usage --fresh para esperar."))
	}
	if len(r.Summary.Ranking) == 0 && !r.Refreshing {
		p.tag(p.tr("USA AHORA"), red, p.tr("ninguna: todas están casi agotadas o no responden"))
	}
	for i, a := range r.Summary.Ranking {
		if i == 0 {
			p.tag(p.tr("USA AHORA"), green, p.adviceText(a, r.At)+p.style.paint(dim, "  → "+p.openHint(a.Source)))
			continue
		}
		text := p.adviceText(a, r.At)
		if !a.Expiring {
			text += p.renewal(a.Source, r.At)
		}
		p.tag(p.tr("EN RESERVA"), cyan, text)
	}
	for _, s := range r.Summary.Avoid {
		line := clean(s.Name) + ": " + p.tightestText(s) + p.renewal(s, r.At)
		if credits := s.ActiveCredits(r.At); len(credits) > 0 {
			line += " (" + p.creditText(credits, r.At) + ")"
		}
		p.tag(p.tr("EVITA"), red, line)
	}
	for _, m := range r.Summary.Models {
		p.tag(p.tr("OJO"), yellow, p.format("%s en %s: %s", clean(m.Window.Model), clean(m.Source.Name), p.leftText(m.Window)))
	}
}

func (p *page) tag(label string, c color, text string) {
	p.line(p.style.strong(c, cell(label, tagWidth)), " ", text)
}

func (p *page) source(s quota.Source, now time.Time) {
	if s.Status != quota.StatusOK {
		p.line(p.style.paint(bold, cell(heading(s), headWidth)), p.style.paint(dim, "○ "+p.tr(statusNames[s.Status])))
		if s.Message != "" {
			p.line(p.style.paint(dim, "  "+clean(p.sourceMessage(s))))
		}
		return
	}
	state := s.StateAt(now)
	if s.Stale {
		state = s.State()
	}
	p.line(p.style.paint(bold, cell(heading(s), headWidth)), p.style.paint(stateColor(state), "● "+p.tr(stateNames[state])))
	if s.Stale {
		p.line(p.style.paint(yellow, p.format("  dato de %s: %s", p.ago(now.Sub(s.FetchedAt)), clean(p.sourceMessage(s)))))
	}
	for _, w := range byDuration(s.Windows) {
		p.window(s.Vendor, w, now, !s.Stale && !s.BlockedWindow(w, now))
	}
	if credits := s.ActiveCredits(now); len(credits) > 0 {
		p.line(p.style.paint(cyan, "  + "+p.creditText(credits, now)))
	}
	if p.style.Details && len(s.Models) > 0 {
		p.line(p.style.paint(dim, "  "+clean(strings.Join(s.Models, ", "))))
	}
}

func (p *page) window(vendor quota.Vendor, w quota.Window, now time.Time, trusted bool) {
	soon, when := p.tr("sin fecha"), ""
	switch {
	case w.Untouched():
		soon = p.tr("sin empezar")
	case !w.ResetsAt.IsZero():
		soon, when = p.until(w.ResetsAt.Sub(now)), p.moment(w.ResetsAt, now)
	}
	gauge := cell(bar(w.Left())+" "+number(remaining(w.Left()), valueWidth), leftWidth)
	outlook := w.Outlook(now)
	if !trusted {
		outlook = quota.OutlookUnknown
	}
	verdict := p.style.paint(outlookColors[outlook], p.tr(outlookNames[outlook]))
	if pace, ok := w.Pace(now); ok && p.style.Details && trusted {
		verdict += p.style.paint(dim, " ("+p.decimal(pace)+"x)")
	}
	p.line(
		cell("  "+p.windowLabel(vendor, w), labelWidth),
		p.style.paint(stateColor(quota.StateFor(w.Left())), gauge),
		cell(soon, soonWidth),
		p.style.paint(dim, cell(when, whenWidth)),
		verdict,
	)
}

func heading(s quota.Source) string {
	brand, rest, _ := strings.Cut(s.Name, " ")
	name := strings.TrimSpace(strings.ToUpper(brand) + " " + rest)
	if s.Plan != "" {
		name += " · " + s.Plan
	}
	return name
}

func (p locale) windowLabel(vendor quota.Vendor, w quota.Window) string {
	label := p.periodName(w)
	if w.Model != "" {
		return label + " " + w.Model
	}
	if vendor == quota.Claude && w.Duration == quota.FiveHours {
		return p.tr("Sesión (5 h)")
	}
	return label
}

func (p locale) periodName(w quota.Window) string {
	switch w.Duration {
	case quota.FiveHours:
		return p.tr("5 horas")
	case quota.Week:
		return p.tr("Semana")
	case 0:
		return w.Name
	default:
		return p.spanText(w.Duration)
	}
}

func (p locale) spanText(d time.Duration) string {
	if hours := int(d.Hours()); hours%hoursInDay != 0 {
		return p.format("%d horas", hours)
	}
	if days := int(d.Hours()) / hoursInDay; days > 1 {
		return p.format("%d días", days)
	}
	return p.tr("1 día")
}

func (p locale) leftText(w quota.Window) string {
	return p.format("queda %s %s", remaining(w.Left()), p.ofPeriod(w))
}

func (p locale) ofPeriod(w quota.Window) string {
	switch w.Duration {
	case quota.FiveHours:
		return p.tr("de las 5 h")
	case quota.Week:
		return p.tr("de la semana")
	case 0:
		return p.format("de %s", clean(w.Name))
	default:
		return p.format("de %s", p.spanText(w.Duration))
	}
}

func (p locale) tightestText(s quota.Source) string {
	w, ok := s.Tightest()
	if !ok {
		return p.tr("sin límites")
	}
	return p.leftText(w)
}

func (p locale) adviceText(a quota.Advice, now time.Time) string {
	if a.Expiring {
		return p.format("%s: %s y se pierde %s", clean(a.Source.Name), p.leftText(a.Window), p.moment(a.Window.ResetsAt, now))
	}
	return clean(a.Source.Name) + ": " + p.tightestText(a.Source)
}

func (p locale) renewal(s quota.Source, now time.Time) string {
	w, ok := s.Tightest()
	switch {
	case !ok:
		return ""
	case w.Untouched():
		return p.tr(", sin empezar")
	case w.ResetsAt.IsZero():
		return ""
	}
	return p.format(", se renueva %s", p.moment(w.ResetsAt, now))
}

func (p locale) openHint(s quota.Source) string {
	if s.Vendor == quota.Codex {
		return clean(s.Command) + p.tr(" (y /import para traer un chat de Claude)")
	}
	return clean(s.Command)
}

func (p locale) creditText(credits []quota.Credit, now time.Time) string {
	first := credits[0].ExpiresAt
	text := p.tr("1 reinicio gratis")
	suffix := ", vence %s"
	if len(credits) > 1 {
		text = p.format("%d reinicios gratis", len(credits))
		suffix = ", el primero vence %s"
	}
	if first.IsZero() {
		return text
	}
	return text + p.format(suffix, p.moment(first, now))
}

func byDuration(windows []quota.Window) []quota.Window {
	sorted := slices.Clone(windows)
	slices.SortStableFunc(sorted, func(a, b quota.Window) int { return cmp.Compare(a.Duration, b.Duration) })
	return sorted
}

func oldestAnswer(r report.Limits) time.Duration {
	var oldest time.Duration
	for _, s := range r.Sources {
		if s.Live() || (r.Refreshing && s.Status == quota.StatusOK) {
			oldest = max(oldest, r.At.Sub(s.FetchedAt))
		}
	}
	return oldest
}
