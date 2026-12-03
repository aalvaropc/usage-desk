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
