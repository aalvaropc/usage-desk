package collect

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/aalvaropc/usage-desk/internal/atomicfile"
	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	cacheVersion = 2
	cacheName    = "cache.json"
	reuseFor     = time.Minute
	staleFor     = 24 * time.Hour
)

type Cache struct {
	path string
}

type entry struct {
	At       time.Time      `json:"at,omitzero"`
	Identity string         `json:"identity,omitempty"`
	Sources  []quota.Source `json:"sources,omitempty"`
	Blocked  string         `json:"blocked,omitempty"`
	PausedTo time.Time      `json:"paused_to,omitzero"`
}

type cacheFile struct {
	Version int              `json:"version"`
	Entries map[string]entry `json:"entries"`
}

func NewCache(dir string) Cache {
	return Cache{path: filepath.Join(dir, cacheName)}
}

func (c Cache) load() map[string]entry {
	var file cacheFile
	raw, err := os.ReadFile(c.path)
	if err != nil || json.Unmarshal(raw, &file) != nil || file.Version != cacheVersion {
		return nil
	}
	return file.Entries
}

func (c Cache) save(entries map[string]entry) error {
	raw, err := json.Marshal(cacheFile{Version: cacheVersion, Entries: entries})
	if err != nil {
		return i18n.Errorf("codificar caché: %w", err)
	}
	return atomicfile.Write(c.path, raw)
}

func (e entry) ownedBy(identity string) entry {
	if e.Identity == identity {
		return e
	}
	return e.emptied(identity)
}

func (e entry) emptied(identity string) entry {
	return entry{Identity: identity, Blocked: e.Blocked, PausedTo: e.PausedTo}
}

func (e entry) unblocked() entry {
	e.Blocked, e.PausedTo = "", time.Time{}
	return e
}

func (e entry) reusable(now time.Time) bool {
	return len(e.Sources) > 0 && e.youngerThan(reuseFor, now)
}

func (e entry) stale(cause error, now time.Time) []quota.Source {
	if !e.youngerThan(staleFor, now) {
		return nil
	}
	var out []quota.Source
	for _, s := range e.Sources {
		var alive []quota.Window
		for _, w := range s.Windows {
			if !w.Expired(now) {
				alive = append(alive, w)
			}
		}
		if len(alive) == 0 {
			continue
		}
		s.Windows, s.Stale, s.Message = alive, true, cause.Error()
		s.MessageES = i18n.Message(cause, i18n.Spanish)
		out = append(out, s)
	}
	return out
}

func (e entry) youngerThan(limit time.Duration, now time.Time) bool {
	age := now.Sub(e.At)
	return age >= 0 && age < limit
}
