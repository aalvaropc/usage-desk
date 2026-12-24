package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/account"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

func cachedSandbox(t *testing.T) (sandbox, time.Time) {
	s := newSandbox(t)
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	s.write(".claude.json", `{"oauthAccount":{"accountUuid":"test-account","organizationUuid":"test-org"}}`)
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(os.Getenv("PATH"), name)
	s.write(path, "must never execute this provider while displaying a snapshot")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	id := account.Hash("test-account|test-org")
	source := quota.Source{ID: "claude:" + id, Vendor: quota.Claude, Name: "Claude " + account.MainName, Status: quota.StatusOK, FetchedAt: now.Add(-5 * time.Minute), Windows: []quota.Window{{Used: 40, Duration: quota.Week, ResetsAt: now.Add(3 * 24 * time.Hour)}}}
	raw, err := json.Marshal(map[string]any{"version": 2, "entries": map[string]any{"claude:" + account.MainName: map[string]any{"at": source.FetchedAt, "identity": id, "sources": []quota.Source{source}}}})
	if err != nil {
		t.Fatal(err)
	}
	s.write(filepath.Join(s.paths().cache, "cache.json"), string(raw))
	return s, now
}

func TestOldCachePrintsImmediatelyAndSchedulesRefresh(t *testing.T) {
	s, now := cachedSandbox(t)
	var out, errs bytes.Buffer
	starts := 0
	code := Run(context.Background(), nil, Env{Home: s.home, Getenv: func(string) string { return "" }, Now: func() time.Time { return now }, Out: &out, Err: &errs, StartRefresh: func() error { starts++; return nil }})
	if code != exitOK || starts != 1 || !strings.Contains(out.String(), "REFRESHING") || !strings.Contains(out.String(), "5 min ago") || strings.Contains(out.String(), "none: all") {
		t.Fatalf("code=%d starts=%d out=%s errors=%s", code, starts, out.String(), errs.String())
	}
	if _, err := os.Stat(s.paths().readings); !os.IsNotExist(err) {
		t.Fatalf("cached answers must not be recorded as new readings: %v", err)
	}
}

func TestFreshFlagDoesNotScheduleBackgroundWork(t *testing.T) {
	s, now := cachedSandbox(t)
	var out, errs bytes.Buffer
	starts := 0
	code := Run(context.Background(), []string{"--fresh"}, Env{Home: s.home, Getenv: func(string) string { return "" }, Now: func() time.Time { return now }, Out: &out, Err: &errs, StartRefresh: func() error { starts++; return nil }})
	// The fixture deliberately cannot execute; --fresh must try it and fail
	// instead of returning the old answer as a successful background refresh.
	if starts != 0 || code != exitFailure || strings.Contains(out.String(), "REFRESHING") {
		t.Fatalf("code=%d starts=%d out=%s", code, starts, out.String())
	}
}

func TestBackgroundWorkerNeverLaunchesAnotherWorker(t *testing.T) {
	s, now := cachedSandbox(t)
	var out, errs bytes.Buffer
	starts := 0
	code := Run(context.Background(), []string{"--fresh", "--json"}, Env{Home: s.home, Getenv: func(key string) string {
		if key == backgroundRefreshEnv {
			return "1"
		}
		return ""
	}, Now: func() time.Time { return now }, Out: &out, Err: &errs, StartRefresh: func() error { starts++; return nil }})
	if starts != 0 || code != exitOK || out.Len() != 0 {
		t.Fatalf("code=%d starts=%d out=%s", code, starts, out.String())
	}
}

func TestCanceledRequestDoesNotLaunchBackgroundWork(t *testing.T) {
	s, now := cachedSandbox(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, errs bytes.Buffer
	starts := 0
	code := Run(ctx, nil, Env{Home: s.home, Getenv: func(string) string { return "" }, Now: func() time.Time { return now }, Out: &out, Err: &errs, StartRefresh: func() error { starts++; return nil }})
	if code != exitInterrupted || starts != 0 || out.Len() != 0 {
		t.Fatalf("code=%d starts=%d out=%s", code, starts, out.String())
	}
}
