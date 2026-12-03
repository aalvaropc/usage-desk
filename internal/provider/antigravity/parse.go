package antigravity

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	usageCommand  = "usage"
	statusSuccess = "SUCCESS"
	percentScale  = 100
)

var durations = map[string]time.Duration{
	quota.KeyFiveHours: quota.FiveHours,
	quota.KeyWeekly:    quota.Week,
}

type answer struct {
	Status   string `json:"status"`
	Turns    int    `json:"num_turns"`
	Response string `json:"response"`
	Command  struct {
		Name string `json:"name"`
		Data struct {
			Groups []group `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

type group struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Buckets     []bucket `json:"buckets"`
}

type bucket struct {
	Window    string    `json:"window"`
	Remaining float64   `json:"remaining_fraction"`
	Resets    time.Time `json:"reset_time"`
}

func parse(raw []byte) ([]quota.Source, error) {
	var out answer
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, i18n.Errorf("respuesta de Antigravity no válida: %w", err)
	}
	switch {
	case out.Turns > 0:
		return nil, provider.ErrRanAsPrompt
	case out.Status != "" && out.Status != statusSuccess:
		return nil, i18n.Errorf("el CLI de Antigravity respondió con un error")
	case out.Command.Name != usageCommand && (out.Status == statusSuccess || out.Response != ""):
		return nil, provider.ErrRanAsPrompt
	case out.Command.Name != usageCommand:
		return nil, i18n.Errorf("respuesta de Antigravity no reconocida")
	}
	var sources []quota.Source
	for _, g := range out.Command.Data.Groups {
		if len(g.Buckets) > 0 {
			sources = append(sources, g.source())
		}
	}
	if len(sources) == 0 {
		return nil, i18n.Errorf("respuesta de Antigravity sin límites")
	}
	return sources, nil
}

func (g group) source() quota.Source {
	s := base(g.shortName())
	s.Status, s.Models = quota.StatusOK, g.models()
	for _, b := range g.Buckets {
		s.Windows = append(s.Windows, b.window())
	}
	return s
}

func (g group) shortName() string {
	name := strings.TrimSpace(g.Name)
	for _, suffix := range []string{"Models", "models"} {
		name = strings.TrimSpace(strings.TrimSuffix(name, suffix))
	}
	return strings.ReplaceAll(name, " and ", "/")
}

func (g group) models() []string {
	_, list, ok := strings.Cut(g.Description, ":")
	if !ok {
		return nil
	}
	var out []string
	for _, m := range strings.Split(list, ",") {
		if m = strings.TrimSpace(m); m != "" {
			out = append(out, m)
		}
	}
	return out
}

func (b bucket) window() quota.Window {
	w := quota.Window{Name: b.Window, Used: percentScale * (1 - b.Remaining), Duration: durations[b.Window]}
	if b.Remaining < 1 && b.Resets.Unix() > 0 {
		w.ResetsAt = b.Resets
	}
	return w
}

func base(group string) quota.Source {
	s := quota.Source{ID: id, Vendor: quota.Antigravity, Name: name, Command: binary}
	if group != "" {
		s.ID += ":" + strings.ToLower(group)
		s.Name += " " + group
	}
	return s
}
