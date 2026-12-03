package cli

import (
	"os"
	"path/filepath"
	"runtime"
)

const appFolder = "usage"

type paths struct {
	config      string
	readings    string
	cache       string
	codex       string
	antigravity string
}

func resolvePaths(home string, getenv func(string) string) paths {
	return resolvePathsForOS(home, getenv, runtime.GOOS)
}

func resolvePathsForOS(home string, getenv func(string) string, platform string) paths {
	base := func(env string, fallback ...string) string {
		if dir := getenv(env); filepath.IsAbs(dir) {
			return dir
		}
		return filepath.Join(append([]string{home}, fallback...)...)
	}
	configDir, dataDir, cacheDir := filepath.Join(home, ".config"), filepath.Join(home, ".local", "share"), filepath.Join(home, ".cache")
	switch platform {
	case "darwin":
		configDir = filepath.Join(home, "Library", "Application Support")
		dataDir, cacheDir = configDir, filepath.Join(home, "Library", "Caches")
	case "windows":
		configDir = base("APPDATA", "AppData", "Roaming")
		dataDir = base("LOCALAPPDATA", "AppData", "Local")
		cacheDir = dataDir
	}
	override := func(key, fallback string) string {
		if dir := getenv(key); filepath.IsAbs(dir) {
			return dir
		}
		return fallback
	}
	out := paths{
		config:      filepath.Join(override("XDG_CONFIG_HOME", configDir), appFolder, "config.json"),
		readings:    filepath.Join(override("XDG_DATA_HOME", dataDir), appFolder, "readings.jsonl"),
		cache:       filepath.Join(override("XDG_CACHE_HOME", cacheDir), appFolder),
		codex:       base("CODEX_HOME", ".codex"),
		antigravity: base("USAGE_ANTIGRAVITY_HOME", ".gemini", "antigravity-cli"),
	}
	// Retain files created by older versions on macOS and Windows. An explicit
	// XDG override or an existing native file always wins over the legacy path.
	if platform == "darwin" || platform == "windows" {
		if !filepath.IsAbs(getenv("XDG_CONFIG_HOME")) {
			out.config = existingFile(out.config, filepath.Join(home, ".config", appFolder, "config.json"))
		}
		if !filepath.IsAbs(getenv("XDG_DATA_HOME")) {
			out.readings = existingFile(out.readings, filepath.Join(home, ".local", "share", appFolder, "readings.jsonl"))
		}
		if !filepath.IsAbs(getenv("XDG_CACHE_HOME")) {
			out.cache = filepath.Dir(existingFile(filepath.Join(out.cache, "cache.json"), filepath.Join(home, ".cache", appFolder, "cache.json")))
		}
	}
	return out
}

func existingFile(current, legacy string) string {
	if _, err := os.Stat(current); os.IsNotExist(err) {
		if info, err := os.Stat(legacy); err == nil && !info.IsDir() {
			return legacy
		}
	}
	return current
}
