package collect

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/account"
	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/provider/antigravity"
	"github.com/aalvaropc/usage-desk/internal/provider/claude"
	"github.com/aalvaropc/usage-desk/internal/provider/codex"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	claudeOK = `printf '%s' '{"num_turns":0,"local_command":"usage","result":"Current session: 11% used\nCurrent week (all models): 48% used"}'`
	agyOK    = `printf '%s' '{"num_turns":0,"command":{"name":"usage","data":{"groups":[{"name":"Gemini Models","description":"Models within this group: X","buckets":[{"window":"weekly","remaining_fraction":0.5,"reset_time":"2030-12-03T08:47:50Z"}]}]}}}'`
	codexOK  = `while read -r line; do case "$line" in
*'"initialize"'*) echo '{"id":1,"result":{}}';;
*rateLimits/read*) echo '{"method":"noise"}'; echo '{"id":2,"result":{"rateLimits":{"limitId":"codex","planType":"plus","secondary":{"usedPercent":35,"windowDurationMins":10080,"resetsAt":1996616826}}}}';;
*consume*) echo consumed >> "$HOME/consumed";;
esac; done`
)

type lab struct {
	t        *testing.T
	home     string
	bin      string
	cache    string
	accounts []account.Account
	timeout  time.Duration
	options  Options
}

func newLab(t *testing.T) *lab {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell provider fixtures; native subprocesses are covered in internal/process")
	}
	l := &lab{t: t, home: t.TempDir(), bin: t.TempDir(), accounts: []account.Account{{Name: account.MainName}}, timeout: 5 * time.Second}
	l.cache = filepath.Join(l.home, "cache")
	t.Setenv("HOME", l.home)
	t.Setenv("PATH", l.bin+":/usr/bin:/bin")
	l.login(l.home, "u-1")
	l.script("claude", claudeOK)
	l.script("codex", codexOK)
	l.script("agy", agyOK)
	return l
}

func (l *lab) login(dir, id string) {
	l.t.Helper()
	raw := `{"oauthAccount":{"accountUuid":"` + id + `","organizationUuid":"o-` + id + `","emailAddress":"person@example.com","organizationType":"claude_max"}}`
	l.write(filepath.Join(dir, ".claude.json"), raw, 0o600)
}

func (l *lab) script(name, body string) {
	l.t.Helper()
	l.write(filepath.Join(l.bin, name), "#!/bin/sh\necho run >> \"$HOME/"+name+".calls\"\n"+body+"\n", 0o755)
}

func (l *lab) write(path, text string, mode os.FileMode) {
	l.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		l.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		l.t.Fatal(err)
	}
}

func (l *lab) calls(name string) int {
	raw, err := os.ReadFile(filepath.Join(l.home, name+".calls"))
	if err != nil {
		return 0
	}
	return strings.Count(string(raw), "run")
}

func (l *lab) run(ctx context.Context) ([]quota.Source, error) {
	runner := process.Runner{Dir: l.home, Grace: 300 * time.Millisecond}
	c := Collector{
		Providers: append(claude.New(account.Resolve(l.accounts, l.home), runner, time.Now), codex.New(runner), antigravity.New(runner)),
		Cache:     NewCache(l.cache),
		Locate:    process.Locate,
		Now:       time.Now,
		Timeout:   l.timeout,
	}
	return c.Collect(ctx, l.options)
}

func (l *lab) collect() map[string]quota.Source {
	l.t.Helper()
	sources, err := l.run(context.Background())
	if err != nil {
		l.t.Fatal(err)
	}
	out := map[string]quota.Source{}
	for _, s := range sources {
		out[s.Name] = s
	}
	return out
}

func TestCollectReadsEverySource(t *testing.T) {
	l := newLab(t)
	got := l.collect()
	for _, name := range []string{"Claude " + account.MainName, "Codex", "Antigravity Gemini"} {
		if s, ok := got[name]; !ok || !s.Live() || s.FetchedAt.IsZero() {
			t.Errorf("%s = %+v", name, s)
		}
	}
	if got["Claude "+account.MainName].Plan != "Max" {
		t.Errorf("plan = %q", got["Claude "+account.MainName].Plan)
	}
	if _, err := os.Stat(filepath.Join(l.home, "consumed")); err == nil {
		t.Error("reset credits must never be consumed")
	}
}

