package claude

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	usageCommand = "usage"
	weekSpan     = "week"
	everyModel   = "all models"
	halfYear     = 6
)

var (
	limitStart  = regexp.MustCompile(`(?m)^Current (?:session|week)\b.*$`)
	limitLine   = regexp.MustCompile(`^Current (session|week)(?: \(([^)]+)\))?: (\d+(?:\.\d+)?)% used(?: · resets (.+?) \(([^)]+)\))?\s*$`)
	dateLayouts = []string{"Jan 2, 3:04PM", "Jan 2, 3PM"}
	hourLayouts = []string{"3:04PM", "3PM"}
)

type answer struct {
	Turns   int    `json:"num_turns"`
	Command string `json:"local_command"`
	Failed  bool   `json:"is_error"`
	Result  string `json:"result"`
}

func parse(raw []byte, now time.Time) ([]quota.Window, error) {
	var out answer
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, i18n.Errorf("respuesta de Claude no válida: %w", err)
	}
	switch {
	case out.Turns > 0:
		return nil, provider.ErrRanAsPrompt
	case out.Failed:
		return nil, i18n.Errorf("el CLI de Claude respondió con un error")
	case out.Command != usageCommand && out.Result != "":
		return nil, provider.ErrRanAsPrompt
	case out.Command != usageCommand:
		return nil, i18n.Errorf("respuesta de Claude no reconocida")
	}
	var windows []quota.Window
	for _, line := range limitStart.FindAllString(out.Result, -1) {
		m := limitLine.FindStringSubmatch(line)
		if m == nil {
			return nil, i18n.Errorf("línea de límite de Claude no reconocida")
		}
		w, err := parseWindow(m[1], m[2], m[3])
		if err != nil {
			return nil, err
		}
		w.ResetsAt = parseReset(m[4], m[5], now)
		windows = append(windows, w)
	}
	return windows, nil
}

func parseWindow(span, scope, percent string) (quota.Window, error) {
	used, err := strconv.ParseFloat(percent, 64)
	if err != nil {
		return quota.Window{}, i18n.Errorf("porcentaje de Claude no válido: %w", err)
	}
	w := quota.Window{Used: used, Duration: quota.FiveHours}
	if span == weekSpan {
		w.Duration = quota.Week
		if scope != everyModel {
			w.Model = scope
		}
	}
	return w, nil
}

func parseReset(text, zone string, now time.Time) time.Time {
	loc, err := time.LoadLocation(zone)
	if text == "" || err != nil {
		return time.Time{}
	}
	text = strings.ToUpper(strings.TrimSpace(text))
	local := now.In(loc)
	if t, ok := parseAny(dateLayouts, text); ok {
		return nearestYear(time.Date(local.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, loc), local)
	}
	if t, ok := parseAny(hourLayouts, text); ok {
		return nextOccurrence(time.Date(local.Year(), local.Month(), local.Day(), t.Hour(), t.Minute(), 0, 0, loc), local)
	}
	return time.Time{}
}

func parseAny(layouts []string, text string) (time.Time, bool) {
	for _, layout := range layouts {
		if t, err := time.Parse(layout, text); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func nearestYear(at, now time.Time) time.Time {
	switch {
	case at.Before(now.AddDate(0, -halfYear, 0)):
		return at.AddDate(1, 0, 0)
	case at.After(now.AddDate(0, halfYear, 0)):
		return at.AddDate(-1, 0, 0)
	}
	return at
}

func nextOccurrence(at, now time.Time) time.Time {
	if at.Before(now) {
		return at.AddDate(0, 0, 1)
	}
	return at
}
