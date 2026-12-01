package history

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const home = "/home/u"

var since = time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, r Reader) Activity {
	t.Helper()
	a, err := r.Read(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
