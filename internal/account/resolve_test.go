package account

import (
	"os"
	"path/filepath"
	"testing"
)

func login(t *testing.T, dir, user, org string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	raw := `{"oauthAccount":{"accountUuid":"` + user + `","organizationUuid":"` + org + `"}}`
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveTellsOrganizationsApartAndFindsDuplicates(t *testing.T) {
	home := t.TempDir()
	team, copied, pending := filepath.Join(home, "team"), filepath.Join(home, "copied"), filepath.Join(home, "pending")
	login(t, home, "u-1", "personal")
	login(t, team, "u-1", "team")
	login(t, copied, "u-1", "personal")
	got := Resolve([]Account{{Name: MainName}, {Name: "team", Dir: team}, {Name: "copied", Dir: copied}, {Name: "pending", Dir: pending}}, home)
	if got[0].SourceID == got[1].SourceID || got[0].DuplicateOf != "" || got[1].DuplicateOf != "" {
		t.Errorf("organizations are mixed: %+v", got[:2])
	}
	if got[2].DuplicateOf != MainName {
		t.Errorf("copied = %+v", got[2])
	}
	if got[3].SignedIn || got[3].SourceID != "claude:pending" {
		t.Errorf("pending = %+v", got[3])
	}
}
