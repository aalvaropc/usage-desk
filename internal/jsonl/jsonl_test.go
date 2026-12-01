package jsonl

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEachVisitsLongLinesAndUnfinishedLastLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.jsonl")
	long := strings.Repeat("x", 3<<20)
	if err := os.WriteFile(path, []byte(long+"\nlast"), 0o600); err != nil {
		t.Fatal(err)
	}
	var sizes []int
	if err := Each(path, func(line []byte) { sizes = append(sizes, len(line)) }); err != nil {
		t.Fatal(err)
	}
	if len(sizes) != 2 || sizes[0] != len(long)+1 || sizes[1] != 4 {
		t.Fatalf("sizes = %v", sizes)
	}
}

func TestEachReportsMissingFile(t *testing.T) {
	if err := Each(filepath.Join(t.TempDir(), "no"), func([]byte) {}); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v", err)
	}
}
