package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestLanguageDefaultsToEnglish(t *testing.T) {
	s := newSandbox(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"help"}, "remaining quota"},
		{nil, "YOUR SUBSCRIPTIONS"},
		{[]string{"models"}, "No activity"},
		{[]string{"projects"}, "PROJECTS"},
		{[]string{"trend"}, "WEEKLY TREND"},
		{[]string{"doctor"}, "not installed"},
	} {
		if r := s.run(tc.args...); !strings.Contains(r.out, tc.want) {
			t.Errorf("%v: missing %q in %+v", tc.args, tc.want, r)
		}
	}
	if r := s.run("nope"); !strings.Contains(r.errs, "unknown command") {
		t.Fatalf("misuse = %+v", r)
	}
}

func TestLanguagePersistsAndSurvivesAddingAccounts(t *testing.T) {
	s := newSandbox(t)
	if r := s.run("config", "language", "es"); r.code != exitOK || !strings.Contains(r.out, "español") {
		t.Fatalf("set = %+v", r)
	}
	if r := s.run("help"); !strings.Contains(r.out, "cuánto te queda") {
		t.Fatalf("help = %+v", r)
	}
	if r := s.run("nope"); !strings.Contains(r.errs, "comando no reconocido") {
		t.Fatalf("misuse = %+v", r)
	}
	if r := s.run("account", "add", "work"); r.code != exitOK {
		t.Fatalf("add = %+v", r)
	}
	if r := s.run(); !strings.Contains(r.out, "TUS SUSCRIPCIONES") {
		t.Fatalf("limits = %+v", r)
	}
	raw, err := os.ReadFile(s.paths().config)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Language string            `json:"language"`
		Claude   []json.RawMessage `json:"claude"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || got.Language != "es" || len(got.Claude) != 2 {
		t.Fatalf("saved = %s (%v)", raw, err)
	}
	if r := s.run("config", "language", "en"); r.code != exitOK || !strings.Contains(r.out, "English") {
		t.Fatalf("set English = %+v", r)
	}
	if r := s.run("help"); !strings.Contains(r.out, "remaining quota") {
		t.Fatalf("English help = %+v", r)
	}
}

func TestInvalidLanguageDoesNotOverwriteConfiguration(t *testing.T) {
	s := newSandbox(t)
	s.write(s.paths().config, `{"claude":[{"name":"principal"}],"language":"es"}`)
	if r := s.run("config", "language", "fr"); r.code != exitMisuse || !strings.Contains(r.errs, "en") || !strings.Contains(r.errs, "es") {
		t.Fatalf("invalid = %+v", r)
	}
	if r := s.run("help"); !strings.Contains(r.out, "cuánto te queda") {
		t.Fatalf("preserved = %+v", r)
	}
}
