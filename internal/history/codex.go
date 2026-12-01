package history

import (
	"context"
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/aalvaropc/usage-desk/internal/jsonl"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	recordMeta  = "session_meta"
	recordTurn  = "turn_context"
	recordToken = "token_count"
	mainLimit   = "codex"
)

var codexMarks = [][]byte{[]byte(`"token_count"`), []byte(`"turn_context"`), []byte(`"session_meta"`)}

type Codex struct {
	Root string
	Home string
}

type codexRecord struct {
	Time    time.Time `json:"timestamp"`
	Type    string    `json:"type"`
	Payload struct {
		Type   string       `json:"type"`
		Cwd    string       `json:"cwd"`
		Model  string       `json:"model"`
		Effort string       `json:"effort"`
		Info   *codexInfo   `json:"info"`
		Limits *codexLimits `json:"rate_limits"`
	} `json:"payload"`
}

type codexInfo struct {
	Total json.RawMessage `json:"total_token_usage"`
	Last  *codexUsage     `json:"last_token_usage"`
}

type codexUsage struct {
	Input  int64 `json:"input_tokens"`
	Cached int64 `json:"cached_input_tokens"`
	Output int64 `json:"output_tokens"`
}

type codexLimits struct {
	ID        string         `json:"limit_id"`
	Primary   *codexSnapshot `json:"primary"`
	Secondary *codexSnapshot `json:"secondary"`
}

type codexSnapshot struct {
	Used    float64 `json:"used_percent"`
	Minutes int64   `json:"window_minutes"`
	Resets  int64   `json:"resets_at"`
}

type codexSession struct {
	Activity
	limits []LimitPoint
	cwd    string
	model  string
	effort string
	total  string
}

func (c Codex) Vendor() quota.Vendor {
	return quota.Codex
}

func (c Codex) Read(ctx context.Context, since time.Time) (Activity, error) {
	sessions, err := c.sessions(ctx, since)
	if err != nil {
		return Activity{}, err
	}
	var out Activity
	for _, s := range sessions {
		out.merge(s.Activity)
	}
	out.sort()
	return out, nil
}

func (c Codex) LimitPoints(ctx context.Context, since time.Time) (points []LimitPoint, unreadable int, err error) {
	sessions, err := c.sessions(ctx, since)
	if err != nil {
		return nil, 0, err
	}
	for _, s := range sessions {
		points = append(points, s.limits...)
		unreadable += s.Unreadable
	}
	return points, unreadable, nil
}

func (c Codex) sessions(ctx context.Context, since time.Time) ([]codexSession, error) {
	roots := []string{filepath.Join(c.Root, "sessions"), filepath.Join(c.Root, "archived_sessions")}
	files, err := recentLogs(ctx, roots, since)
	if err != nil {
		return nil, err
	}
	return readAll(ctx, files, func(f logFile) codexSession { return c.readSession(f, since) })
}

func (c Codex) readSession(f logFile, since time.Time) codexSession {
	var s codexSession
	err := jsonl.Each(f.path, func(line []byte) {
		if !containsAny(line, codexMarks) {
			return
		}
		var r codexRecord
		if json.Unmarshal(line, &r) == nil {
			s.apply(r, since, c.Home)
		}
	})
	if err != nil {
		s.Unreadable++
	}
	return s
}

func (s *codexSession) apply(r codexRecord, since time.Time, home string) {
	p := r.Payload
	switch {
	case r.Type == recordMeta:
		s.cwd = p.Cwd
	case r.Type == recordTurn:
		s.model, s.effort = p.Model, p.Effort
		if p.Cwd != "" {
			s.cwd = p.Cwd
		}
	case p.Type == recordToken:
		recent := !r.Time.Before(since)
		if recent {
			s.limits = append(s.limits, p.Limits.points(r.Time)...)
		}
		if s.advance(p.Info) && recent {
			s.count(r.Time, *p.Info.Last, home)
		}
	}
}

func (s *codexSession) advance(info *codexInfo) bool {
	if info == nil || info.Last == nil {
		return false
	}
	total := string(info.Total)
	if total != "" && total == s.total {
		return false
	}
	s.total = total
	return true
}

func (s *codexSession) count(at time.Time, u codexUsage, home string) {
	if s.model == "" {
		s.Unidentified++
		return
	}
	s.Events = append(s.Events, Event{
		Time:      at,
		Vendor:    quota.Codex,
		Model:     s.model,
		Effort:    s.effort,
		Project:   projectName(s.cwd, home),
		Input:     max(0, u.Input-u.Cached),
		CacheRead: u.Cached,
		Output:    u.Output,
	})
}

func (l *codexLimits) points(at time.Time) []LimitPoint {
	if l == nil || (l.ID != "" && l.ID != mainLimit) {
		return nil
	}
	var out []LimitPoint
	for _, s := range []*codexSnapshot{l.Primary, l.Secondary} {
		if s == nil || s.Minutes <= 0 {
			continue
		}
		p := LimitPoint{Time: at, Used: s.Used, Key: quota.Window{Duration: time.Duration(s.Minutes) * time.Minute}.Key()}
		if s.Resets > 0 {
			p.Resets = time.Unix(s.Resets, 0)
		}
		out = append(out, p)
	}
	return out
}
