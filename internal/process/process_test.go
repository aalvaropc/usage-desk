package process

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestEnvironDropsOnlyNamedVariables(t *testing.T) {
	t.Setenv("USAGE_DROP", "1")
	t.Setenv("USAGE_DROP_NOT", "1")
	env := Environ("USAGE_DROP")
	if slices.Contains(env, "USAGE_DROP=1") || !slices.Contains(env, "USAGE_DROP_NOT=1") {
		t.Fatalf("env = %v", env)
	}
}

func TestFingerprintChangesWithTheBinary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	name := "tool"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	prints := map[string]bool{}
	for _, body := range []string{"#!/bin/sh\n", "#!/bin/sh\nexit 0\n"} {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		exe, err := Locate(name)
		if err != nil {
			t.Fatal(err)
		}
		prints[exe.Fingerprint] = true
	}
	if len(prints) != 2 {
		t.Fatalf("fingerprints = %v", prints)
	}
	if _, err := Locate("missing"); err == nil {
		t.Error("a missing tool must fail")
	}
}
