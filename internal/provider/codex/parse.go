package codex

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const creditAvailable = "available"

type answer struct {
	Limits  limit            `json:"rateLimits"`
	ByID    map[string]limit `json:"rateLimitsByLimitId"`
	Credits struct {
		Items []credit `json:"credits"`
	} `json:"rateLimitResetCredits"`
}

type limit struct {
	ID        string  `json:"limitId"`
	Name      string  `json:"limitName"`
	Plan      string  `json:"planType"`
	Primary   *window `json:"primary"`
	Secondary *window `json:"secondary"`
}

type window struct {
	Used    float64 `json:"usedPercent"`
	Minutes int64   `json:"windowDurationMins"`
	Resets  int64   `json:"resetsAt"`
}

type credit struct {
	Status  string `json:"status"`
	Expires int64  `json:"expiresAt"`
}

func parse(raw []byte) (quota.Source, error) {
	var out answer
	if err := json.Unmarshal(raw, &out); err != nil {
		return quota.Source{}, i18n.Errorf("respuesta de Codex no válida: %w", err)
	}
	source := base()
	source.Status = quota.StatusOK
	source.Plan = quota.PlanName(out.Limits.Plan)
	source.Windows = out.Limits.windows("")
	if len(source.Windows) == 0 {
		return quota.Source{}, i18n.Errorf("respuesta de Codex sin límites")
	}
	for _, id := range slices.Sorted(maps.Keys(out.ByID)) {
		if id == out.Limits.ID {
			continue
		}
		extra := out.ByID[id]
		source.Windows = append(source.Windows, extra.windows(cmp.Or(extra.Name, id))...)
	}
	source.Credits = availableCredits(out.Credits.Items)
	return source, nil
}

func (l limit) windows(model string) []quota.Window {
	var out []quota.Window
	for _, w := range []*window{l.Primary, l.Secondary} {
		if w == nil || w.Minutes <= 0 {
			continue
		}
		out = append(out, quota.Window{
			Model:    model,
			Used:     w.Used,
			ResetsAt: fromUnix(w.Resets),
			Duration: time.Duration(w.Minutes) * time.Minute,
		})
	}
	return out
}

func availableCredits(items []credit) []quota.Credit {
	var out []quota.Credit
	for _, c := range items {
		if c.Status == creditAvailable {
			out = append(out, quota.Credit{ExpiresAt: fromUnix(c.Expires)})
		}
	}
	slices.SortFunc(out, func(a, b quota.Credit) int {
		if a.ExpiresAt.IsZero() != b.ExpiresAt.IsZero() {
			if a.ExpiresAt.IsZero() {
				return 1
			}
			return -1
		}
		return a.ExpiresAt.Compare(b.ExpiresAt)
	})
	return out
}

func fromUnix(seconds int64) time.Time {
	if seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}
