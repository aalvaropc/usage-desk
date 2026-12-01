package quota

import (
	"math"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 30, 23, 56, 0, 0, time.FixedZone("-05", -5*3600))

func source(id string, five, week float64, reset time.Duration) Source {
	return Source{ID: id, Name: id, Status: StatusOK, Windows: []Window{
		{Used: five, ResetsAt: now.Add(2 * time.Hour), Duration: FiveHours},
		{Used: week, ResetsAt: now.Add(reset), Duration: Week},
	}}
}

func ranking(sources ...Source) []string {
	var out []string
	for _, a := range Summarize(sources, now).Ranking {
		out = append(out, a.Source.ID)
	}
	return out
}

func TestWindowKey(t *testing.T) {
	cases := map[string]Window{
		"5h":           {Duration: FiveHours},
		"weekly":       {Duration: Week},
		"weekly:Fable": {Duration: Week, Model: "Fable"},
		"720h0m0s":     {Duration: 30 * 24 * time.Hour},
		"daily":        {Name: "daily"},
	}
	for want, w := range cases {
		if got := w.Key(); got != want {
			t.Errorf("Key() = %q, want %q", got, want)
		}
	}
}

func TestLeftStaysBetweenZeroAndOneHundred(t *testing.T) {
	for used, want := range map[float64]float64{-5: 100, 0: 100, 40: 60, 100: 0, 130: 0} {
		if got := (Window{Used: used}).Left(); got != want {
			t.Errorf("used %v: left = %v, want %v", used, got, want)
		}
	}
}

func TestUntouchedIsNotTheSameAsUnknownReset(t *testing.T) {
	if !(Window{Duration: Week}).Untouched() {
		t.Error("an unused window without reset has not started")
	}
	if (Window{Duration: Week, Used: 50}).Untouched() {
		t.Error("a used window without reset has an unknown date")
	}
}

func TestPaceComparesUsageWithElapsedTime(t *testing.T) {
	w := Window{Used: 48, ResetsAt: now.Add(79*time.Hour + 4*time.Minute), Duration: Week}
	pace, ok := w.Pace(now)
	if !ok || math.Abs(pace-0.907) > 0.005 {
		t.Fatalf("pace = %v ok = %v", pace, ok)
	}
}

func TestPaceIsHiddenEarlyOrWithoutReset(t *testing.T) {
	early := Window{Used: 20, ResetsAt: now.Add(Week - 10*time.Hour), Duration: Week}
	if _, ok := early.Pace(now); ok {
		t.Error("pace must be hidden in the first 10% of the window")
	}
	if _, ok := (Window{Used: 20, Duration: Week}).Pace(now); ok {
		t.Error("pace must be hidden without reset")
	}
}

func TestOutlook(t *testing.T) {
	reset := now.Add(Week / 2)
	for used, want := range map[float64]Outlook{40: OutlookEnough, 52: OutlookTight, 60: OutlookShort} {
		if got := (Window{Used: used, ResetsAt: reset, Duration: Week}).Outlook(now); got != want {
			t.Errorf("used %v: outlook = %q, want %q", used, got, want)
		}
	}
	if got := (Window{Used: 10, Duration: Week}).Outlook(now); got != OutlookUnknown {
		t.Errorf("outlook = %q", got)
	}
}

func TestStateFollowsTightestGeneralWindow(t *testing.T) {
	cases := []struct {
		five, week float64
		want       State
	}{{10, 40, StateAvailable}, {82, 35, StateLow}, {0, 99, StateCritical}, {100, 10, StateExhausted}}
	for _, c := range cases {
		s := source("x", c.five, c.week, 79*time.Hour)
		s.Windows = append(s.Windows, Window{Model: "Fable", Used: 100, Duration: Week})
		if got := s.State(); got != c.want {
			t.Errorf("5h=%v week=%v: state = %v, want %v", c.five, c.week, got, c.want)
		}
	}
}

