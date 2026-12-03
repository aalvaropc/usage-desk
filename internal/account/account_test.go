package account

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIdentityHidesAccountBehindHash(t *testing.T) {
	home := t.TempDir()
	raw := `{"oauthAccount":{"accountUuid":"u-1","organizationUuid":"o-1","emailAddress":"x@y.z","organizationType":"claude_max"}}`
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	id, ok := Account{Name: MainName}.Identify(home)
	if !ok || id.Org != "o-1" || id.Plan != "Max" || len(id.ID) != 8 || id.ID == "u-1" {
		t.Fatalf("identity = %+v ok = %v", id, ok)
	}
	if _, ok := (Account{Dir: filepath.Join(home, "no")}).Identify(home); ok {
		t.Error("a missing folder has no identity")
	}
}

func TestCommandCanBePastedInAShell(t *testing.T) {
	cases := map[string]string{
		"":             "claude",
		"/home/u/.c-x": "CLAUDE_CONFIG_DIR=/home/u/.c-x claude",
		"/home/a b/.c": "CLAUDE_CONFIG_DIR='/home/a b/.c' claude",
		"/home/o'k/.c": `CLAUDE_CONFIG_DIR='/home/o'\''k/.c' claude`,
	}
	for dir, want := range cases {
		if got := (Account{Dir: dir}).commandForOS("linux"); got != want {
			t.Errorf("Command(%q) = %q, want %q", dir, got, want)
		}
	}
}

func TestWindowsAccountInstructionsUsePowerShellQuoting(t *testing.T) {
	a := Account{Dir: `C:\Users\O'Brien\Claude account`}
	if got := a.commandForOS("windows"); got != `& { $usagePreviousClaudeConfig = $env:CLAUDE_CONFIG_DIR; try { $env:CLAUDE_CONFIG_DIR='C:\Users\O''Brien\Claude account'; claude } finally { $env:CLAUDE_CONFIG_DIR = $usagePreviousClaudeConfig } }` {
		t.Fatal(got)
	}
}
