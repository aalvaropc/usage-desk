package render

import (
	"cmp"
	"fmt"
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
	stamp := date(r.At) + " " + r.At.Format(clockLayout)
	if age := oldestAnswer(r); age >= noticeAge {
		stamp += " · datos de " + ago(age)
	}
	p.title("TUS SUSCRIPCIONES", stamp)
	p.line()
	p.summary(r)
	p.line()
	p.line(p.style.paint(dim, cell("", labelWidth)+cell("TE QUEDA", leftWidth)+cell("SE RENUEVA", soonWidth+whenWidth)+"A ESTE PASO"))
	for _, s := range r.Sources {
		p.line()
		p.source(s, r.At)
	}
	return p.flush(w)
}

func (p *page) summary(r report.Limits) {
	if len(r.Summary.Ranking) == 0 {
		p.tag("USA AHORA", red, "ninguna: todas están casi agotadas o no responden")
	}
	for i, a := range r.Summary.Ranking {
		if i == 0 {
			p.tag("USA AHORA", green, adviceText(a, r.At)+p.style.paint(dim, "  → "+openHint(a.Source)))
			continue
		}
		text := adviceText(a, r.At)
		if !a.Expiring {
			text += renewal(a.Source, r.At)
		}
		p.tag("EN RESERVA", cyan, text)
	}
	for _, s := range r.Summary.Avoid {
		p.tag("EVITA", red, clean(s.Name)+": "+tightestText(s)+renewal(s, r.At))
	}
	for _, m := range r.Summary.Models {
		p.tag("OJO", yellow, fmt.Sprintf("%s en %s: %s", clean(m.Window.Model), clean(m.Source.Name), leftText(m.Window)))
	}
}

func (p *page) tag(label string, c color, text string) {
	p.line(p.style.strong(c, cell(label, tagWidth)), text)
}

func (p *page) source(s quota.Source, now time.Time) {
	if s.Status != quota.StatusOK {
		p.line(p.style.paint(bold, cell(heading(s), headWidth)), p.style.paint(dim, "○ "+statusNames[s.Status]))
		if s.Message != "" {
			p.line(p.style.paint(dim, "  "+clean(s.Message)))
		}
		return
	}
	state := s.State()
	p.line(p.style.paint(bold, cell(heading(s), headWidth)), p.style.paint(stateColor(state), "● "+stateNames[state]))
	if s.Stale {
		p.line(p.style.paint(yellow, "  dato de "+ago(now.Sub(s.FetchedAt))+": "+clean(s.Message)))
	}
	for _, w := range byDuration(s.Windows) {
		p.window(s.Vendor, w, now)
	}
	if len(s.Credits) > 0 {
		p.line(p.style.paint(cyan, "  + "+creditText(s.Credits, now)))
	}
	if p.style.Details && len(s.Models) > 0 {
		p.line(p.style.paint(dim, "  "+clean(strings.Join(s.Models, ", "))))
	}
}

func (p *page) window(vendor quota.Vendor, w quota.Window, now time.Time) {
	soon, when := "sin fecha", ""
	switch {
	case w.Untouched():
		soon = "sin empezar"
	case !w.ResetsAt.IsZero():
		soon, when = until(w.ResetsAt.Sub(now)), moment(w.ResetsAt, now)
	}
	gauge := cell(bar(w.Left())+" "+number(remaining(w.Left()), valueWidth), leftWidth)
	outlook := w.Outlook(now)
	verdict := p.style.paint(outlookColors[outlook], outlookNames[outlook])
	if pace, ok := w.Pace(now); ok && p.style.Details {
		verdict += p.style.paint(dim, " ("+decimal(pace)+"x)")
	}
	p.line(
		cell("  "+windowLabel(vendor, w), labelWidth),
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

func windowLabel(vendor quota.Vendor, w quota.Window) string {
	label := periodName(w)
	if w.Model != "" {
		return label + " " + w.Model
	}
	if vendor == quota.Claude && w.Duration == quota.FiveHours {
		return "Sesión (5 h)"
	}
	return label
}

func periodName(w quota.Window) string {
	switch w.Duration {
	case quota.FiveHours:
		return "5 horas"
	case quota.Week:
		return "Semana"
	case 0:
		return w.Name
	default:
		return spanText(w.Duration)
	}
}

func spanText(d time.Duration) string {
	if hours := int(d.Hours()); hours%hoursInDay != 0 {
		return fmt.Sprintf("%d horas", hours)
	}
	if days := int(d.Hours()) / hoursInDay; days > 1 {
		return fmt.Sprintf("%d días", days)
	}
	return "1 día"
}

func leftText(w quota.Window) string {
	return "queda " + remaining(w.Left()) + " " + ofPeriod(w)
}

func ofPeriod(w quota.Window) string {
	switch w.Duration {
	case quota.FiveHours:
		return "de las 5 h"
	case quota.Week:
		return "de la semana"
	case 0:
		return "de " + clean(w.Name)
	default:
		return "de " + spanText(w.Duration)
	}
}

func tightestText(s quota.Source) string {
	w, ok := s.Tightest()
	if !ok {
		return "sin límites"
	}
	return leftText(w)
}

func adviceText(a quota.Advice, now time.Time) string {
	if a.Expiring {
		return clean(a.Source.Name) + ": " + leftText(a.Window) + " y se pierde " + moment(a.Window.ResetsAt, now)
	}
	return clean(a.Source.Name) + ": " + tightestText(a.Source)
}

func renewal(s quota.Source, now time.Time) string {
	w, ok := s.Tightest()
	switch {
	case !ok:
		return ""
	case w.Untouched():
		return ", sin empezar"
	case w.ResetsAt.IsZero():
		return ""
	}
	return ", se renueva " + moment(w.ResetsAt, now)
}

func openHint(s quota.Source) string {
	if s.Vendor == quota.Codex {
		return clean(s.Command) + " (y /import para traer un chat de Claude)"
	}
	return clean(s.Command)
}

func creditText(credits []quota.Credit, now time.Time) string {
	first := credits[0].ExpiresAt
	text, verb := "1 reinicio gratis", "vence"
	if len(credits) > 1 {
		text, verb = fmt.Sprintf("%d reinicios gratis", len(credits)), "el primero vence"
	}
	if first.IsZero() {
		return text
	}
	return text + ", " + verb + " el " + date(first.In(now.Location()))
}

func byDuration(windows []quota.Window) []quota.Window {
	sorted := slices.Clone(windows)
	slices.SortStableFunc(sorted, func(a, b quota.Window) int { return cmp.Compare(a.Duration, b.Duration) })
	return sorted
}

func oldestAnswer(r report.Limits) time.Duration {
	var oldest time.Duration
	for _, s := range r.Sources {
		if s.Live() {
			oldest = max(oldest, r.At.Sub(s.FetchedAt))
		}
	}
	return oldest
}
