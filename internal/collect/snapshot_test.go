package collect

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

type testProvider struct {
	info  provider.Info
	fetch func(context.Context) ([]quota.Source, error)
}

func (p testProvider) Info() provider.Info { return p.info }
func (p testProvider) Ready() error        { return nil }
func (p testProvider) Fetch(ctx context.Context, _ string) ([]quota.Source, error) {
	return p.fetch(ctx)
}

func snapshotCollector(t *testing.T, age time.Duration) (Collector, entry) {
	t.Helper()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	s := quota.Source{ID: "test", Name: "Test", Status: quota.StatusOK, FetchedAt: now.Add(-age), Windows: []quota.Window{
		{Used: 40, Duration: quota.FiveHours, ResetsAt: now.Add(2 * time.Hour)},
		{Used: 20, Duration: quota.Week, ResetsAt: now.Add(3 * 24 * time.Hour)},
	}}
	e := entry{At: now.Add(-age), Identity: "account-a", Sources: []quota.Source{s}}
	p := testProvider{info: provider.Info{Key: "test", Identity: "account-a", Binary: "test", Source: s}, fetch: func(context.Context) ([]quota.Source, error) {
		t.Error("snapshot must not query a provider")
		return nil, errors.New("unexpected query")
	}}
	c := Collector{Providers: []provider.Provider{p}, Cache: NewCache(t.TempDir()), Now: func() time.Time { return now }, Locate: func(string) (process.Executable, error) {
		return process.Executable{Path: "test", Fingerprint: "version-a"}, nil
	}, Timeout: time.Second}
	if err := c.Cache.save(map[string]entry{"test": e}); err != nil {
		t.Fatal(err)
	}
	return c, e
}

func TestSnapshotReturnsOldDataWithoutCallingProviders(t *testing.T) {
	c, e := snapshotCollector(t, 5*time.Minute)
	got, refresh, ok := c.Snapshot()
	if !ok || !refresh || len(got) != 1 || !got[0].Stale || got[0].Windows[0].Used != 40 || !got[0].FetchedAt.Equal(e.At) {
		t.Fatalf("sources=%+v refresh=%t ok=%t", got, refresh, ok)
	}
	if saved := c.Cache.load()["test"]; saved.Sources[0].Stale {
		t.Fatal("reading a snapshot must not modify the stored answer")
	}
}

func TestSnapshotReusesFreshDataWithoutRefreshing(t *testing.T) {
	c, _ := snapshotCollector(t, 20*time.Second)
	got, refresh, ok := c.Snapshot()
	if !ok || refresh || len(got) != 1 || got[0].Stale {
		t.Fatalf("sources=%+v refresh=%t ok=%t", got, refresh, ok)
	}
}

func TestSnapshotStillReturnsCachedProvidersWhenAnotherHasNoAnswer(t *testing.T) {
	c, _ := snapshotCollector(t, 5*time.Minute)
	p := testProvider{info: provider.Info{Key: "missing", Identity: "new-account", Binary: "missing", Source: quota.Source{ID: "missing", Name: "Missing"}}, fetch: func(context.Context) ([]quota.Source, error) {
		t.Fatal("snapshot queried missing provider")
		return nil, nil
	}}
	c.Providers = append(c.Providers, p)
	got, refresh, ok := c.Snapshot()
	if !ok || !refresh || len(got) != 2 || got[0].Windows[0].Used != 40 || len(got[1].Windows) != 0 {
		t.Fatalf("sources=%+v refresh=%t ok=%t", got, refresh, ok)
	}
}

