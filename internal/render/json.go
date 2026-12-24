package render

import (
	"encoding/json"
	"github.com/aalvaropc/usage-desk/internal/i18n"
	"io"
	"time"

	"github.com/aalvaropc/usage-desk/internal/history"
	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/report"
)

const schemaVersion = 2

type JSON struct{}

type windowDTO struct {
	Key      string        `json:"key"`
	Model    string        `json:"model,omitempty"`
	Used     float64       `json:"used_percent"`
	Left     float64       `json:"left_percent"`
	ResetsAt time.Time     `json:"resets_at,omitzero"`
	Minutes  int           `json:"duration_minutes,omitempty"`
	Pace     *float64      `json:"pace"`
	Outlook  quota.Outlook `json:"outlook,omitempty"`
}

type creditDTO struct {
	ExpiresAt time.Time `json:"expires_at,omitzero"`
}

type sourceDTO struct {
	ID        string       `json:"id"`
	Vendor    quota.Vendor `json:"vendor"`
	Name      string       `json:"name"`
	Plan      string       `json:"plan,omitempty"`
	Status    quota.Status `json:"status"`
	Stale     bool         `json:"stale"`
	Message   string       `json:"message,omitempty"`
	Command   string       `json:"command"`
	FetchedAt time.Time    `json:"fetched_at,omitzero"`
	Models    []string     `json:"models"`
	Windows   []windowDTO  `json:"windows"`
	Credits   []creditDTO  `json:"credits"`
}

type adviceDTO struct {
	Source   string  `json:"source_id"`
	Key      string  `json:"window"`
	Left     float64 `json:"left_percent"`
	Expiring bool    `json:"expiring"`
	Score    float64 `json:"score"`
}

type alertDTO struct {
	Source string  `json:"source_id"`
	Key    string  `json:"window"`
	Left   float64 `json:"left_percent"`
}

type limitsDTO struct {
	Version     int             `json:"version"`
	Generated   time.Time       `json:"generated_at"`
	Refreshing  bool            `json:"refreshing"`
	Sources     []sourceDTO     `json:"sources"`
	Ranking     []adviceDTO     `json:"ranking"`
	Avoid       []alertDTO      `json:"avoid"`
	Models      []alertDTO      `json:"model_alerts"`
	Suggestions []suggestionDTO `json:"suggestions"`
}

type suggestionDTO struct {
	Reason   quota.SuggestionReason `json:"reason"`
	Source   string                 `json:"source_id"`
	Key      string                 `json:"window"`
	Left     float64                `json:"left_percent"`
	ResetsAt time.Time              `json:"resets_at,omitzero"`
	From     string                 `json:"from_source_id,omitempty"`
	FromKey  string                 `json:"from_window,omitempty"`
}

type usageDTO struct {
	Requests   int   `json:"requests"`
	Subagents  int   `json:"subagent_requests"`
	Output     int64 `json:"output_tokens"`
	Input      int64 `json:"input_tokens"`
	CacheRead  int64 `json:"cache_read_tokens"`
	CacheWrite int64 `json:"cache_write_tokens"`
}

type modelDTO struct {
	Vendor    quota.Vendor `json:"vendor"`
	Account   string       `json:"account,omitempty"`
	AccountID string       `json:"account_id,omitempty"`
	Model     string       `json:"model"`
	Effort    string       `json:"effort,omitempty"`
	usageDTO
}

type projectDTO struct {
	Vendor  quota.Vendor `json:"vendor"`
	Project string       `json:"project"`
	usageDTO
}

type gapDTO struct {
	Vendor       quota.Vendor `json:"vendor"`
	Unidentified int          `json:"unidentified_records"`
	Unreadable   int          `json:"unreadable_files"`
}

type trendDayDTO struct {
	Day  string  `json:"day"`
	Used float64 `json:"used_percent"`
}

type trendDTO struct {
	Source string        `json:"source_id"`
	Name   string        `json:"name"`
	Model  string        `json:"model,omitempty"`
	Key    string        `json:"window"`
	Days   []trendDayDTO `json:"days"`
	Rate   *float64      `json:"recent_percent_per_day"`
}

type pathDTO struct {
	Name string `json:"name"`
	Path string `json:"path,omitempty"`
}

func (JSON) Limits(w io.Writer, r report.Limits) error {
	return encode(w, newLimitsDTO(r))
}

func (JSON) Models(w io.Writer, r report.Models) error {
	rows := convert(r.Rows, func(m report.ModelRow) modelDTO {
		return modelDTO{m.Vendor, m.Account.Name, m.Account.ID, m.Model, m.Effort, newUsageDTO(m.Usage)}
	})
	return encode(w, struct {
		Version int        `json:"version"`
		Days    int        `json:"days"`
		Rows    []modelDTO `json:"rows"`
		Gaps    []gapDTO   `json:"gaps"`
	}{schemaVersion, r.Days, rows, newGaps(r.Gaps)})
}

