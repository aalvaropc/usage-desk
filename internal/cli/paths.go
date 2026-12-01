package cli

import "path/filepath"

const appFolder = "usage"

type paths struct {
	config      string
	readings    string
	cache       string
	codex       string
	antigravity string
}

func resolvePaths(home string, getenv func(string) string) paths {
	base := func(env string, fallback ...string) string {
		if dir := getenv(env); filepath.IsAbs(dir) {
			return dir
		}
		return filepath.Join(append([]string{home}, fallback...)...)
	}
	return paths{
		config:      filepath.Join(base("XDG_CONFIG_HOME", ".config"), appFolder, "config.json"),
		readings:    filepath.Join(base("XDG_DATA_HOME", ".local", "share"), appFolder, "readings.jsonl"),
		cache:       filepath.Join(base("XDG_CACHE_HOME", ".cache"), appFolder),
		codex:       base("CODEX_HOME", ".codex"),
		antigravity: filepath.Join(home, ".gemini", "antigravity-cli"),
	}
}
