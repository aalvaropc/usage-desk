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
)

type result struct {
	code int
	out  string
	errs string
}

type sandbox struct {
	t    *testing.T
	home string
}

func newSandbox(t *testing.T) sandbox {
	t.Helper()
	s := sandbox{t: t, home: t.TempDir()}
	t.Setenv("HOME", s.home)
	t.Setenv("PATH", t.TempDir())
	return s
}

func newSpanishSandbox(t *testing.T) sandbox {
	t.Helper()
	s := newSandbox(t)
	s.write(s.paths().config, `{"claude":[{"name":"principal"}],"language":"es"}`)
	return s
}

func (s sandbox) paths() paths { return resolvePaths(s.home, func(string) string { return "" }) }

func (s sandbox) run(args ...string) result {
	s.t.Helper()
	var out, errs bytes.Buffer
	code := Run(context.Background(), args, Env{
		Home: s.home, Getenv: func(string) string { return "" }, Out: &out, Err: &errs, Now: time.Now,
	})
	return result{code, out.String(), errs.String()}
}

func (s sandbox) write(path, text string) {
	s.t.Helper()
	full := path
	if !filepath.IsAbs(full) {
		full = filepath.Join(s.home, path)
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func TestMisuseIsExplained(t *testing.T) {
	cases := map[string][]string{
		"comando no reconocido":                  {"nope"},
		"usage account add NAME":                 {"account", "add"},
		"usage models ...":                       {"--json", "models"},
		"uso: usage help":                        {"help", "extra"},
		"--days debe estar entre":                {"models", "--days", "0"},
		`opción no válida para "usage"`:          {"--days", "3"},
		`opción no válida para "usage models"`:   {"models", "--fresh"},
		`opción no válida para "usage projects"`: {"projects", "--details"},
		"admite: --json, --days N":               {"models", "--nope"},
		"no admite opciones":                     {"account", "list", "--json"},
	}
	s := newSpanishSandbox(t)
	for want, args := range cases {
		if r := s.run(args...); r.code != exitMisuse || !strings.Contains(r.errs, want) || !strings.Contains(r.errs, "usage help") {
			t.Errorf("%v = %+v, want %q", args, r, want)
		}
	}
}

func TestHelpListsEveryCommandAndFlag(t *testing.T) {
	s := newSpanishSandbox(t)
	for _, args := range [][]string{{"help"}, {"--help"}, {"models", "-h"}} {
		r := s.run(args...)
		if r.code != exitOK {
			t.Fatalf("%v = %+v", args, r)
		}
		for _, c := range commands() {
			if !strings.Contains(r.out, c.usage()+" ") || !strings.Contains(r.out, c.summary) {
				t.Errorf("help misses %q", c.usage())
			}
		}
		for _, f := range flagHelp {
			if !strings.Contains(r.out, f.label) {
				t.Errorf("help misses %q", f.label)
			}
		}
	}
}

func TestLimitsFailWhenNoSourceAnswers(t *testing.T) {
	s := newSpanishSandbox(t)
	if r := s.run(); r.code != exitFailure || !strings.Contains(r.out, "CODEX") || r.errs != "" {
		t.Fatalf("result = %+v", r)
	}
}

func TestEveryReportSpeaksJSON(t *testing.T) {
	s := newSpanishSandbox(t)
	for _, args := range [][]string{{"--json"}, {"models", "--json"}, {"projects", "--json"}, {"trend", "--json"}, {"doctor", "--json"}} {
		var got struct {
			Version int `json:"version"`
		}
		r := s.run(args...)
		if err := json.Unmarshal([]byte(r.out), &got); err != nil || got.Version != 2 {
			t.Errorf("%v = %+v (%v)", args, r, err)
		}
	}
}

func TestHistoryCommandsWorkWithoutData(t *testing.T) {
	s := newSpanishSandbox(t)
	for _, name := range []string{"models", "projects", "trend"} {
		if r := s.run(name, "--days", "3"); r.code != exitOK || r.errs != "" {
			t.Errorf("%s = %+v", name, r)
		}
	}
}

func TestDoctorReportsMissingTools(t *testing.T) {
	s := newSpanishSandbox(t)
	if r := s.run("doctor"); r.code != exitFailure || strings.Count(r.out, "no está instalado") < 4 {
		t.Fatalf("result = %+v", r)
	}
}

func TestAccountsCanBeAddedAndListed(t *testing.T) {
	s := newSpanishSandbox(t)
	r := s.run("account", "add", "trabajo")
	if r.code != exitOK || !strings.Contains(r.out, "CLAUDE_CONFIG_DIR") || !strings.Contains(r.out, "/login") {
		t.Fatalf("add = %+v", r)
	}
	info, err := os.Stat(filepath.Join(s.home, ".claude-trabajo"))
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o700) {
		t.Fatalf("folder = %v %v", info, err)
	}
	if r := s.run("account", "list"); r.code != exitOK || strings.Count(r.out, "sin sesión") != 2 {
		t.Fatalf("list = %+v", r)
	}
	if r := s.run("account", "add", "trabajo"); r.code != exitFailure || !strings.Contains(r.errs, "ya existe") {
		t.Fatalf("repeated = %+v", r)
	}
}

func TestInvalidConfigurationStopsEverythingButHelp(t *testing.T) {
	s := newSpanishSandbox(t)
	s.write(s.paths().config, `{"claude":[]}`)
	if r := s.run(); r.code != exitFailure || !strings.Contains(r.errs, "invalid configuration") {
		t.Fatalf("result = %+v", r)
	}
	if r := s.run("help"); r.code != exitOK {
		t.Fatalf("help = %+v", r)
	}
}

func TestUnreadableStoreIsAWarning(t *testing.T) {
	s := newSpanishSandbox(t)
	if err := os.MkdirAll(s.paths().readings, 0o700); err != nil {
		t.Fatal(err)
	}
	if r := s.run(); !strings.Contains(r.errs, "aviso") || !strings.Contains(r.out, "TUS SUSCRIPCIONES") {
		t.Fatalf("result = %+v", r)
	}
}

func TestPathsFollowTheEnvironment(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX absolute path fixtures; native paths covered in paths_test.go")
	}
	env := map[string]string{"XDG_CONFIG_HOME": "/c", "XDG_DATA_HOME": "relative", "CODEX_HOME": "/x"}
	p := resolvePathsForOS("/home/u", func(k string) string { return env[k] }, "linux")
	if p.config != "/c/usage/config.json" || p.readings != "/home/u/.local/share/usage/readings.jsonl" || p.codex != "/x" {
		t.Fatalf("paths = %+v", p)
	}
}

func TestTrendStopsWhenCancelled(t *testing.T) {
	s := newSpanishSandbox(t)
	s.write(".codex/sessions/r.jsonl", "{}")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, name := range []string{"trend", "models", "projects"} {
		var out, errs bytes.Buffer
		code := Run(ctx, []string{name}, Env{Home: s.home, Getenv: func(string) string { return "" }, Out: &out, Err: &errs, Now: time.Now})
		if code != exitInterrupted || out.Len() > 0 {
			t.Errorf("%s: code = %d out = %q", name, code, out.String())
		}
	}
}

func TestTrendReportsUnreadableLogs(t *testing.T) {
	s := newSpanishSandbox(t)
	s.write(".codex/sessions/r.jsonl", "{}")
	if err := os.Symlink("/nonexistent", filepath.Join(s.home, ".codex/sessions/broken.jsonl")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink privilege unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if r := s.run("trend"); r.code != exitOK || !strings.Contains(r.errs, "1 archivos ilegibles") {
		t.Fatalf("result = %+v", r)
	}
}
