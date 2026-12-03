package history

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

func token(ts, total, input, output string) string {
	return tokenFor("codex", ts, total, input, output)
}

func tokenFor(limit, ts, total, input, output string) string {
	return `{"timestamp":"` + ts + `","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":` + total + `},"last_token_usage":{"input_tokens":` + input + `,"cached_input_tokens":3,"output_tokens":` + output + `}},"rate_limits":{"limit_id":"` + limit + `","primary":{"used_percent":50,"window_minutes":300,"resets_at":1796108461},"secondary":{"used_percent":80,"window_minutes":10080,"resets_at":0}}}}`
}

func turn(ts string) string {
	return `{"timestamp":"` + ts + `","type":"turn_context","payload":{"model":"gpt-6.2-sol","effort":"high","cwd":"/home/u/github/app"}}`
}

func readCodex(t *testing.T, lines ...string) Activity {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "sessions", "2026", "r.jsonl"), lines...)
	return read(t, Codex{Root: root, Home: home})
}

func TestCodexCountsNewTotalsPerModel(t *testing.T) {
	got := readCodex(t,
		`{"timestamp":"2026-11-26T09:00:00Z","type":"session_meta","payload":{"cwd":"/home/u/github/app"}}`,
		token("2026-11-26T09:00:01Z", "0", "0", "0"), turn("2026-11-26T09:00:02Z"),
		token("2026-11-26T09:01:00Z", "10", "8", "2"), token("2026-11-26T09:01:05Z", "10", "8", "2"), token("2026-11-26T09:02:00Z", "30", "15", "5"))
	if len(got.Events) != 2 || got.Unidentified != 1 {
		t.Fatalf("events = %d unidentified = %d", len(got.Events), got.Unidentified)
	}
	e := got.Events[0]
	if e.Model != "gpt-6.2-sol" || e.Effort != "high" || e.Input != 5 || e.CacheRead != 3 || e.Output != 2 || e.Project != "~/github/app" {
		t.Fatalf("event = %+v", e)
	}
}

func TestCodexReadsLimitsOfTheMainPlanOnly(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "sessions", "r.jsonl"), turn("2026-11-26T09:00:00Z"), token("2026-11-26T09:01:00Z", "10", "8", "2"), tokenFor("premium", "2026-11-26T09:02:00Z", "20", "8", "2"))
	got, _, err := Codex{Root: root}.LimitPoints(t.Context(), since)
	if err != nil || len(got) != 2 || got[1].Key != quota.KeyWeekly || got[1].Used != 80 {
		t.Fatalf("limits = %+v err = %v", got, err)
	}
	if !got[1].Resets.IsZero() {
		t.Errorf("reset = %v, want none", got[1].Resets)
	}
}

func TestCodexDoesNotCountATotalRepeatedAcrossTheStart(t *testing.T) {
	got := readCodex(t, turn("2026-11-24T09:00:00Z"), token("2026-11-24T23:59:59Z", "10", "8", "2"), token("2026-11-25T00:00:01Z", "10", "8", "2"))
	if len(got.Events) != 0 {
		t.Fatalf("events = %+v", got.Events)
	}
}

func TestCodexNeverReportsNegativeInput(t *testing.T) {
	got := readCodex(t, turn("2026-11-26T09:00:00Z"), token("2026-11-26T09:01:00Z", "10", "1", "2"))
	if len(got.Events) != 1 || got.Events[0].Input != 0 {
		t.Fatalf("events = %+v", got.Events)
	}
}

func TestCodexLimitPointsReportProblems(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "sessions", "r.jsonl")
	write(t, path, turn("2026-11-26T09:00:00Z"), token("2026-11-26T09:01:00Z", "10", "8", "2"))
	if err := os.Symlink(filepath.Join(root, "gone"), filepath.Join(root, "sessions", "broken.jsonl")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink privilege unavailable: %v", err)
		}
		t.Fatal(err)
	}
	points, unreadable, err := Codex{Root: root}.LimitPoints(context.Background(), since)
	if err != nil || len(points) != 2 || unreadable != 1 {
		t.Fatalf("points = %d unreadable = %d err = %v", len(points), unreadable, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := (Codex{Root: root}).LimitPoints(ctx, since); err == nil || !strings.Contains(err.Error(), "cancel") {
		t.Fatalf("err = %v", err)
	}
}
