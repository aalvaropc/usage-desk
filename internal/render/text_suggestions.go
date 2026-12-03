package render

import (
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

func (p *page) suggestions(items []quota.Suggestion, now time.Time) {
	if len(items) == 0 {
		return
	}
	p.line()
	for _, s := range items {
		switch s.Reason {
		case quota.RenewingSoon:
			p.tag(p.tr("APROVECHA"), green, p.format("%s: queda %s de la semana; se renueva %s (%s).", clean(s.Source.Name), remaining(s.Window.Left()), p.until(s.Window.ResetsAt.Sub(now)), p.moment(s.Window.ResetsAt, now)))
		case quota.Underused:
			elapsed := 100 * (1 - float64(s.Window.ResetsAt.Sub(now))/float64(s.Window.Duration))
			p.tag(p.tr("USA MÁS"), cyan, p.format("%s: solo has usado %s y ya pasó %s de la semana.", clean(s.Source.Name), percent(s.Window.Used), percent(elapsed)))
		case quota.Rebalance:
			p.tag(p.tr("REPARTE"), cyan, p.format("Mueve trabajo de %s a %s: a %s le %s; %s tiene cuota disponible.", clean(s.From.Name), clean(s.Source.Name), clean(s.From.Name), p.leftText(s.FromWindow), clean(s.Source.Name)))
		}
	}
}
