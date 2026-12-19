package claude

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

var (
	lima = time.FixedZone("-05", -5*3600)
	now  = time.Date(2026, 11, 30, 23, 56, 0, 0, lima)
)

const sample = "You are currently using your subscription\n\nCurrent session: 11% used · resets Dec 1, 3:50am (America/Lima)\nCurrent week (all models): 48% used · resets Dec 4, 7am (America/Lima)\nCurrent week (Fable): 82% used · resets Dec 4, 7am (America/Lima)\n\nLast 24h"

func usage(t *testing.T, a answer) []byte {
	t.Helper()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func parseText(t *testing.T, text string, at time.Time) []quota.Window {
	t.Helper()
	windows, err := parse(usage(t, answer{Command: usageCommand, Result: text}), at)
	if err != nil {
		t.Fatal(err)
	}
	return windows
}

func TestParseReadsEveryWindow(t *testing.T) {
	week := time.Date(2026, 12, 4, 7, 0, 0, 0, lima)
	want := []quota.Window{
		{Used: 11, Duration: quota.FiveHours, ResetsAt: time.Date(2026, 12, 1, 3, 50, 0, 0, lima)},
		{Used: 48, Duration: quota.Week, ResetsAt: week},
		{Used: 82, Duration: quota.Week, ResetsAt: week, Model: "Fable"},
	}
	got := parseText(t, sample, now)
	if len(got) != len(want) {
		t.Fatalf("windows = %+v", got)
	}
	for i, w := range want {
		g := got[i]
		if g.Key() != w.Key() || g.Used != w.Used || !g.ResetsAt.Equal(w.ResetsAt) {
			t.Errorf("window %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestParseSkipsDetailsBeforeTheReset(t *testing.T) {
	text := "Current session: 15% used · 1h 10m of 5h · resets Dec 1, 1am (America/Lima)\nCurrent week (all models): 52% used · day 4 of 7 · resets Dec 4, 3am (America/Lima)\nCurrent week (Fable): 53% used · day 4 of 7"
	want := []quota.Window{
		{Used: 15, Duration: quota.FiveHours, ResetsAt: time.Date(2026, 12, 1, 1, 0, 0, 0, lima)},
		{Used: 52, Duration: quota.Week, ResetsAt: time.Date(2026, 12, 4, 3, 0, 0, 0, lima)},
		{Used: 53, Duration: quota.Week, Model: "Fable"},
	}
	got := parseText(t, text, now)
	if len(got) != len(want) {
		t.Fatalf("windows = %+v", got)
	}
	for i, w := range want {
		g := got[i]
		if g.Key() != w.Key() || g.Used != w.Used || !g.ResetsAt.Equal(w.ResetsAt) {
			t.Errorf("window %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestParseInfersYear(t *testing.T) {
	at := time.Date(2026, 12, 30, 12, 0, 0, 0, lima)
	got := parseText(t, "Current week (all models): 5% used · resets Jan 3, 7am (America/Lima)", at)
	if got[0].ResetsAt.Year() != 2027 {
		t.Fatalf("year = %d, want 2027", got[0].ResetsAt.Year())
	}
}

func TestParseReadsTimeWithoutDate(t *testing.T) {
	got := parseText(t, "Current session: 5% used · resets 3:50am (America/Lima)", now)
	if want := time.Date(2026, 12, 1, 3, 50, 0, 0, lima); !got[0].ResetsAt.Equal(want) {
		t.Fatalf("reset = %v, want %v", got[0].ResetsAt, want)
	}
}

func TestParseAcceptsWindowWithoutUsableReset(t *testing.T) {
	for _, text := range []string{"Current session: 0% used", "Current session: 0% used · resets soon (America/Lima)", "Current session: 0% used · resets 3am (Nowhere/City)"} {
		if got := parseText(t, text, now); len(got) != 1 || !got[0].ResetsAt.IsZero() {
			t.Errorf("%q = %+v", text, got)
		}
	}
}

func TestParseCostSummaryHasNoWindows(t *testing.T) {
	if got := parseText(t, "Estimated cost: $0.0000\nUsage: 0 input, 0 output", now); len(got) != 0 {
		t.Fatalf("windows = %+v", got)
	}
}

func TestParseDetectsPromptExecution(t *testing.T) {
	for _, a := range []answer{{Turns: 1, Command: usageCommand, Result: sample}, {Result: sample}, {Turns: 1, Failed: true}} {
		if _, err := parse(usage(t, a), now); !errors.Is(err, provider.ErrRanAsPrompt) {
			t.Errorf("%+v: err = %v", a, err)
		}
	}
}

func TestParseDoesNotConfuseAnErrorWithAPrompt(t *testing.T) {
	_, err := parse(usage(t, answer{Failed: true, Result: "API Error: 500"}), now)
	if err == nil || errors.Is(err, provider.ErrRanAsPrompt) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsInvalidJSON(t *testing.T) {
	if _, err := parse([]byte("nope"), now); err == nil {
		t.Fatal("expected an error")
	}
}

func TestParseRejectsLimitLinesItDoesNotUnderstand(t *testing.T) {
	for _, line := range []string{"Current week (all models): 48% used · resets Dec 4, 7am", "Current week (all models): 48% used · day 4 of 7 · resets Dec 4, 7am", "Current week (all models): <1% used", "Current session: unlimited"} {
		text := "Current session: 80% used\n" + line
		if got, err := parse(usage(t, answer{Command: usageCommand, Result: text}), now); err == nil {
			t.Errorf("%q = %+v", line, got)
		}
	}
}

func TestParseIgnoresOtherLinesStartingWithCurrent(t *testing.T) {
	if got := parseText(t, "Current session: 80% used\nCurrently using extra usage", now); len(got) != 1 {
		t.Fatalf("windows = %+v", got)
	}
}

func TestParseNeedsEvidenceToReportAPrompt(t *testing.T) {
	if _, err := parse([]byte(`{"error":"not authenticated"}`), now); err == nil || errors.Is(err, provider.ErrRanAsPrompt) {
		t.Fatalf("err = %v", err)
	}
}