func TestOneFailureDoesNotHideOthers(t *testing.T) {
	l := newLab(t)
	l.script("codex", "exit 3")
	if err := os.Remove(filepath.Join(l.bin, "agy")); err != nil {
		t.Fatal(err)
	}
	got := l.collect()
	if !got["Claude "+account.MainName].Live() {
		t.Errorf("claude = %+v", got["Claude "+account.MainName])
	}
	if s := got["Codex"]; s.Status != quota.StatusError || s.Message == "" {
		t.Errorf("codex = %+v", s)
	}
	if s := got["Antigravity"]; s.Status != quota.StatusError || !strings.Contains(s.Message, "not installed") {
		t.Errorf("antigravity = %+v", s)
	}
}

func TestSlowCommandsTimeOut(t *testing.T) {
	cases := map[string]struct{ binary, body, source string }{
		"command":                {"agy", "exec sleep 20", "Antigravity"},
		"ignores interruption":   {"agy", "trap '' INT\nsleep 20", "Antigravity"},
		"session":                {"codex", "exec sleep 20", "Codex"},
		"child keeps the output": {"codex", "sleep 20 &\nwait", "Codex"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			l := newLab(t)
			l.timeout = 300 * time.Millisecond
			l.script(c.binary, c.body)
			start := time.Now()
			got := l.collect()[c.source]
			if elapsed := time.Since(start); elapsed > 4*time.Second {
				t.Fatalf("took %v", elapsed)
			}
			if got.Status != quota.StatusError || !strings.Contains(got.Message, "took longer") {
				t.Fatalf("source = %+v", got)
			}
		})
	}
}

func TestCancellationStopsEverything(t *testing.T) {
	l := newLab(t)
	l.script("agy", "exec sleep 20")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := l.run(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("took %v", elapsed)
	}
}

func TestCacheIsReusedForAMinuteUnlessFresh(t *testing.T) {
	l := newLab(t)
	l.collect()
	l.collect()
	if n := l.calls("claude"); n != 1 {
		t.Fatalf("calls = %d, want 1", n)
	}
	l.options.Fresh = true
	l.collect()
	if n := l.calls("claude"); n != 2 {
		t.Fatalf("calls = %d, want 2", n)
	}
}

func TestCacheIsNotReusedAfterAccountSwitch(t *testing.T) {
	l := newLab(t)
	l.collect()
	l.login(l.home, "u-2")
	l.collect()
	if n := l.calls("claude"); n != 2 {
		t.Fatalf("calls = %d, want 2", n)
	}
}

func TestCacheFromAnotherVersionIsIgnored(t *testing.T) {
	l := newLab(t)
	l.write(filepath.Join(l.cache, cacheName), `{"codex":{"at":"2026-12-01T00:00:00Z"}}`, 0o600)
	if s := l.collect()["Codex"]; !s.Live() {
		t.Fatalf("codex = %+v", s)
	}
}

func TestUnusableCacheFolderIsReportedButNotFatal(t *testing.T) {
	l := newLab(t)
	l.write(filepath.Join(l.home, "file"), "", 0o600)
	l.cache = filepath.Join(l.home, "file", "cache")
	sources, err := l.run(context.Background())
	if err == nil {
		t.Error("the problem must be reported")
	}
	for _, s := range sources {
		if !s.Live() {
			t.Errorf("source = %+v", s)
		}
	}
}

func TestFailureShowsOldDataAsStale(t *testing.T) {
	l := newLab(t)
	l.collect()
	l.script("agy", "exit 1")
	l.options.Fresh = true
	if s := l.collect()["Antigravity Gemini"]; !s.Stale || s.Message == "" || len(s.Windows) != 1 {
		t.Fatalf("source = %+v", s)
	}
}

