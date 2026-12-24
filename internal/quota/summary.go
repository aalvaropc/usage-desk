package quota

import (
	"cmp"
	"slices"
	"time"
)

const expiringWithin = 12 * time.Hour

type Advice struct {
	Source   Source
	Window   Window
	Expiring bool
	Score    float64
}

type ModelAlert struct {
	Source Source
	Window Window
}

type Summary struct {
	Ranking     []Advice
	Avoid       []Source
	Models      []ModelAlert
	Suggestions []Suggestion
}

func Summarize(sources []Source, now time.Time) Summary {
	var out Summary
	for _, s := range sources {
		if !s.Live() {
			continue
		}
		if s.StateAt(now) >= StateCritical {
			out.Avoid = append(out.Avoid, s)
		} else if w, ok := s.Longest(); ok {
			out.Ranking = append(out.Ranking, advise(s, w, now))
		}
		for _, w := range s.Windows {
			if w.Model != "" && StateFor(w.Left()) > StateAvailable {
				out.Models = append(out.Models, ModelAlert{Source: s, Window: w})
			}
		}
	}
	slices.SortStableFunc(out.Ranking, func(a, b Advice) int {
		if readyA, readyB := recommendable(a.Source, now), recommendable(b.Source, now); readyA != readyB {
			if readyA {
				return -1
			}
			return 1
		}
		return compareAdvice(a, b, now)
	})
	out.Suggestions = suggestions(sources, out.Ranking, now)
	return out
}

func advise(s Source, w Window, now time.Time) Advice {
	return Advice{
		Source:   s,
		Window:   w,
		Expiring: w.Duration > expiringWithin && !w.ResetsAt.IsZero() && w.ResetsAt.Sub(now) < expiringWithin,
		Score:    w.Left() - fullPercent*w.remainingShare(now),
	}
}

func compareAdvice(a, b Advice, now time.Time) int {
	if a.Expiring != b.Expiring {
		if a.Expiring {
			return -1
		}
		return 1
	}
	if c := cmp.Compare(a.Source.StateAt(now), b.Source.StateAt(now)); c != 0 {
		return c
	}
	return cmp.Compare(b.Score, a.Score)
}
