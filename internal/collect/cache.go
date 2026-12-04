package collect

import (
	"encoding/json"
	"io"
	"path/filepath"
	"time"

	"github.com/aalvaropc/usage-desk/internal/atomicfile"
	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	cacheVersion      = 2
	cacheName         = "cache.json"
	reuseFor          = time.Minute
	staleFor          = 24 * time.Hour
	retryFailureAfter = 30 * time.Second
)

type Cache struct {
	path string
}

type entry struct {
	Generation uint64         `json:"generation,omitempty"`
	At         time.Time      `json:"at,omitzero"`
	Identity   string         `json:"identity,omitempty"`
	Sources    []quota.Source `json:"sources,omitempty"`
	Blocked    string         `json:"blocked,omitempty"`
	PausedTo   time.Time      `json:"paused_to,omitzero"`
	Failure    *failure       `json:"failure,omitempty"`
}

type failure struct {
	At          time.Time    `json:"at"`
	Fingerprint string       `json:"fingerprint"`
	Status      quota.Status `json:"status"`
	Message     string       `json:"message"`
	MessageES   string       `json:"message_es"`
}

func (f *failure) Error() string { return f.Message }
func (f *failure) Localized(l i18n.Language) string {
	if l == i18n.Spanish {
		return f.MessageES
	}
	return f.Message
}

func (e entry) recentFailure(fingerprint string, now time.Time) bool {
	if e.Failure == nil || e.Failure.Fingerprint != fingerprint {
		return false
	}
	age := now.Sub(e.Failure.At)
	return age >= 0 && age < retryFailureAfter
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
	f, err := openCache(c.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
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
	return entry{Generation: e.Generation, Identity: identity, Blocked: e.Blocked, PausedTo: e.PausedTo}
}

func (e entry) unblocked() entry {
	e.Blocked, e.PausedTo = "", time.Time{}
	e.Failure = nil
	return e
}

func (e entry) reusable(now time.Time) bool {
	if len(e.Sources) == 0 || !e.youngerThan(reuseFor, now) {
		return false
	}
	for _, s := range e.Sources {
		for _, w := range s.Windows {
			if w.Expired(now) {
				return false
			}
		}
	}
	return true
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
		s.Credits = unexpiredCredits(s.Credits, now)
		out = append(out, s)
	}
	return out
}

func unexpiredCredits(credits []quota.Credit, now time.Time) []quota.Credit {
	var out []quota.Credit
	for _, credit := range credits {
		if credit.ExpiresAt.IsZero() || credit.ExpiresAt.After(now) {
			out = append(out, credit)
		}
	}
	return out
}

func (e entry) youngerThan(limit time.Duration, now time.Time) bool {
	age := now.Sub(e.At)
	return age >= 0 && age < limit
}