func TestBackgroundFailuresRemainVisibleAndAreNotRetriedImmediately(t *testing.T) {
	c, e := snapshotCollector(t, 5*time.Minute)
	p := c.Providers[0].(testProvider)
	p.fetch = func(context.Context) ([]quota.Source, error) { return e.Sources, nil }
	var failures atomic.Int32
	missing := testProvider{info: provider.Info{Key: "missing", Binary: "missing", Source: quota.Source{ID: "missing", Name: "Missing"}}, fetch: func(context.Context) ([]quota.Source, error) { failures.Add(1); return nil, errors.New("offline") }}
	c.Providers = []provider.Provider{p, missing}
	if _, err := c.Collect(t.Context(), Options{Background: true}); err != nil {
		t.Fatal(err)
	}
	got, refresh, ok := c.Snapshot()
	if !ok || refresh || len(got) != 2 || got[1].Status != quota.StatusError || !strings.Contains(got[1].Message, "offline") {
		t.Fatalf("sources=%+v refresh=%t ok=%t", got, refresh, ok)
	}
	if _, err := c.Collect(t.Context(), Options{Background: true}); err != nil {
		t.Fatal(err)
	}
	if failures.Load() != 1 {
		t.Fatalf("failed source immediately retried %d times", failures.Load())
	}
	if _, err := c.Collect(t.Context(), Options{Fresh: true}); err != nil {
		t.Fatal(err)
	}
	if failures.Load() != 2 {
		t.Fatalf("--fresh must query again: %d", failures.Load())
	}
}

