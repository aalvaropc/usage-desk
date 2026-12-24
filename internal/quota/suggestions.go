package quota

import (
	"slices"
	"time"
)

type SuggestionReason string

const (
	RenewingSoon SuggestionReason = "renewing_soon"
	Underused    SuggestionReason = "underused"
	Rebalance    SuggestionReason = "rebalance"

	renewalHorizon   = 48 * time.Hour
	underusedAfter   = 0.25
	underusedPace    = 0.5
	maxOpportunities = 2
)

type Suggestion struct {
	Reason     SuggestionReason
	Source     Source
	Window     Window
	From       Source
	FromWindow Window
}

func suggestions(sources []Source, ranking []Advice, now time.Time) []Suggestion {
	var out []Suggestion
	var candidates []Advice
	for _, a := range ranking {
		if !recommendable(a.Source, now) {
			continue
		}
		candidates = append(candidates, a)
		w := a.Window
		if w.Duration != Week || w.ResetsAt.IsZero() {
			continue
		}
		reason := SuggestionReason("")
		switch {
		case w.ResetsAt.Sub(now) <= renewalHorizon:
			reason = RenewingSoon
		case 1-w.remainingShare(now) >= underusedAfter:
			if pace, ok := w.Pace(now); ok && pace <= underusedPace {
				reason = Underused
			}
		}
		if reason != "" {
			out = append(out, Suggestion{Reason: reason, Source: a.Source, Window: w})
		}
	}
	slices.SortStableFunc(out, func(a, b Suggestion) int {
		if a.Reason != b.Reason {
			if a.Reason == RenewingSoon {
				return -1
			}
			return 1
		}
		return a.Window.ResetsAt.Compare(b.Window.ResetsAt)
	})
	if len(out) > maxOpportunities {
		out = out[:maxOpportunities]
	}
	if len(candidates) == 0 {
		return out
	}
	if from, w, ok := pressuredSource(sources, now); ok {
		target := candidates[0]
		if len(out) > 0 {
			target = Advice{Source: out[0].Source, Window: out[0].Window}
		}
		out = append(out, Suggestion{Reason: Rebalance, Source: target.Source, Window: target.Window, From: from, FromWindow: w})
	}
	return out
}

func recommendable(s Source, now time.Time) bool {
	if !s.Live() || s.StateAt(now) != StateAvailable {
		return false
	}
	for _, w := range s.Windows {
		if w.Model != "" {
			continue
		}
		if w.Expired(now) || w.Outlook(now) == OutlookShort ||
			(w.ResetsAt.IsZero() && w.Used > 0) ||
			(!w.ResetsAt.IsZero() && w.ResetsAt.Sub(now) > w.Duration) {
			return false
		}
	}
	return true
}

func pressuredSource(sources []Source, now time.Time) (Source, Window, bool) {
	var source Source
	var window Window
	var pressure float64
	for _, s := range sources {
		if !s.Live() || s.StateAt(now) == StateExhausted {
			continue
		}
		longest, _ := s.Longest()
		for _, w := range s.Windows {
			if w.Model != "" || w.Expired(now) || w.Left() <= 0 {
				continue
			}
			p := 0.0
			comfortableShort := longest.Duration > w.Duration && w.Left() >= criticalBelow && w.Outlook(now) == OutlookEnough
			if w.Left() < lowBelow && !comfortableShort {
				p = 1 + w.Used/fullPercent
			}
			if pace, ok := w.Pace(now); ok && pace > fastPace {
				p = max(p, pace)
			}
			if p > pressure {
				source, window, pressure = s, w, p
			}
		}
	}
	return source, window, pressure > 0
}
