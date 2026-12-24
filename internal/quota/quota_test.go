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
	s := Summarize([]Source{source("claude", 11, 2, 112*time.Hour), source("codex", 51, 60, 5*time.Hour)}, now)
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

func TestExhaustedWindowHasNoPaceOrOutlook(t *testing.T) {
	for _, elapsed := range []float64{0.05, 0.64, 0.95, 1.0} {
		reset := now.Add(time.Duration(float64(Week) * (1 - elapsed)))
		w := Window{Used: 100, ResetsAt: reset, Duration: Week}
		if pace, ok := w.Pace(now); ok {
			t.Errorf("elapsed %.2f: pace = %v, want hidden", elapsed, pace)
		}
		if got := w.Outlook(now); got != OutlookUnknown {
			t.Errorf("elapsed %.2f: outlook = %q, want unknown", elapsed, got)
		}
	}
}

func TestBlockedWindow(t *testing.T) {
	weekReset := now.Add(48 * time.Hour)
	fiveReset := now.Add(2 * time.Hour)
	five := Window{Used: 32, ResetsAt: fiveReset, Duration: FiveHours}
	week := Window{Used: 100, ResetsAt: weekReset, Duration: Week}
	model := Window{Model: "Fable", Used: 20, ResetsAt: weekReset, Duration: Week}
	s := Source{Windows: []Window{five, week, model}}
	if !s.BlockedWindow(five, now) {
		t.Error("exhausted weekly window must block shorter 5h window")
	}
	if !s.BlockedWindow(model, now) {
		t.Error("exhausted weekly window must block model window resetting at the same time")
	}
	if !s.BlockedWindow(week, now) {
		t.Error("exhausted window must block itself")
	}

	fiveOnly := Source{Windows: []Window{
		{Used: 100, ResetsAt: fiveReset, Duration: FiveHours},
		{Used: 30, ResetsAt: weekReset, Duration: Week},
	}}
	if fiveOnly.BlockedWindow(fiveOnly.Windows[1], now) {
		t.Error("exhausted 5h window must not block weekly window resetting later")
	}

	undated := Source{Windows: []Window{
		{Used: 100, Duration: Week},
		{Used: 30, Duration: FiveHours},
	}}
	if !undated.BlockedWindow(undated.Windows[1], now) {
		t.Error("undated exhausted weekly window must block shorter 5h window")
	}
	undatedShort := Source{Windows: []Window{
		{Used: 100, Duration: FiveHours},
		{Used: 30, Duration: Week},
	}}
	if undatedShort.BlockedWindow(undatedShort.Windows[1], now) {
		t.Error("undated exhausted 5h window must not block longer weekly window")
	}
}

func TestStateAtAccountsForComfortableShortWindow(t *testing.T) {
	cases := []struct {
		name string
		s    Source
		want State
	}{
		{
			name: "short low but enough pace",
			s: Source{Windows: []Window{
				{Used: 78, ResetsAt: now.Add(45 * time.Minute), Duration: FiveHours},
				{Used: 28, ResetsAt: now.Add(119 * time.Hour), Duration: Week},
			}},
			want: StateAvailable,
		},
		{
			name: "short low and fast pace",
			s: Source{Windows: []Window{
				{Used: 78, ResetsAt: now.Add(3 * time.Hour), Duration: FiveHours},
				{Used: 28, ResetsAt: now.Add(119 * time.Hour), Duration: Week},
			}},
			want: StateLow,
		},
		{
			name: "short low without reset",
			s: Source{Windows: []Window{
				{Used: 78, Duration: FiveHours},
				{Used: 28, ResetsAt: now.Add(119 * time.Hour), Duration: Week},
			}},
			want: StateLow,
		},
		{
			name: "short critical stays critical",
			s: Source{Windows: []Window{
				{Used: 92, ResetsAt: now.Add(15 * time.Minute), Duration: FiveHours},
				{Used: 28, ResetsAt: now.Add(119 * time.Hour), Duration: Week},
			}},
			want: StateCritical,
		},
		{
			name: "weekly low stays low",
			s: Source{Windows: []Window{
				{Used: 10, ResetsAt: now.Add(4 * time.Hour), Duration: FiveHours},
				{Used: 86, ResetsAt: now.Add(20 * time.Hour), Duration: Week},
			}},
			want: StateLow,
		},
	}
	for _, tc := range cases {
		if got := tc.s.StateAt(now); got != tc.want {
			t.Errorf("%s: StateAt = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestActiveCreditsFiltersExpired(t *testing.T) {
	s := Source{Credits: []Credit{
		{ExpiresAt: now.Add(-time.Minute)},
		{ExpiresAt: now},
		{ExpiresAt: now.Add(time.Hour)},
		{},
	}}
	got := s.ActiveCredits(now)
	if len(got) != 2 || !got[0].ExpiresAt.Equal(now.Add(time.Hour)) || !got[1].ExpiresAt.IsZero() {
		t.Fatalf("ActiveCredits = %+v", got)
	}
}
