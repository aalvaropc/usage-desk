package codex

import (
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

const sample = `{"rateLimits":{"limitId":"codex","primary":{"usedPercent":82,"windowDurationMins":300,"resetsAt":1796108461},"secondary":{"usedPercent":35,"windowDurationMins":10080,"resetsAt":1796616826},"planType":"plus"},
"rateLimitsByLimitId":{"codex":{"limitId":"codex","primary":{"usedPercent":82,"windowDurationMins":300,"resetsAt":1796108461}},"spark":{"limitId":"spark","limitName":"Spark","secondary":{"usedPercent":12,"windowDurationMins":10080,"resetsAt":1796616826}}},
"rateLimitResetCredits":{"availableCount":2,"credits":[{"status":"available","expiresAt":0},{"status":"available","expiresAt":1798262022},{"status":"available","expiresAt":1797111732},{"status":"consumed","expiresAt":1797000000}]}}`

func TestParseReadsWindowsAndPlan(t *testing.T) {
	s, err := parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if five, ok := find(s, quota.KeyFiveHours); !ok || five.Used != 82 || five.ResetsAt.Unix() != 1796108461 {
		t.Errorf("5h = %+v", five)
	}
	if week, ok := find(s, quota.KeyWeekly); !ok || week.Used != 35 || week.Duration != quota.Week {
		t.Errorf("weekly = %+v", week)
	}
	if s.Plan != "Plus" || s.Status != quota.StatusOK {
		t.Errorf("source = %+v", s)
	}
}

func TestParseKeepsExtraLimitsAsModelWindows(t *testing.T) {
	s, err := parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if w, ok := find(s, "weekly:Spark"); !ok || w.Model != "Spark" || w.Used != 12 {
		t.Fatalf("spark = %+v ok = %v", w, ok)
	}
}

func TestParseSortsAvailableCreditsAndLeavesUndatedLast(t *testing.T) {
	s, err := parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Time{time.Unix(1797111732, 0), time.Unix(1798262022, 0), {}}
	if len(s.Credits) != len(want) {
		t.Fatalf("credits = %+v", s.Credits)
	}
	for i, at := range want {
		if !s.Credits[i].ExpiresAt.Equal(at) {
			t.Errorf("credit %d = %v, want %v", i, s.Credits[i].ExpiresAt, at)
		}
	}
}

func TestParseRejectsUnusableAnswers(t *testing.T) {
	for _, raw := range []string{"nope", `{"rateLimits":{}}`} {
		if _, err := parse([]byte(raw)); err == nil {
			t.Errorf("%s: expected an error", raw)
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