func TestTightestPrefersTheLongestWindowOnATie(t *testing.T) {
	w, ok := source("x", 0, 0, time.Hour).Tightest()
	if !ok || w.Duration != Week {
		t.Fatalf("window = %+v", w)
	}
}

func TestRankingPrefersMostSlackAndSkipsNearlyExhausted(t *testing.T) {
	sources := []Source{source("codex", 82, 35, 143*time.Hour), source("claude", 11, 48, 79*time.Hour), source("agy", 0, 99, 75*time.Hour)}
	got := ranking(sources...)
	if len(got) != 2 || got[0] != "claude" {
		t.Fatalf("ranking = %v", got)
	}
	if avoid := Summarize(sources, now).Avoid; len(avoid) != 1 || avoid[0].ID != "agy" {
		t.Fatalf("avoid = %+v", avoid)
	}
}

func TestRankingPutsExpiringQuotaFirst(t *testing.T) {
	s := Summarize([]Source{source("claude", 11, 2, 112*time.Hour), source("codex", 51, 80, 5*time.Hour)}, now)
	if a := s.Ranking[0]; a.Source.ID != "codex" || !a.Expiring {
		t.Fatalf("advice = %+v", a)
	}
}

func TestRankingPutsComfortableSourcesBeforeTightOnes(t *testing.T) {
	if got := ranking(source("tight", 0, 86, 20*time.Hour), source("roomy", 20, 60, 150*time.Hour)); got[0] != "roomy" {
		t.Fatalf("ranking = %v", got)
	}
}

func TestRankingIgnoresModelLimitsAndUnusableSources(t *testing.T) {
	ok := source("claude", 11, 48, 79*time.Hour)
	ok.Windows = append(ok.Windows, Window{Model: "Fable", Used: 100, Duration: Week})
	stale, failed := source("codex", 0, 0, 150*time.Hour), source("agy", 0, 0, 150*time.Hour)
	stale.Stale, failed.Status = true, StatusError
	s := Summarize([]Source{stale, failed, ok}, now)
	if len(s.Ranking) != 1 || s.Ranking[0].Source.ID != "claude" {
		t.Fatalf("ranking = %+v", s.Ranking)
	}
	if len(s.Models) != 1 || s.Models[0].Window.Model != "Fable" {
		t.Fatalf("models = %+v", s.Models)
	}
}

func TestRankingAcceptsUnknownReset(t *testing.T) {
	s := source("agy", 0, 0, 0)
	s.Windows[1].ResetsAt = time.Time{}
	if got := ranking(s); len(got) != 1 {
		t.Fatalf("ranking = %v", got)
	}
}

func TestRankingIncludesPlansWithoutWeeklyWindow(t *testing.T) {
	s := Source{ID: "codex", Status: StatusOK, Windows: []Window{{Used: 10, ResetsAt: now.Add(100 * time.Hour), Duration: 30 * 24 * time.Hour}}}
	if got := ranking(s); len(got) != 1 {
		t.Fatalf("ranking = %v", got)
	}
}

func TestShortWindowsNeverCountAsExpiring(t *testing.T) {
	short := Source{ID: "short", Status: StatusOK, Windows: []Window{{Used: 80, ResetsAt: now.Add(2 * time.Hour), Duration: FiveHours}}}
	if got := ranking(short, source("roomy", 0, 5, 150*time.Hour)); got[0] != "roomy" {
		t.Fatalf("ranking = %v", got)
	}
}

func TestSourceWithoutGeneralWindowsIsNotAvailable(t *testing.T) {
	s := Source{ID: "x", Status: StatusOK, Windows: []Window{{Model: "Fable", Used: 1, Duration: Week}}}
	if got := s.State(); got != StateUnknown {
		t.Fatalf("state = %v", got)
	}
	if sum := Summarize([]Source{s}, now); len(sum.Ranking)+len(sum.Avoid) != 0 {
		t.Fatalf("summary = %+v", sum)
	}
}
