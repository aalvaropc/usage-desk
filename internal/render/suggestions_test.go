package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/report"
)

func suggestionSource(used float64, reset time.Duration) quota.Source {
	return quota.Source{ID: "codex", Name: "Codex", Vendor: quota.Codex, Status: quota.StatusOK, FetchedAt: now,
		Windows: []quota.Window{{Used: 5, Duration: quota.FiveHours, ResetsAt: now.Add(time.Hour)}, {Used: used, Duration: quota.Week, ResetsAt: now.Add(reset)}}}
}

func TestSuggestionsExplainWeeklyQuotaAboutToReset(t *testing.T) {
	out := limits(t, Style{}, suggestionSource(10, 18*time.Hour))
	lineWith(t, out, "APROVECHA", "Codex", "90%", "semana", "18 h", "se renueva")
}

func TestSuggestionsNoticeUnderusedQuotaAfterTheCycleHasAdvanced(t *testing.T) {
	out := limits(t, Style{}, suggestionSource(10, 96*time.Hour))
	lineWith(t, out, "USA MÁS", "Codex", "10%", "43%", "semana")
}

func TestSuggestionsMoveWorkAwayFromAFastSession(t *testing.T) {
	busy := claudeSource()
	busy.Windows = []quota.Window{{Used: 37, Duration: quota.FiveHours, ResetsAt: now.Add(261 * time.Minute)}, {Used: 28, Duration: quota.Week, ResetsAt: now.Add(124 * time.Hour)}}
	out := limits(t, Style{}, busy, suggestionSource(1, 163*time.Hour))
	lineWith(t, out, "REPARTE", "Codex", "Claude principal", "5 h", "63%")
}

func TestEnglishSuggestionLabelsAreSeparatedFromTheirExplanation(t *testing.T) {
	busy := claudeSource()
	busy.Windows[0].Used = 90
	var b bytes.Buffer
	if err := (Text{}).Limits(&b, report.NewLimits([]quota.Source{busy, suggestionSource(1, 163*time.Hour)}, now)); err != nil {
		t.Fatal(err)
	}
	lineWith(t, b.String(), "SPREAD USAGE ", "Move work", "Codex")
}

func TestUseNowAgreesWithRebalancingEvenWhenBusyQuotaExpiresSoon(t *testing.T) {
	busy := claudeSource()
	busy.Windows = []quota.Window{{Used: 37, Duration: quota.FiveHours, ResetsAt: now.Add(261 * time.Minute)}, {Used: 28, Duration: quota.Week, ResetsAt: now.Add(6 * time.Hour)}}
	out := limits(t, Style{}, busy, suggestionSource(1, 163*time.Hour))
	lineWith(t, out, "USA AHORA", "Codex")
	lineWith(t, out, "REPARTE", "Claude principal", "Codex")
}

func TestSuggestionsDoNotCallFreshOrNormallyUsedWeeksUnderused(t *testing.T) {
	for _, s := range []quota.Source{suggestionSource(1, 167*time.Hour), suggestionSource(45, 96*time.Hour)} {
		out := limits(t, Style{}, s)
		if strings.Contains(out, "USA MÁS") || strings.Contains(out, "APROVECHA") || strings.Contains(out, "REPARTE") {
			t.Errorf("unnecessary suggestion:\n%s", out)
		}
	}
}

func TestSuggestionsDoNotRecommendUnavailableOrConstrainedSources(t *testing.T) {
	for _, change := range []func(*quota.Source){
		func(s *quota.Source) { s.Stale = true },
		func(s *quota.Source) { s.Status = quota.StatusError },
		func(s *quota.Source) { s.Windows[0].Used = 100 },
		func(s *quota.Source) { s.Windows[0].Used = 85 },
		func(s *quota.Source) { s.Windows[0].Used = 40; s.Windows[0].ResetsAt = now.Add(4 * time.Hour) },
		func(s *quota.Source) { s.Windows[1].ResetsAt = now.Add(-time.Hour) },
		func(s *quota.Source) { s.Windows[1].ResetsAt = time.Time{} },
	} {
		s := suggestionSource(10, 18*time.Hour)
		change(&s)
		out := limits(t, Style{}, s)
		if strings.Contains(out, "APROVECHA") || strings.Contains(out, "USA MÁS") || strings.Contains(out, "REPARTE") {
			t.Errorf("unsafe suggestion for %+v:\n%s", s, out)
		}
	}
}

