package collect

import (
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

var errRefreshing = i18n.Errorf("actualizando en segundo plano")

// Snapshot reads existing answers without starting any provider. It returns ok
// only when at least one source has usable data for its current identity.
// Missing providers get placeholders and are refreshed with the old answers.
func (c Collector) Snapshot() (sources []quota.Source, refresh, ok bool) {
	cached := c.Cache.load()
	now := c.Now()
	for _, p := range c.Providers {
		info := p.Info()
		e := cached[info.Key].ownedBy(info.Identity)
		var current []quota.Source
		readyErr := p.Ready()
		switch {
		case readyErr != nil:
			current = c.failed(info, e, readyErr).sources
		case e.reusable(now):
			current = append([]quota.Source(nil), e.Sources...)
			for i := range current {
				current[i].Credits = unexpiredCredits(current[i].Credits, now)
			}
		default:
			exe, err := c.Locate(info.Binary)
			switch {
			case err != nil:
				current = c.failed(info, e, err).sources
			case e.Blocked == exe.Fingerprint && e.Blocked != "":
				current = c.failed(info, e, errBlocked).sources
			case e.PausedTo.After(now):
				current = c.failed(info, e, i18n.Errorf("tardó demasiado; se reintenta en %s", e.PausedTo.Sub(now).Round(time.Second))).sources
			case e.recentFailure(exe.Fingerprint, now):
				current = c.cachedFailure(info, e).sources
			default:
				current = e.stale(errRefreshing, now)
				if len(current) == 0 {
					current = notice(info, quota.StatusError, errRefreshing)
				}
				refresh = true
			}
		}
		sources = append(sources, current...)
	}
	for _, s := range sources {
		if s.Status == quota.StatusOK && len(s.Windows) > 0 {
			return sources, refresh, true
		}
	}
	return nil, false, false
}
