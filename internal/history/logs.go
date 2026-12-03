package history

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
)

type logFile struct {
	path string
	root string
	mod  time.Time
}

func (f logFile) relative() string {
	rel, err := filepath.Rel(f.root, f.path)
	if err != nil {
		return f.path
	}
	return filepath.ToSlash(rel)
}

func recentLogs(ctx context.Context, roots []string, since time.Time) ([]logFile, error) {
	var files []logFile
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return tolerate(err)
			}
			if d.IsDir() || filepath.Ext(path) != ".jsonl" {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return tolerate(err)
			}
			if !info.ModTime().Before(since) {
				files = append(files, logFile{path: path, root: root, mod: info.ModTime()})
			}
			return nil
		})
		if err != nil {
			return nil, i18n.Errorf("recorrer registros: %w", err)
		}
	}
	slices.SortFunc(files, func(a, b logFile) int {
		if c := a.mod.Compare(b.mod); c != 0 {
			return c
		}
		return strings.Compare(a.path, b.path)
	})
	return files, nil
}

func tolerate(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil
	}
	return err
}

func readAll[T any](ctx context.Context, files []logFile, read func(logFile) T) ([]T, error) {
	out := make([]T, len(files))
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	var wg sync.WaitGroup
	for i, f := range files {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			out[i] = read(f)
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, i18n.Errorf("lectura cancelada: %w", err)
	}
	return out, nil
}

func containsAny(line []byte, marks [][]byte) bool {
	return slices.ContainsFunc(marks, func(m []byte) bool { return bytes.Contains(line, m) })
}
