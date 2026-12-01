package antigravity

import (
	"errors"
	"math"
	"testing"

	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const sample = `{"status":"SUCCESS","num_turns":0,"command":{"name":"usage","data":{"groups":[
{"name":"Gemini Models","description":"Models within this group: Gemini 4 Neon, Gemini 3.8 Flash","buckets":[{"window":"weekly","remaining_fraction":0.14,"reset_time":"2026-12-03T08:47:50Z"},{"window":"5h","remaining_fraction":1,"reset_time":"2026-12-01T09:41:51Z"}]},
{"name":"Claude and GPT models","description":"Models within this group: Claude Opus 5.5","buckets":[{"window":"weekly","remaining_fraction":0.01,"reset_time":"2026-12-03T08:40:24Z"},{"window":"5h","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"}]}]}}}`

func parseSample(t *testing.T) []quota.Source {
	t.Helper()
	sources, err := parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	return sources
}

func TestParseReturnsOneSourcePerGroup(t *testing.T) {
	s := parseSample(t)
	if len(s) != 2 || s[0].ID != "antigravity:gemini" || s[1].Name != "Antigravity Claude/GPT" {
		t.Fatalf("sources = %+v", s)
	}
	if w, _ := find(s[0], quota.KeyWeekly); math.Abs(w.Used-86) > 0.001 || w.ResetsAt.IsZero() {
		t.Errorf("weekly = %+v", w)
	}
	if len(s[0].Models) != 2 || s[0].Models[1] != "Gemini 3.8 Flash" {
		t.Errorf("models = %v", s[0].Models)
	}
}

func TestParseTreatsFullWindowsAsNotStarted(t *testing.T) {
	for _, s := range parseSample(t) {
		if w, ok := find(s, quota.KeyFiveHours); !ok || !w.Untouched() {
			t.Errorf("%s = %+v", s.Name, w)
		}
	}
}

func TestParseDetectsPromptExecution(t *testing.T) {
	for _, raw := range []string{`{"status":"SUCCESS","num_turns":1,"response":"hi"}`, `{"status":"SUCCESS","response":"hi"}`, `{"status":"ERROR","num_turns":1}`} {
		if _, err := parse([]byte(raw)); !errors.Is(err, provider.ErrRanAsPrompt) {
			t.Errorf("%s: err = %v", raw, err)
		}
	}
}

func TestParseDoesNotConfuseAnErrorWithAPrompt(t *testing.T) {
	_, err := parse([]byte(`{"status":"ERROR","num_turns":0,"error":"not logged in"}`))
	if err == nil || errors.Is(err, provider.ErrRanAsPrompt) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseRejectsUnusableAnswers(t *testing.T) {
	for _, raw := range []string{"nope", `{"command":{"name":"usage"}}`} {
		if _, err := parse([]byte(raw)); err == nil || errors.Is(err, provider.ErrRanAsPrompt) {
			t.Errorf("%s: err = %v", raw, err)
		}
	}
}

func find(s quota.Source, key string) (quota.Window, bool) {
	for _, w := range s.Windows {
		if w.Key() == key {
			return w, true
		}
	}
	return quota.Window{}, false
}

func TestParseNeedsEvidenceToReportAPrompt(t *testing.T) {
	if _, err := parse([]byte(`{"error":"not authenticated"}`)); err == nil || errors.Is(err, provider.ErrRanAsPrompt) {
		t.Fatalf("err = %v", err)
	}
	if _, err := parse([]byte(`{"response":"hi"}`)); !errors.Is(err, provider.ErrRanAsPrompt) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseSkipsGroupsWithoutLimits(t *testing.T) {
	got, err := parse([]byte(`{"command":{"name":"usage","data":{"groups":[{"name":"Empty"},{"name":"Gemini Models","buckets":[{"window":"5h","remaining_fraction":0.5}]}]}}}`))
	if err != nil || len(got) != 1 || got[0].Name != "Antigravity Gemini" {
		t.Fatalf("sources = %+v err = %v", got, err)
	}
	if _, err := parse([]byte(`{"command":{"name":"usage","data":{"groups":[{"name":"Empty"}]}}}`)); err == nil {
		t.Error("an answer without limits must fail")
	}
}
