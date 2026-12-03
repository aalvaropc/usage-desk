package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/aalvaropc/usage-desk/internal/account"
	"github.com/aalvaropc/usage-desk/internal/atomicfile"
	"github.com/aalvaropc/usage-desk/internal/i18n"
)

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,30}$`)

type Config struct {
	Claude   []account.Account `json:"claude"`
	Language i18n.Language     `json:"language"`
}

func Default() Config {
	return Config{Claude: []account.Account{{Name: account.MainName}}, Language: i18n.English}
}

func Load(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, i18n.Errorf("leer configuración: %w", err)
	}
	var c Config
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, i18n.Errorf("%s: %w", path, err)
	}
	if c.Language == "" {
		c.Language = i18n.English
	}
	if err := c.Validate(); err != nil {
		return Config{}, i18n.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func (c Config) Save(path string) error {
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return i18n.Errorf("codificar configuración: %w", err)
	}
	return atomicfile.Write(path, append(raw, '\n'))
}

func (c Config) Validate() error {
	if c.Language != "" && !c.Language.Valid() {
		return i18n.Errorf("idioma no válido %q: usa en o es", c.Language)
	}
	if len(c.Claude) == 0 {
		return i18n.Errorf("debe haber al menos una cuenta de Claude")
	}
	names, dirs := map[string]bool{}, map[string]bool{}
	for _, a := range c.Claude {
		switch {
		case !validName.MatchString(a.Name):
			return i18n.Errorf("nombre no válido %q: usa minúsculas, números, guion y guion bajo", a.Name)
		case names[a.Name]:
			return i18n.Errorf("ya existe la cuenta %q", a.Name)
		case a.Dir != "" && !filepath.IsAbs(a.Dir):
			return i18n.Errorf("config_dir de %q debe ser una ruta absoluta", a.Name)
		case dirs[a.Dir]:
			return i18n.Errorf("la cuenta %q repite la carpeta de otra", a.Name)
		}
		names[a.Name], dirs[a.Dir] = true, true
	}
	return nil
}

func (c Config) WithAccount(name, home string) (Config, account.Account, error) {
	added := account.Account{Name: name, Dir: filepath.Join(home, ".claude-"+name)}
	next := c
	next.Claude = append(append([]account.Account(nil), c.Claude...), added)
	if err := next.Validate(); err != nil {
		return Config{}, account.Account{}, err
	}
	return next, added, nil
}
