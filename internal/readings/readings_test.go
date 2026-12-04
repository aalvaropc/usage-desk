package readings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

var start = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func source(used float64) quota.Source {
	return quota.Source{ID: "codex", Name: "Codex", Status: quota.StatusOK, Windows: []quota.Window{{Used: used, ResetsAt: start.Add(48 * time.Hour), Duration: quota.Week}}}
}

func newStore(t *testing.T) Store {
	t.Helper()
	return NewStore(filepath.Join(t.TempDir(), "d", "readings.jsonl"))
}

func (s Store) mustAppend(t *testing.T, at time.Time, sources ...quota.Source) {
	t.Helper()
	if err := s.Append(sources, at); err != nil {
		t.Fatal(err)
	}
}

func (s Store) mustLoad(t *testing.T) []Reading {
	t.Helper()
	all, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func (s Store) mustWrite(t *testing.T, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRoundTripWithPrivatePermissions(t *testing.T) {
	s := newStore(t)
	s.mustAppend(t, start, source(10))
	got := s.mustLoad(t)
	if len(got) != 1 || got[0].Used != 10 || got[0].Source != "codex" || got[0].Name != "Codex" || got[0].Key != quota.KeyWeekly {
		t.Fatalf("readings = %+v", got)
	}
	info, err := os.Stat(s.path)
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("info = %v err = %v", info, err)
	}
}

func TestAppendSkipsRepeatedRecentReadings(t *testing.T) {
	s := newStore(t)
	s.mustAppend(t, start, source(10))
	s.mustAppend(t, start.Add(time.Minute), source(10))
	s.mustAppend(t, start.Add(2*time.Minute), source(11))
	s.mustAppend(t, start.Add(20*time.Minute), source(11))
	if got := s.mustLoad(t); len(got) != 3 {
		t.Fatalf("readings = %d, want 3", len(got))
	}
}

func TestReusingAnAnswerDoesNotCreateANewObservation(t *testing.T) {
	s := newStore(t)
	answer := source(10)
	answer.FetchedAt = start
	s.mustAppend(t, start, answer)
	s.mustAppend(t, start.Add(20*time.Minute), answer)
	got := s.mustLoad(t)
	if len(got) != 1 || !got[0].Time.Equal(start) {
		t.Fatalf("cached observation was recorded again: %+v", got)
	}
}

func TestAppendIgnoresStaleAndFailedSources(t *testing.T) {
	s := newStore(t)
	stale, failed := source(1), source(2)
	stale.Stale, failed.Status = true, quota.StatusError
	s.mustAppend(t, start, stale, failed)
	if got := s.mustLoad(t); len(got) != 0 {
		t.Fatalf("readings = %+v", got)
	}
}

func TestLongLineDoesNotBlockTheStore(t *testing.T) {
	s := newStore(t)
	s.mustWrite(t, strings.Repeat("x", 100_000)+"\n")
	s.mustAppend(t, start, source(1))
	if got := s.mustLoad(t); len(got) != 1 {
		t.Fatalf("readings = %d, want 1", len(got))
	}
}

func TestUnfinishedLineDoesNotSwallowTheNextReading(t *testing.T) {
	s := newStore(t)
	s.mustWrite(t, `{"t":"2026-`)
	s.mustAppend(t, start, source(1))
	if got := s.mustLoad(t); len(got) != 1 {
		t.Fatalf("readings = %d, want 1", len(got))
	}
}

func TestCompactKeepsRecentReadingsAndOnePerOldDay(t *testing.T) {
	at := func(days, hours int) Reading {
		return Reading{Time: start.AddDate(0, 0, -days).Add(time.Duration(hours) * time.Hour), Source: "codex", Key: quota.KeyWeekly, Used: float64(days*10 + hours)}
	}
	got := compact([]Reading{at(400, 0), at(30, 0), at(30, 2), at(1, 0), at(1, 2)}, start)
	var used []float64
	for _, r := range got {
		used = append(used, r.Used)
	}
	if len(used) != 3 || used[0] != 302 || used[1] != 10 || used[2] != 12 {
		t.Fatalf("kept = %v", used)
	}
}

func TestLargeFileIsCompacted(t *testing.T) {
	s := newStore(t)
	var old []Reading
	for i := range 12_000 {
		old = append(old, Reading{Time: start.AddDate(0, 0, -30).Add(time.Duration(i) * time.Second), Source: "codex", Key: quota.KeyWeekly, Used: 1, Resets: start})
	}
	lines, err := encode(old)
	if err != nil {
		t.Fatal(err)
	}
	s.mustWrite(t, string(lines))
	s.mustAppend(t, start, source(5))
	if got := s.mustLoad(t); len(got) != 2 || got[1].Used != 5 {
		t.Fatalf("readings = %d", len(got))
	}
}
