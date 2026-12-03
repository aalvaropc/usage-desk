package history

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

type stub struct {
	vendor   quota.Vendor
	activity Activity
	err      error
}

func (s stub) Vendor() quota.Vendor { return s.vendor }

func (s stub) Read(context.Context, time.Time) (Activity, error) { return s.activity, s.err }

func TestLoadKeepsWorkingReadersWhenOneFails(t *testing.T) {
	log := Load(context.Background(), []Reader{
		stub{vendor: quota.Claude, activity: Activity{Events: []Event{{Model: "m"}}, Unreadable: 2}},
		stub{vendor: quota.Codex, err: errors.New("broken")},
	}, since)
	if len(log.Events) != 1 || len(log.Failures) != 1 || log.Failures[0].Vendor != quota.Codex || log.Gaps[quota.Claude].Unreadable != 2 {
		t.Fatalf("log = %+v", log)
	}
}

func TestMissingFoldersAreEmpty(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no")
	for _, r := range []Reader{claudeAt(missing), Codex{Root: missing}, Antigravity{Root: missing}} {
		if a := read(t, r); len(a.Events) != 0 || a.Unreadable != 0 {
			t.Errorf("%s = %+v", r.Vendor(), a)
		}
	}
}

func TestCancelledReadFails(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "p", "s1.jsonl"), reply("2026-11-26T10:00:00Z", "m1", "m", "5"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := claudeAt(root).Read(ctx, since); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestProjectName(t *testing.T) {
	cases := map[string]string{
		"/home/u/github/app/sub": "~/github/app",
		"/home/u/work":           "~/work",
		"/home/u":                "~",
		"/srv/x/y/z":             "/srv/x/y/z",
		"/home/user2/x":          "/home/user2/x",
		"":                       "?",
	}
	for dir, want := range cases {
		if got := projectName(dir, home); got != want {
			t.Errorf("projectName(%q) = %q, want %q", dir, got, want)
		}
	}
}

func TestWindowsProjectNamesRespectPathBoundaries(t *testing.T) {
	for _, tc := range []struct{ dir, home, want string }{
		{`C:\Users\Alice\github\app\sub`, `C:\Users\Alice`, "~/github/app"},
		{`c:\users\alice\work`, `C:\Users\Alice`, "~/work"},
		{`C:\Users\Alice2\work`, `C:\Users\Alice`, `C:\Users\Alice2\work`},
		{`C:\Users\k\work`, `C:\Users\K`, "~/work"},
	} {
		if got := projectName(tc.dir, tc.home); got != tc.want {
			t.Errorf("%q: %q", tc.dir, got)
		}
	}
}
