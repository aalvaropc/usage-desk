package quota

import (
	"strings"
	"time"
)

const (
	FiveHours = 5 * time.Hour
	Week      = 7 * 24 * time.Hour
)

const (
	KeyFiveHours = "5h"
	KeyWeekly    = "weekly"
	keySeparator = ":"
	fullPercent  = 100.0
)

type Window struct {
	Name     string        `json:"name,omitempty"`
	Model    string        `json:"model,omitempty"`
	Used     float64       `json:"used"`
	ResetsAt time.Time     `json:"resets_at,omitzero"`
	Duration time.Duration `json:"duration,omitempty"`
}

func (w Window) Key() string {
	if w.Model == "" {
		return w.span()
	}
	return w.span() + keySeparator + w.Model
}

func (w Window) Left() float64 {
	return min(fullPercent, max(0, fullPercent-w.Used))
}

func (w Window) Untouched() bool {
	return w.Used <= 0 && w.ResetsAt.IsZero()
}

func (w Window) Expired(now time.Time) bool {
	return !w.ResetsAt.IsZero() && !w.ResetsAt.After(now)
}

func (w Window) span() string {
	switch w.Duration {
	case FiveHours:
		return KeyFiveHours
	case Week:
		return KeyWeekly
	case 0:
		return w.Name
	default:
		return w.Duration.String()
	}
}

func SplitKey(key string) (span, model string) {
	span, model, _ = strings.Cut(key, keySeparator)
	return span, model
}
