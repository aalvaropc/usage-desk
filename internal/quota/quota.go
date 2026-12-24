package quota

import (
	"strings"
	"time"
)

type Vendor string

const (
	Claude      Vendor = "claude"
	Codex       Vendor = "codex"
	Antigravity Vendor = "antigravity"
)

var Vendors = []Vendor{Claude, Codex, Antigravity}

type Status string

const (
	StatusOK           Status = "ok"
	StatusNoSession    Status = "no_session"
	StatusUnconfigured Status = "unconfigured"
	StatusError        Status = "error"
)

type Credit struct {
	ExpiresAt time.Time `json:"expires_at,omitzero"`
}

type Source struct {
	ID        string    `json:"id"`
	Vendor    Vendor    `json:"vendor"`
	Name      string    `json:"name"`
	Plan      string    `json:"plan,omitempty"`
	Status    Status    `json:"status"`
	Message   string    `json:"message,omitempty"`
	MessageES string    `json:"message_es,omitempty"`
	Models    []string  `json:"models,omitempty"`
	Windows   []Window  `json:"windows,omitempty"`
	Credits   []Credit  `json:"credits,omitempty"`
	Command   string    `json:"command,omitempty"`
	FetchedAt time.Time `json:"fetched_at,omitzero"`
	Stale     bool      `json:"stale,omitempty"`
}

func (s Source) Live() bool {
	return s.Status == StatusOK && !s.Stale
}

func (s Source) Tightest() (Window, bool) {
	return s.pick(func(candidate, best Window) bool {
		if candidate.Used == best.Used {
			return candidate.Duration > best.Duration
		}
		return candidate.Used > best.Used
	})
}

func (s Source) Longest() (Window, bool) {
	return s.pick(func(candidate, best Window) bool {
		return candidate.Duration > best.Duration
	})
}

func (s Source) State() State {
	w, ok := s.Tightest()
	if !ok {
		return StateUnknown
	}
	return StateFor(w.Left())
}

func (s Source) StateAt(now time.Time) State {
	longest, ok := s.Longest()
	if !ok {
		return StateUnknown
	}
	state := StateUnknown
	for _, w := range s.Windows {
		if w.Model != "" {
			continue
		}
		st := StateFor(w.Left())
		if st == StateLow && longest.Duration > w.Duration && !w.Expired(now) && w.Outlook(now) == OutlookEnough {
			st = StateAvailable
		}
		state = max(state, st)
	}
	return state
}

func (s Source) BlockedWindow(w Window, now time.Time) bool {
	if w.Left() <= 0 {
		return true
	}
	for _, other := range s.Windows {
		if other.Model != "" || other.Left() > 0 || other.Expired(now) {
			continue
		}
		if !other.ResetsAt.IsZero() && !w.ResetsAt.IsZero() {
			if !other.ResetsAt.Before(w.ResetsAt) {
				return true
			}
			continue
		}
		if other.Duration > 0 && w.Duration > 0 && other.Duration >= w.Duration {
			return true
		}
	}
	return false
}

func (s Source) ActiveCredits(now time.Time) []Credit {
	var out []Credit
	for _, c := range s.Credits {
		if c.ExpiresAt.IsZero() || c.ExpiresAt.After(now) {
			out = append(out, c)
		}
	}
	return out
}

func (s Source) pick(better func(candidate, best Window) bool) (Window, bool) {
	var best Window
	found := false
	for _, w := range s.Windows {
		if w.Model != "" {
			continue
		}
		if !found || better(w, best) {
			best, found = w, true
		}
	}
	return best, found
}

func PlanName(raw string) string {
	if raw == "" {
		return ""
	}
	return strings.ToUpper(raw[:1]) + raw[1:]
}