func TestSuggestionsAreStructuredInJSON(t *testing.T) {
	var b bytes.Buffer
	if err := (JSON{}).Limits(&b, report.NewLimits([]quota.Source{suggestionSource(10, 18*time.Hour)}, now)); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Suggestions []struct {
			Reason string  `json:"reason"`
			Source string  `json:"source_id"`
			Left   float64 `json:"left_percent"`
		} `json:"suggestions"`
	}
	if err := json.Unmarshal(b.Bytes(), &got); err != nil || len(got.Suggestions) != 1 || got.Suggestions[0].Reason != "renewing_soon" || got.Suggestions[0].Source != "codex" || got.Suggestions[0].Left != 90 {
		t.Fatalf("suggestions = %s (%v)", b.String(), err)
	}
}

func TestExhaustedSourceDoesNotHideActivePressuredSource(t *testing.T) {
	exhausted := quota.Source{ID: "codex", Name: "Codex", Vendor: quota.Codex, Status: quota.StatusOK, FetchedAt: now,
		Windows: []quota.Window{{Used: 32, Duration: quota.FiveHours, ResetsAt: now.Add(2 * time.Hour)}, {Used: 100, Duration: quota.Week, ResetsAt: now.Add(61 * time.Hour)}}}
	pressured := quota.Source{ID: "antigravity:gemini", Name: "Antigravity Gemini", Vendor: quota.Antigravity, Status: quota.StatusOK, FetchedAt: now,
		Windows: []quota.Window{{Used: 7, Duration: quota.FiveHours, ResetsAt: now.Add(3 * time.Hour)}, {Used: 87, Duration: quota.Week, ResetsAt: now.Add(39 * time.Hour)}}}
	roomy := quota.Source{ID: "antigravity:claude/gpt", Name: "Antigravity Claude/GPT", Vendor: quota.Antigravity, Status: quota.StatusOK, FetchedAt: now,
		Windows: []quota.Window{{Duration: quota.FiveHours}, {Used: 50, Duration: quota.Week, ResetsAt: now.Add(41 * time.Hour)}}}
	out := limits(t, Style{}, exhausted, pressured, roomy)
	lineWith(t, out, "EVITA", "Codex")
	lineWith(t, out, "REPARTE", "Antigravity Gemini", "Antigravity Claude/GPT", "13%")
}

func TestExhaustedSourceAloneDoesNotEmitSpreadUsage(t *testing.T) {
	exhausted := quota.Source{ID: "codex", Name: "Codex", Vendor: quota.Codex, Status: quota.StatusOK, FetchedAt: now,
		Windows: []quota.Window{{Used: 32, Duration: quota.FiveHours, ResetsAt: now.Add(2 * time.Hour)}, {Used: 100, Duration: quota.Week, ResetsAt: now.Add(61 * time.Hour)}}}
	out := limits(t, Style{}, exhausted, suggestionSource(1, 163*time.Hour))
	lineWith(t, out, "EVITA", "Codex")
	if strings.Contains(out, "REPARTE") {
		t.Fatalf("exhausted source must not emit REPARTE:\n%s", out)
	}
}

func TestComfortableShortWindowDoesNotTriggerSpreadUsage(t *testing.T) {
	comfortable := quota.Source{ID: "claude:1", Name: "Claude principal", Vendor: quota.Claude, Status: quota.StatusOK, FetchedAt: now,
		Windows: []quota.Window{{Used: 78, Duration: quota.FiveHours, ResetsAt: now.Add(45 * time.Minute)}, {Used: 28, Duration: quota.Week, ResetsAt: now.Add(119 * time.Hour)}}}
	out := limits(t, Style{}, comfortable, suggestionSource(1, 163*time.Hour))
	if strings.Contains(out, "REPARTE") {
		t.Fatalf("comfortable short window must not emit REPARTE:\n%s", out)
	}
}