func TestStaleDataDropsRenewedWindows(t *testing.T) {
	now := time.Now()
	e := entry{At: now.Add(-time.Hour), Sources: []quota.Source{{ID: "x", Windows: []quota.Window{
		{Duration: quota.FiveHours, ResetsAt: now.Add(-time.Minute)},
		{Duration: quota.Week, ResetsAt: now.Add(time.Hour)},
	}}}}
	got := e.stale(errors.New("failed"), now)
	if len(got) != 1 || len(got[0].Windows) != 1 || got[0].Windows[0].Duration != quota.Week {
		t.Fatalf("sources = %+v", got)
	}
	e.At = now.Add(-25 * time.Hour)
	if got := e.stale(errors.New("failed"), now); len(got) != 0 {
		t.Fatalf("sources older than a day = %+v", got)
	}
}

func TestMissingSessionNeverLooksLikeZeroUsage(t *testing.T) {
	l := newLab(t)
	l.collect()
	l.script("claude", `printf '%s' '{"num_turns":0,"local_command":"usage","result":"Usage: 0 input, 0 output"}'`)
	l.options.Fresh = true
	if s := l.collect()["Claude "+account.MainName]; s.Status != quota.StatusNoSession || len(s.Windows) != 0 {
		t.Fatalf("source = %+v", s)
	}
}

func TestCommandTreatedAsPromptIsBlockedUntilBinaryChanges(t *testing.T) {
	l := newLab(t)
	l.options.Fresh = true
	l.script("claude", `printf '%s' '{"num_turns":1,"result":"hi"}'`)
	l.collect()
	l.collect()
	if n := l.calls("claude"); n != 1 {
		t.Fatalf("calls = %d, want 1", n)
	}
	l.script("claude", claudeOK)
	if s := l.collect()["Claude "+account.MainName]; !s.Live() {
		t.Fatalf("source = %+v", s)
	}
}

func TestTemporaryErrorsAreRetried(t *testing.T) {
	cases := map[string]string{
		"claude": `printf '%s' '{"is_error":true,"num_turns":0,"result":"API Error: 500"}'; exit 1`,
		"agy":    `printf '%s' '{"status":"ERROR","num_turns":0,"error":"offline"}'; exit 1`,
	}
	for binary, body := range cases {
		t.Run(binary, func(t *testing.T) {
			l := newLab(t)
			l.options.Fresh = true
			l.script(binary, body)
			l.collect()
			l.collect()
			if n := l.calls(binary); n != 2 {
				t.Fatalf("calls = %d, want 2", n)
			}
		})
	}
}

func TestSecondAccountUsesItsOwnFolder(t *testing.T) {
	l := newLab(t)
	dir := filepath.Join(l.home, ".claude-otra")
	l.accounts = append(l.accounts, account.Account{Name: "otra", Dir: dir})
	if s := l.collect()["Claude otra"]; s.Status != quota.StatusUnconfigured || !strings.Contains(s.Message, "CLAUDE_CONFIG_DIR") {
		t.Fatalf("before login = %+v", s)
	}
	l.login(dir, "u-9")
	l.script("claude", `case "$CLAUDE_CONFIG_DIR" in *otra) u=77;; *) u=11;; esac
printf '{"num_turns":0,"local_command":"usage","result":"Current week (all models): %s%% used"}' "$u"`)
	l.options.Fresh = true
	got := l.collect()
	for name, want := range map[string]float64{"Claude " + account.MainName: 11, "Claude otra": 77} {
		if w, _ := got[name].Longest(); w.Used != want {
			t.Errorf("%s = %v, want %v", name, w.Used, want)
		}
	}
}

func TestRepeatedAccountIsReported(t *testing.T) {
	l := newLab(t)
	dir := filepath.Join(l.home, ".claude-otra")
	l.login(dir, "u-1")
	l.accounts = append(l.accounts, account.Account{Name: "otra", Dir: dir})
	if s := l.collect()["Claude otra"]; s.Status != quota.StatusError || !strings.Contains(s.Message, "same account") {
		t.Fatalf("source = %+v", s)
	}
}

