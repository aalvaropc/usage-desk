package readings

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/aalvaropc/usage-desk/internal/atomicfile"
	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/jsonl"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	repeatAfter   = 10 * time.Minute
	keepEvery     = 8 * 24 * time.Hour
	keepDaily     = 370 * 24 * time.Hour
	compactAbove  = 1 << 20
	directoryMode = 0o700
	fileMode      = 0o600
	dayLayout     = "2006-01-02"
)

type Reading struct {
	Time   time.Time `json:"t"`
	Source string    `json:"source"`
	Name   string    `json:"name,omitempty"`
	Key    string    `json:"key"`
	Used   float64   `json:"used"`
	Resets time.Time `json:"resets,omitzero"`
}

type Series struct {
	Source string
	Key    string
}

func (r Reading) Series() Series {
	return Series{Source: r.Source, Key: r.Key}
}

type Store struct {
	path string
}

func NewStore(path string) Store {
	return Store{path: path}
}

func (s Store) Load() ([]Reading, error) {
	var out []Reading
	err := jsonl.Each(s.path, func(line []byte) {
		var r Reading
		if json.Unmarshal(line, &r) == nil {
			out = append(out, r)
		}
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, i18n.Errorf("cargar lecturas: %w", err)
	}
	return out, nil
}

func (s Store) Append(sources []quota.Source, now time.Time) error {
	previous, err := s.Load()
	if err != nil {
		return err
	}
	fresh := unseen(previous, sources, now)
	if len(fresh) == 0 {
		return nil
	}
	if info, err := os.Stat(s.path); err == nil && info.Size() > compactAbove {
		return s.rewrite(compact(append(previous, fresh...), now))
	}
	return s.add(fresh)
}

func (s Store) add(fresh []Reading) (err error) {
	lines, err := encode(fresh)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), directoryMode); err != nil {
		return i18n.Errorf("crear carpeta de lecturas: %w", err)
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_RDWR, fileMode)
	if err != nil {
		return i18n.Errorf("abrir lecturas: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if !endsInNewline(f) {
		lines = append([]byte{'\n'}, lines...)
	}
	if _, err := f.Write(lines); err != nil {
		return i18n.Errorf("guardar lecturas: %w", err)
	}
	return nil
}

func (s Store) rewrite(all []Reading) error {
	lines, err := encode(all)
	if err != nil {
		return err
	}
	return atomicfile.Write(s.path, lines)
}

func unseen(previous []Reading, sources []quota.Source, now time.Time) []Reading {
	last := map[Series]Reading{}
	for _, r := range previous {
		last[r.Series()] = r
	}
	var out []Reading
	for _, s := range sources {
		if !s.Live() {
			continue
		}
		for _, w := range s.Windows {
			observedAt := s.FetchedAt
			if observedAt.IsZero() {
				observedAt = now
			}
			r := Reading{Time: observedAt.UTC(), Source: s.ID, Name: s.Name, Key: w.Key(), Used: w.Used, Resets: w.ResetsAt}
			p, seen := last[r.Series()]
			if seen && (!r.Time.After(p.Time) || (p.Used == r.Used && p.Resets.Equal(r.Resets) && r.Time.Sub(p.Time) < repeatAfter)) {
				continue
			}
			out = append(out, r)
		}
	}
	return out
}

func compact(all []Reading, now time.Time) []Reading {
	type slot struct {
		series Series
		day    string
	}
	lastOfDay := map[slot]int{}
	at := func(r Reading) slot { return slot{r.Series(), r.Time.In(now.Location()).Format(dayLayout)} }
	for i, r := range all {
		lastOfDay[at(r)] = i
	}
	var out []Reading
	for i, r := range all {
		age := now.Sub(r.Time)
		if age < keepEvery || (age < keepDaily && lastOfDay[at(r)] == i) {
			out = append(out, r)
		}
	}
	return out
}

func encode(all []Reading) ([]byte, error) {
	var out []byte
	for _, r := range all {
		line, err := json.Marshal(r)
		if err != nil {
			return nil, i18n.Errorf("codificar lectura: %w", err)
		}
		out = append(append(out, line...), '\n')
	}
	return out, nil
}

func endsInNewline(f *os.File) bool {
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return true
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, info.Size()-1); err != nil && !errors.Is(err, io.EOF) {
		return true
	}
	return last[0] == '\n'
}
