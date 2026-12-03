package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoragePathsFollowEachOperatingSystem(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct {
		platform, config, data, cache string
	}{
		{"linux", ".config", ".local/share", ".cache"},
		{"darwin", "Library/Application Support", "Library/Application Support", "Library/Caches"},
		{"windows", "AppData/Roaming", "AppData/Local", "AppData/Local"},
	} {
		t.Run(tc.platform, func(t *testing.T) {
			p := resolvePathsForOS(home, func(string) string { return "" }, tc.platform)
			if p.config != filepath.Join(home, tc.config, "usage", "config.json") ||
				p.readings != filepath.Join(home, tc.data, "usage", "readings.jsonl") ||
				p.cache != filepath.Join(home, tc.cache, "usage") {
				t.Fatalf("paths = %+v", p)
			}
		})
	}
}

func TestPlatformUpgradeKeepsExistingUsageFiles(t *testing.T) {
	home := t.TempDir()
	legacy := resolvePathsForOS(home, func(string) string { return "" }, "linux")
	for _, path := range []string{legacy.config, legacy.readings, filepath.Join(legacy.cache, "cache.json")} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, platform := range []string{"darwin", "windows"} {
		got := resolvePathsForOS(home, func(string) string { return "" }, platform)
		if got.config != legacy.config || got.readings != legacy.readings || got.cache != legacy.cache {
			t.Fatalf("%s: %+v", platform, got)
		}
	}
}

func TestStoragePathsRespectOverrides(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{
		"APPDATA": filepath.Join(home, "roaming"), "LOCALAPPDATA": filepath.Join(home, "local"),
		"CODEX_HOME": filepath.Join(home, "codex"), "USAGE_ANTIGRAVITY_HOME": filepath.Join(home, "agy"),
	}
	p := resolvePathsForOS(home, func(key string) string { return env[key] }, "windows")
	if p.config != filepath.Join(home, "roaming/usage/config.json") || p.cache != filepath.Join(home, "local/usage") || p.codex != env["CODEX_HOME"] || p.antigravity != env["USAGE_ANTIGRAVITY_HOME"] {
		t.Fatalf("paths = %+v", p)
	}
	env["XDG_CONFIG_HOME"] = filepath.Join(home, "custom")
	env["XDG_DATA_HOME"] = "relative"
	p = resolvePathsForOS(home, func(key string) string { return env[key] }, "darwin")
	if p.config != filepath.Join(home, "custom/usage/config.json") || p.readings != filepath.Join(home, "Library/Application Support/usage/readings.jsonl") {
		t.Fatalf("paths = %+v", p)
	}
}
