package report

import (
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/history"
	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/readings"
)

var now = time.Date(2026, 11, 30, 23, 56, 0, 0, time.FixedZone("-05", -5*3600))

func TestModelsAreGroupedAndOrdered(t *testing.T) {
	known, foreign := history.AccountRef{ID: "A"}, history.AccountRef{ID: "F", Foreign: true}
	log := history.Log{Events: []history.Event{
		{Vendor: quota.Codex, Model: "gpt"},
		{Vendor: quota.Claude, Model: "x"},
		{Vendor: quota.Claude, Model: "x", Account: foreign},
		{Vendor: quota.Claude, Model: "small", Account: known},
		{Vendor: quota.Claude, Model: "big", Account: known, Output: 2, Input: 10, CacheRead: 90},
		{Vendor: quota.Claude, Model: "big", Account: known, Output: 3, Subagent: true},
	}}
	rows := NewModels(log, map[string]string{"A": "principal"}, 7).Rows
	var got []string
	for _, r := range rows {
		got = append(got, string(r.Vendor)+"/"+r.Account.ID+"/"+r.Model)
	}
	want := []string{"claude/A/big", "claude/A/small", "claude/F/x", "claude//x", "codex//gpt"}
	if len(got) != len(want) {
		t.Fatalf("rows = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rows = %v, want %v", got, want)
		}
	}
	first := rows[0]
	if first.Account.Name != "principal" || first.Requests != 2 || first.Output != 5 || first.SubagentShare() != 0.5 {
		t.Fatalf("row = %+v", first)
	}
	if v, ok := first.CacheShare(); !ok || v != 0.9 {
		t.Fatalf("cache = %v %v", v, ok)
	}
}

func TestProjectsCountRequestsPerVendor(t *testing.T) {
	log := history.Log{Events: []history.Event{{Vendor: quota.Claude, Project: "a"}, {Vendor: quota.Claude, Project: "b"}, {Vendor: quota.Claude, Project: "b"}, {Vendor: quota.Codex, Project: "a"}}}
	p := NewProjects(log, 7)
	if len(p.Rows) != 3 || p.Rows[0].Project != "b" || p.Requests(quota.Claude) != 3 {
		t.Fatalf("projects = %+v", p)
	}
}

func reading(hours int, used float64, resets time.Time) readings.Reading {
	return readings.Reading{Time: now.Add(time.Duration(hours) * time.Hour), Source: "codex", Key: quota.KeyWeekly, Used: used, Resets: resets}
}

func TestTrendKeepsTheLastValueOfEachDay(t *testing.T) {
	reset := now.Add(48 * time.Hour)
	all := []readings.Reading{reading(0, 80, reset), reading(-1, 70, reset), reading(-24, 40, reset), reading(-24*20, 5, reset)}
	trend := NewTrend(all, []KnownSource{{ID: "codex", Name: "Codex"}}, now, 14)
	if len(trend.Rows) != 1 || trend.Rows[0].Name != "Codex" || len(trend.Rows[0].Days) != 2 || trend.Rows[0].Latest() != 80 {
		t.Fatalf("trend = %+v", trend.Rows)
	}
}

func TestTrendOrdersKnownSourcesFirstAndNamesTheRest(t *testing.T) {
	other := readings.Reading{Time: now, Source: "antigravity:gemini", Name: "Antigravity Gemini", Key: "weekly:X"}
	short := readings.Reading{Time: now, Source: "codex", Key: quota.KeyFiveHours}
	rows := NewTrend([]readings.Reading{other, short, reading(0, 1, time.Time{})}, []KnownSource{{ID: "codex", Name: "Codex"}}, now, 14).Rows
	if len(rows) != 2 || rows[0].Source != "codex" || rows[1].Name != "Antigravity Gemini" || rows[1].Model != "X" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestRecentRateUsesTheSameWindowOverADay(t *testing.T) {
	reset := now.Add(48 * time.Hour)
	all := []readings.Reading{reading(-60, 90, now.Add(-50*time.Hour)), reading(-25, 10, reset.Add(time.Minute)), reading(0, 35, reset)}
	rate := recentRate(all, all[0].Series(), now)
	if rate == nil || *rate < 23.9 || *rate > 24.1 {
		t.Fatalf("rate = %v, want 24", rate)
	}
	if got := recentRate(all[2:], all[0].Series(), now); got != nil {
		t.Error("one reading must not produce a rate")
	}
	if got := recentRate(all, all[0].Series(), now.Add(2*time.Hour)); got != nil {
		t.Error("an old reading must not produce a rate")
	}
}