func TestCanceledQueryDoesNotPoisonTheNextRefresh(t *testing.T) {
	c, e := snapshotCollector(t, 5*time.Minute)
	if err := c.Cache.save(map[string]entry{}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var calls atomic.Int32
	p := c.Providers[0].(testProvider)
	p.fetch = func(query context.Context) ([]quota.Source, error) {
		if calls.Add(1) == 1 {
			cancel()
			<-query.Done()
			return nil, query.Err()
		}
		return e.Sources, nil
	}
	c.Providers = []provider.Provider{p}
	if _, err := c.Collect(ctx, Options{Fresh: true}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel=%v", err)
	}
	got, err := c.Collect(t.Context(), Options{Background: true})
	if err != nil || calls.Load() != 2 || len(got) != 1 || !got[0].Live() {
		t.Fatalf("retry calls=%d sources=%+v err=%v", calls.Load(), got, err)
	}
}

func TestCacheCanBeReplacedWhileASnapshotReaderIsOpen(t *testing.T) {
	c, e := snapshotCollector(t, 5*time.Minute)
	f, err := openCache(c.Cache.path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	e.Sources[0].Windows[0].Used = 65
	if err := c.Cache.save(map[string]entry{"test": e}); err != nil {
		t.Fatalf("replace with active snapshot reader: %v", err)
	}
	raw, err := io.ReadAll(f)
	if err != nil || !strings.Contains(string(raw), `"used":40`) {
		t.Fatalf("reader lost original snapshot: %s (%v)", raw, err)
	}
	if got := c.Cache.load()["test"].Sources[0].Windows[0].Used; got != 65 {
		t.Fatalf("new cache=%v", got)
	}
}

func TestSnapshotDoesNotExposeAnotherAccountOrDayOldData(t *testing.T) {
	for _, change := range []func(*entry){
		func(e *entry) { e.Identity = "account-b" },
		func(e *entry) { e.At = e.At.Add(-25 * time.Hour) },
		func(e *entry) { e.At = e.At.Add(time.Hour) },
	} {
		c, e := snapshotCollector(t, 5*time.Minute)
		change(&e)
		if err := c.Cache.save(map[string]entry{"test": e}); err != nil {
			t.Fatal(err)
		}
		if _, _, ok := c.Snapshot(); ok {
			t.Fatal("untrusted or expired snapshot must require a query")
		}
	}
}

func TestSnapshotDropsResetWindowsAndExpiredCredits(t *testing.T) {
	c, e := snapshotCollector(t, 20*time.Second)
	e.Sources[0].Windows[0].ResetsAt = c.Now().Add(-time.Second)
	e.Sources[0].Credits = []quota.Credit{{ExpiresAt: c.Now().Add(-time.Second)}, {ExpiresAt: c.Now().Add(time.Hour)}}
	if err := c.Cache.save(map[string]entry{"test": e}); err != nil {
		t.Fatal(err)
	}
	got, refresh, ok := c.Snapshot()
	if !ok || !refresh || len(got) != 1 || !got[0].Stale || len(got[0].Windows) != 1 || got[0].Windows[0].Duration != quota.Week || len(got[0].Credits) != 1 {
		t.Fatalf("sources=%+v refresh=%t ok=%t", got, refresh, ok)
	}
}

func TestSnapshotRespectsPromptBlocksAndTimeoutPauses(t *testing.T) {
	for _, change := range []func(*entry){
		func(e *entry) { e.Blocked = "version-a" },
		func(e *entry) { e.PausedTo = e.At.Add(time.Hour) },
	} {
		c, e := snapshotCollector(t, 5*time.Minute)
		change(&e)
		if err := c.Cache.save(map[string]entry{"test": e}); err != nil {
			t.Fatal(err)
		}
		got, refresh, ok := c.Snapshot()
		if !ok || refresh || len(got) != 1 || !got[0].Stale || strings.Contains(got[0].Message, "Refreshing") {
			t.Fatalf("sources=%+v refresh=%t ok=%t", got, refresh, ok)
		}
	}
}

func TestConcurrentBackgroundRefreshesQueryOnlyOnce(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	p := testProvider{info: provider.Info{Key: "test", Binary: "test"}, fetch: func(ctx context.Context) ([]quota.Source, error) {
		if calls.Add(1) == 1 {
			close(entered)
		}
		select {
		case <-release:
			return []quota.Source{{ID: "test", Status: quota.StatusOK, Windows: []quota.Window{{Duration: quota.Week}}}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	c := Collector{Providers: []provider.Provider{p}, Cache: NewCache(filepath.Join(t.TempDir(), "cache")), Now: time.Now, Locate: func(string) (process.Executable, error) {
		return process.Executable{Path: "test", Fingerprint: "test-version"}, nil
	}, Timeout: 5 * time.Second}
	done := make(chan error, 1)
	go func() { _, err := c.Collect(t.Context(), Options{Background: true}); done <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("first refresh never started")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err := c.Collect(ctx, Options{Background: true})
	close(release)
	if err != nil {
		t.Errorf("overlapping worker should skip: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("provider queried %d times", calls.Load())
	}
}

func TestFreshWaiterUsesTheAnswerFromAnOngoingRefresh(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	p := testProvider{info: provider.Info{Key: "test", Binary: "test"}, fetch: func(ctx context.Context) ([]quota.Source, error) {
		if calls.Add(1) == 1 {
			close(entered)
		}
		select {
		case <-release:
			return []quota.Source{{ID: "test", Status: quota.StatusOK, Windows: []quota.Window{{Duration: quota.Week}}}}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	// Some OS clocks return the same wall-clock timestamp across this entire
	// exchange. Coalescing must identify a new answer even at equal timestamps.
	fixed := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	c := Collector{Providers: []provider.Provider{p}, Cache: NewCache(t.TempDir()), Now: func() time.Time { return fixed }, Locate: func(string) (process.Executable, error) {
		return process.Executable{Path: "test", Fingerprint: "version"}, nil
	}, Timeout: 5 * time.Second}
	firstDone := make(chan error, 1)
	go func() { _, err := c.Collect(t.Context(), Options{Background: true}); firstDone <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("refresh never started")
	}
	started := make(chan struct{}, 1)
	waiter := c
	waiter.Now = func() time.Time {
		now := c.Now()
		select {
		case started <- struct{}{}:
		default:
		}
		return now
	}
	secondDone := make(chan error, 1)
	go func() { _, err := waiter.Collect(t.Context(), Options{Fresh: true}); secondDone <- err }()
	select {
	case <-started:
	case <-time.After(500 * time.Millisecond):
	}
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("--fresh repeated a query after waiting for a new answer: %d calls", calls.Load())
	}
}

func TestRefreshLockCoversRecordingTheObservation(t *testing.T) {
	c, _ := snapshotCollector(t, 5*time.Minute)
	p := c.Providers[0].(testProvider)
	p.fetch = func(context.Context) ([]quota.Source, error) {
		return []quota.Source{{ID: "test", Status: quota.StatusOK, Windows: []quota.Window{{Duration: quota.Week}}}}, nil
	}
	c.Providers = []provider.Provider{p}
	entered, release := make(chan struct{}), make(chan struct{})
	var records atomic.Int32
	c.Record = func([]quota.Source, time.Time) error {
		if records.Add(1) == 1 {
			close(entered)
			<-release
		}
		return nil
	}
	done := make(chan error, 1)
	go func() { _, err := c.Collect(t.Context(), Options{Background: true}); done <- err }()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("observation was never recorded")
	}
	_, err := c.Collect(t.Context(), Options{Background: true})
	close(release)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if records.Load() != 1 {
		t.Fatalf("overlapping recording calls: %d", records.Load())
	}
}
