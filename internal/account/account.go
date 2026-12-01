package account

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	MainName     = "principal"
	configFile   = ".claude.json"
	folderEnv    = "CLAUDE_CONFIG_DIR"
	planPrefix   = "claude_"
	hashedLength = 8
)

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_./~@%+=:,-]+$`)

type Account struct {
	Name string `json:"name"`
	Dir  string `json:"config_dir,omitempty"`
}

type Identity struct {
	ID   string
	Org  string
	Plan string
}

func (a Account) Root(home string) string {
	if a.Dir == "" {
		return filepath.Join(home, ".claude")
	}
	return a.Dir
}

func (a Account) Title() string {
	return "Claude " + a.Name
}

func (a Account) Command() string {
	if a.Dir == "" {
		return "claude"
	}
	return folderEnv + "=" + shellQuote(a.Dir) + " claude"
}

func (a Account) Environ() []string {
	if a.Dir == "" {
		return nil
	}
	return []string{folderEnv + "=" + a.Dir}
}

func (a Account) Identify(home string) (Identity, bool) {
	path := filepath.Join(home, configFile)
	if a.Dir != "" {
		path = filepath.Join(a.Dir, configFile)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Identity{}, false
	}
	var file struct {
		Account struct {
			ID   string `json:"accountUuid"`
			Org  string `json:"organizationUuid"`
			Type string `json:"organizationType"`
		} `json:"oauthAccount"`
	}
	if json.Unmarshal(raw, &file) != nil || file.Account.ID == "" {
		return Identity{}, false
	}
	return Identity{
		ID:   Hash(file.Account.ID + "|" + file.Account.Org),
		Org:  file.Account.Org,
		Plan: quota.PlanName(strings.TrimPrefix(file.Account.Type, planPrefix)),
	}, true
}

func Hash(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])[:hashedLength]
}

func shellQuote(text string) string {
	if shellSafe.MatchString(text) {
		return text
	}
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}
