package history

import (
	"path/filepath"
	"testing"
)

func owner(org string) string {
	return `{"type":"session-owner","accountUuid":"acc-` + org + `","organizationUuid":"org-` + org + `"}`
}

func credentialAt(ts, org string) string {
	return `{"type":"attachment","timestamp":"` + ts + `","sessionId":"s1","attachment":{"type":"credential_org","organizationUuid":"org-` + org + `"}}`
}

func reply(ts, id, model, output string) string {
	return `{"type":"assistant","timestamp":"` + ts + `","sessionId":"s1","cwd":"/home/u/github/app/sub","requestId":"r-` + id + `","message":{"id":"` + id + `","model":"` + model + `","usage":{"input_tokens":1,"output_tokens":` + output + `,"cache_read_input_tokens":90,"cache_creation_input_tokens":9}}}`
}

func claudeAt(root string) Claude {
	return Claude{Accounts: []ClaudeAccount{{Root: root, Org: "org-a", ID: "A"}, {Root: root + "-b", Org: "org-b", ID: "B"}}, Home: home}
}

func TestClaudeCredentialWinsOverSessionOwner(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "p", "s1.jsonl"),
		owner("a"), reply("2026-11-26T10:00:00Z", "m1", "claude-opus-5-5", "5"),
		credentialAt("2026-11-26T11:00:00Z", "b"), owner("a"), reply("2026-11-26T12:00:00Z", "m2", "claude-opus-5-5", "5"))
	got := read(t, claudeAt(root)).Events
	if len(got) != 2 || got[0].Account.ID != "A" || got[1].Account.ID != "B" {
		t.Fatalf("events = %+v", got)
	}
}

func TestClaudeSubagentInheritsAccountAtThatTime(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "p", "s1.jsonl"), owner("a"), credentialAt("2026-11-26T11:00:00Z", "b"))
	write(t, filepath.Join(root, "p", "s1", "subagents", "x.jsonl"),
		reply("2026-11-26T10:00:00Z", "m1", "claude-haiku-5-5", "5"), reply("2026-11-26T12:00:00Z", "m2", "claude-haiku-5-5", "5"))
	got := read(t, claudeAt(root)).Events
	if len(got) != 2 || got[0].Account.ID != "A" || got[1].Account.ID != "B" || !got[0].Subagent {
		t.Fatalf("events = %+v", got)
	}
}

func TestClaudeSubagentOwnCredentialWins(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "p", "s1.jsonl"), owner("a"))
	write(t, filepath.Join(root, "p", "s1", "subagents", "x.jsonl"), credentialAt("2026-11-26T09:00:00Z", "b"), reply("2026-11-26T10:00:00Z", "m1", "claude-haiku-5-5", "5"))
	if got := read(t, claudeAt(root)).Events; len(got) != 1 || got[0].Account.ID != "B" {
		t.Fatalf("events = %+v", got)
	}
}

func TestClaudeUnknownOrganizationIsNeverExposed(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "p", "s1.jsonl"), owner("secret"), reply("2026-11-26T10:00:00Z", "m1", "claude-opus-5-5", "5"))
	got := read(t, claudeAt(root)).Events
	if len(got) != 1 || !got[0].Account.Foreign || got[0].Account.ID == "org-secret" || len(got[0].Account.ID) != 8 {
		t.Fatalf("events = %+v", got)
	}
}

func TestClaudeDeduplicatesAndSkipsSyntheticOldAndBroken(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "p", "s1.jsonl"),
		reply("2026-11-20T10:00:00Z", "old", "claude-opus-5-5", "5"),
		reply("2026-11-26T10:00:00Z", "m1", "claude-opus-5-5", "5"),
		reply("2026-11-26T10:00:01Z", "m1", "claude-opus-5-5", "40"),
		reply("2026-11-26T10:00:02Z", "m2", "<synthetic>", "5"), `{"broken "usage"`)
	got := read(t, claudeAt(root)).Events
	if len(got) != 1 || got[0].Output != 40 || got[0].CacheRead != 90 || got[0].Account != (AccountRef{}) {
		t.Fatalf("events = %+v", got)
	}
}

func TestClaudeRepliesWithoutIdentifierAreNotMerged(t *testing.T) {
	root := t.TempDir()
	line := `{"type":"assistant","timestamp":"2026-11-26T10:00:00Z","message":{"model":"m","usage":{"output_tokens":5}}}`
	write(t, filepath.Join(root, "p", "s1.jsonl"), line, line)
	if got := read(t, claudeAt(root)).Events; len(got) != 2 {
		t.Fatalf("events = %d, want 2", len(got))
	}
}

func TestClaudeFolderNamedSubagentsIsNotASubagent(t *testing.T) {
	root := filepath.Join(t.TempDir(), "subagents", "x")
	write(t, filepath.Join(root, "p", "s1.jsonl"), reply("2026-11-26T10:00:00Z", "m1", "m", "5"))
	if got := read(t, claudeAt(root)).Events; len(got) != 1 || got[0].Subagent {
		t.Fatalf("events = %+v", got)
	}
}

func TestClaudeSharedOrganizationIsSplitByFolder(t *testing.T) {
	home := t.TempDir()
	first, second, other := filepath.Join(home, "a"), filepath.Join(home, "b"), filepath.Join(home, "c")
	for i, root := range []string{first, second, other} {
		id := string(rune('x' + i))
		write(t, filepath.Join(root, "p", id+".jsonl"), owner("a"), reply("2026-11-26T10:00:0"+string(rune('0'+i))+"Z", id, "m", "5"))
	}
	reader := Claude{Accounts: []ClaudeAccount{{Root: first, Org: "org-a", ID: "A"}, {Root: second, Org: "org-a", ID: "B"}, {Root: other}}}
	got := read(t, reader).Events
	if len(got) != 3 || got[0].Account.ID != "A" || got[1].Account.ID != "B" || got[2].Account != (AccountRef{}) {
		t.Fatalf("events = %+v", got)
	}
}
