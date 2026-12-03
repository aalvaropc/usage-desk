package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/aalvaropc/usage-desk/internal/account"
)

func TestLoadDefaultsToMainClaudeAccount(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "config.json"))
	if err != nil || len(c.Claude) != 1 || c.Claude[0] != (account.Account{Name: account.MainName}) {
		t.Fatalf("config = %+v err = %v", c, err)
	}
}

func TestAddedAccountSurvivesSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cfg", "config.json")
	home := t.TempDir()
	next, added, err := Default().WithAccount("trabajo", home)
	if err != nil || added.Dir != filepath.Join(home, ".claude-trabajo") {
		t.Fatalf("added = %+v err = %v", added, err)
	}
	if err := next.Save(path); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil || len(again.Claude) != 2 || again.Claude[1] != added {
		t.Fatalf("config = %+v err = %v", again, err)
	}
}

func TestAddingAnAccountDoesNotChangeTheOriginal(t *testing.T) {
	c := Default()
	if _, _, err := c.WithAccount("trabajo", t.TempDir()); err != nil || len(c.Claude) != 1 {
		t.Fatalf("config = %+v err = %v", c, err)
	}
}

func TestAddRejectsBadOrRepeatedNames(t *testing.T) {
	for _, name := range []string{"", "../x", "con espacio", account.MainName} {
		if _, _, err := Default().WithAccount(name, "/home/u"); err == nil {
			t.Errorf("%q must be rejected", name)
		}
	}
}

func TestLoadRejectsInvalidFiles(t *testing.T) {
	for _, raw := range []string{
		`{`,
		`{}`,
		`{"claude":[]}`,
		`{"claude":[{"name":"a"}],"claud":1}`,
		`{"claude":[{"name":"a b"}]}`,
		`{"claude":[{"name":"a"},{"name":"a","config_dir":"/x"}]}`,
		`{"claude":[{"name":"a","config_dir":"relative"}]}`,
		`{"claude":[{"name":"a","config_dir":"/x"},{"name":"b","config_dir":"/x"}]}`,
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if c, err := Load(path); err == nil {
			t.Errorf("%s accepted as %+v", raw, c)
		}
	}
}