func TestCacheNeverStoresPersonalData(t *testing.T) {
	l := newLab(t)
	l.collect()
	raw, err := os.ReadFile(filepath.Join(l.cache, cacheName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "example.com") || strings.Contains(string(raw), "u-1") {
		t.Fatal("cache contains personal data")
	}
}

func TestFetchTimeIsTakenWhenTheAnswerArrives(t *testing.T) {
	l := newLab(t)
	l.script("agy", "sleep 0.4\n"+agyOK)
	start := time.Now()
	if s := l.collect()["Antigravity Gemini"]; s.FetchedAt.Sub(start) < 300*time.Millisecond {
		t.Fatalf("fetched %v after start", s.FetchedAt.Sub(start))
	}
}

func TestBlockSurvivesAnInterruption(t *testing.T) {
	l := newLab(t)
	l.options.Fresh = true
	l.script("claude", `printf '%s' '{"num_turns":1,"result":"hi"}'`)
	l.script("agy", "exec sleep 20")
	for range 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		if _, err := l.run(ctx); err == nil {
			t.Error("an interrupted run must fail")
		}
		cancel()
	}
	if n := l.calls("claude"); n != 1 {
		t.Fatalf("calls = %d, want 1", n)
	}
}

func TestTimeoutIsNotRepeatedRightAway(t *testing.T) {
	l := newLab(t)
	l.options.Fresh = true
	l.timeout = 200 * time.Millisecond
	l.script("agy", "exec sleep 20")
	l.collect()
	l.timeout = 5 * time.Second
	if s := l.collect()["Antigravity"]; !strings.Contains(s.Message, "retry in") {
		t.Errorf("source = %+v", s)
	}
	if n := l.calls("agy"); n != 1 {
		t.Fatalf("calls = %d, want 1", n)
	}
}

func TestRetryClearsBlocksAndPauses(t *testing.T) {
	l := newLab(t)
	l.options.Fresh = true
	l.script("claude", `if [ -e "$HOME/fixed" ]; then `+claudeOK+`; else printf '%s' '{"num_turns":1,"result":"hi"}'; fi`)
	l.collect()
	l.write(filepath.Join(l.home, "fixed"), "", 0o600)
	if s := l.collect()["Claude "+account.MainName]; s.Live() || !strings.Contains(s.Message, "usage doctor --retry") {
		t.Fatalf("blocked = %+v", s)
	}
	l.options.Retry = true
	if s := l.collect()["Claude "+account.MainName]; !s.Live() {
		t.Fatalf("retried = %+v", s)
	}
}

func TestAnswerSurvivesAChildThatKeepsTheOutputOpen(t *testing.T) {
	l := newLab(t)
	l.script("claude", "sleep 3 &\n"+claudeOK)
	if s := l.collect()["Claude "+account.MainName]; !s.Live() {
		t.Fatalf("source = %+v", s)
	}
}

func TestFormatChangeShowsOldDataInsteadOfSignedOut(t *testing.T) {
	l := newLab(t)
	l.collect()
	l.script("claude", `printf '%s' '{"num_turns":0,"local_command":"usage","result":"Current session: lots used"}'`)
	l.options.Fresh = true
	if s := l.collect()["Claude "+account.MainName]; !s.Stale || len(s.Windows) != 2 {
		t.Fatalf("source = %+v", s)
	}
}

func TestSameUserInTwoOrganizationsIsTwoAccounts(t *testing.T) {
	l := newLab(t)
	dir := filepath.Join(l.home, ".claude-team")
	l.write(filepath.Join(dir, ".claude.json"), `{"oauthAccount":{"accountUuid":"u-1","organizationUuid":"team"}}`, 0o600)
	l.accounts = append(l.accounts, account.Account{Name: "team", Dir: dir})
	if s := l.collect()["Claude team"]; !s.Live() {
		t.Fatalf("source = %+v", s)
	}
}