func (JSON) Projects(w io.Writer, r report.Projects) error {
	rows := convert(r.Rows, func(p report.ProjectRow) projectDTO {
		return projectDTO{p.Vendor, p.Project, newUsageDTO(p.Usage)}
	})
	return encode(w, struct {
		Version int          `json:"version"`
		Days    int          `json:"days"`
		Rows    []projectDTO `json:"rows"`
	}{schemaVersion, r.Days, rows})
}

func (JSON) Trend(w io.Writer, r report.Trend) error {
	rows := convert(r.Rows, func(t report.TrendRow) trendDTO {
		days := convert(t.Days, func(d report.TrendDay) trendDayDTO { return trendDayDTO{d.Day, d.Used} })
		return trendDTO{t.Source, t.Name, t.Model, t.Key, days, t.Rate}
	})
	return encode(w, struct {
		Version int        `json:"version"`
		Days    int        `json:"days"`
		Rows    []trendDTO `json:"rows"`
	}{schemaVersion, r.Days, rows})
}

func (JSON) Doctor(w io.Writer, r report.Doctor) error {
	path := func(t report.Place) pathDTO { return pathDTO{t.Name, t.Path} }
	return encode(w, struct {
		Version   int         `json:"version"`
		Tools     []pathDTO   `json:"tools"`
		Locations []pathDTO   `json:"locations"`
		Sources   []sourceDTO `json:"sources"`
	}{schemaVersion, convert(r.Tools, path), convert(r.Locations, path), newLimitsDTO(r.Limits).Sources})
}

func newLimitsDTO(r report.Limits) limitsDTO {
	return limitsDTO{
		Version:    schemaVersion,
		Generated:  r.At,
		Refreshing: r.Refreshing,
		Suggestions: convert(r.Summary.Suggestions, func(s quota.Suggestion) suggestionDTO {
			d := suggestionDTO{Reason: s.Reason, Source: s.Source.ID, Key: s.Window.Key(), Left: s.Window.Left(), ResetsAt: s.Window.ResetsAt, From: s.From.ID}
			if s.From.ID != "" {
				d.FromKey = s.FromWindow.Key()
			}
			return d
		}),
		Sources: convert(r.Sources, func(s quota.Source) sourceDTO { return newSourceDTO(s, r.At) }),
		Ranking: convert(r.Summary.Ranking, func(a quota.Advice) adviceDTO {
			return adviceDTO{a.Source.ID, a.Window.Key(), a.Window.Left(), a.Expiring, a.Score}
		}),
		Avoid: convert(r.Summary.Avoid, func(s quota.Source) alertDTO {
			w, _ := s.Tightest()
			return alertDTO{s.ID, w.Key(), w.Left()}
		}),
		Models: convert(r.Summary.Models, func(m quota.ModelAlert) alertDTO {
			return alertDTO{m.Source.ID, m.Window.Key(), m.Window.Left()}
		}),
	}
}

func newSourceDTO(s quota.Source, now time.Time) sourceDTO {
	same := func(text string) string { return text }
	return sourceDTO{
		ID: s.ID, Vendor: s.Vendor, Name: s.Name, Plan: s.Plan, Status: s.Status, Stale: s.Stale,
		Message: s.Message, Command: s.Command, FetchedAt: s.FetchedAt,
		Models: convert(s.Models, same),
		Windows: convert(s.Windows, func(w quota.Window) windowDTO {
			d := newWindowDTO(w, now)
			if s.Stale || s.BlockedWindow(w, now) {
				d.Pace, d.Outlook = nil, quota.OutlookUnknown
			}
			return d
		}),
		Credits: convert(s.ActiveCredits(now), func(c quota.Credit) creditDTO { return creditDTO{c.ExpiresAt} }),
	}
}

func newWindowDTO(w quota.Window, now time.Time) windowDTO {
	out := windowDTO{
		Key: w.Key(), Model: w.Model, Used: w.Used, Left: w.Left(), ResetsAt: w.ResetsAt,
		Minutes: int(w.Duration.Minutes()), Outlook: w.Outlook(now),
	}
	if pace, ok := w.Pace(now); ok {
		out.Pace = &pace
	}
	return out
}

func newUsageDTO(u report.Usage) usageDTO {
	return usageDTO{u.Requests, u.Subagents, u.Output, u.Input, u.CacheRead, u.CacheWrite}
}

func newGaps(gaps map[quota.Vendor]history.Gap) []gapDTO {
	out := []gapDTO{}
	for _, v := range quota.Vendors {
		if g, ok := gaps[v]; ok {
			out = append(out, gapDTO{v, g.Unidentified, g.Unreadable})
		}
	}
	return out
}

func convert[A, B any](in []A, f func(A) B) []B {
	out := make([]B, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}
	return out
}

func encode(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return i18n.Errorf("escribir JSON: %w", err)
	}
	return nil
}
