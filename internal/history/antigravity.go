package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	_ "modernc.org/sqlite"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	generationBody  = 1
	generationSteps = 2
	bodyUsage       = 4
	bodyModel       = 19
	usageOutput     = 3
	usageThinking   = 9
	usageAnswer     = 10
	stepStamp       = 1
	stampSeconds    = 1
)

var errFormat = i18n.Errorf("formato no reconocido")

type Antigravity struct {
	Root string
	Home string
}

func (a Antigravity) Vendor() quota.Vendor {
	return quota.Antigravity
}

func (a Antigravity) Read(ctx context.Context, since time.Time) (Activity, error) {
	paths, err := filepath.Glob(filepath.Join(a.Root, "conversations", "*.db"))
	if err != nil {
		return Activity{}, i18n.Errorf("buscar conversaciones: %w", err)
	}
	folders := workspaces(ctx, filepath.Join(a.Root, "conversation_summaries.db"))
	var out Activity
	for _, path := range paths {
		if !modifiedSince(path, since) {
			continue
		}
		id := strings.TrimSuffix(filepath.Base(path), ".db")
		conversation, err := readConversation(ctx, path, since, projectName(folders[id], a.Home))
		if ctx.Err() != nil {
			return Activity{}, i18n.Errorf("lectura cancelada: %w", ctx.Err())
		}
		if err != nil {
			out.Unreadable++
			continue
		}
		out.merge(conversation)
	}
	out.sort()
	return out, nil
}

func modifiedSince(path string, since time.Time) bool {
	info, err := os.Stat(path)
	if err == nil && !info.ModTime().Before(since) {
		return true
	}
	pending, ok := pendingChanges(path)
	return ok && !pending.ModTime().Before(since)
}

func pendingChanges(path string) (fs.FileInfo, bool) {
	info, err := os.Stat(path + "-wal")
	return info, err == nil && info.Size() > 0
}

func openReadOnly(path string) (*sql.DB, error) {
	query := "mode=ro&_pragma=busy_timeout(2000)"
	if _, ok := pendingChanges(path); !ok {
		query += "&immutable=1"
	}
	u := url.URL{Scheme: "file", Opaque: (&url.URL{Path: path}).EscapedPath(), RawQuery: query}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, i18n.Errorf("abrir %s: %w", path, err)
	}
	return db, nil
}

func workspaces(ctx context.Context, path string) map[string]string {
	out := map[string]string{}
	if _, err := os.Stat(path); err != nil {
		return out
	}
	db, err := openReadOnly(path)
	if err != nil {
		return out
	}
	defer db.Close()
	_ = eachRow(ctx, db, "select conversation_id, workspace_uris from conversation_summaries", func(scan scanner) error {
		var id string
		var raw sql.NullString
		if err := scan(&id, &raw); err != nil {
			return err
		}
		if folder, ok := firstFolder(raw.String); ok {
			out[id] = folder
		}
		return nil
	})
	return out
}

func firstFolder(raw string) (string, bool) {
	var uris []string
	if json.Unmarshal([]byte(raw), &uris) != nil || len(uris) == 0 {
		return "", false
	}
	u, err := url.Parse(uris[0])
	if err != nil {
		return "", false
	}
	folder := u.Path
	// Windows file URIs have a slash before the drive letter.
	if len(folder) >= 3 && folder[0] == '/' && folder[2] == ':' {
		folder = folder[1:]
	}
	if u.Host != "" && u.Host != "localhost" {
		folder = "//" + u.Host + folder
	}
	return folder, true
}

func readConversation(ctx context.Context, path string, since time.Time, project string) (Activity, error) {
	db, err := openReadOnly(path)
	if err != nil {
		return Activity{}, err
	}
	defer db.Close()
	times, err := stepTimes(ctx, db)
	if err != nil {
		return Activity{}, err
	}
	var out Activity
	err = eachRow(ctx, db, "select data from gen_metadata order by idx", func(scan scanner) error {
		var data []byte
		if err := scan(&data); err != nil {
			return err
		}
		e, err := decodeGeneration(data, times)
		switch {
		case err != nil:
			out.Unidentified++
		case !e.Time.Before(since):
			e.Project = project
			out.Events = append(out.Events, e)
		}
		return nil
	})
	return out, err
}

func stepTimes(ctx context.Context, db *sql.DB) (map[uint64]time.Time, error) {
	out := map[uint64]time.Time{}
	err := eachRow(ctx, db, "select idx, metadata from steps", func(scan scanner) error {
		var idx uint64
		var data []byte
		if err := scan(&idx, &data); err != nil {
			return err
		}
		if at, ok := stepTime(data); ok {
			out[idx] = at
		}
		return nil
	})
	return out, err
}

func stepTime(data []byte) (time.Time, bool) {
	meta, err := decode(data)
	if err != nil {
		return time.Time{}, false
	}
	stamp, err := decode(meta.bytes(stepStamp))
	if err != nil {
		return time.Time{}, false
	}
	seconds, err := stamp.signed(stampSeconds)
	if err != nil || seconds == 0 {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0).UTC(), true
}

func decodeGeneration(data []byte, times map[uint64]time.Time) (Event, error) {
	top, err := decode(data)
	if err != nil {
		return Event{}, err
	}
	body, err := decode(top.bytes(generationBody))
	if err != nil {
		return Event{}, err
	}
	usage, err := decode(body.bytes(bodyUsage))
	if err != nil {
		return Event{}, err
	}
	steps, err := packed(top.bytes(generationSteps))
	if err != nil {
		return Event{}, err
	}
	output, err := usage.signed(usageOutput)
	if err != nil {
		return Event{}, err
	}
	model := string(body.bytes(bodyModel))
	at, dated := earliest(steps, times)
	if !dated || model == "" || usage.number(usageOutput) != usage.number(usageThinking)+usage.number(usageAnswer) {
		return Event{}, errFormat
	}
	return Event{Time: at, Vendor: quota.Antigravity, Model: model, Output: output}, nil
}

func earliest(steps []uint64, times map[uint64]time.Time) (time.Time, bool) {
	var out time.Time
	for _, s := range steps {
		if t, ok := times[s]; ok && (out.IsZero() || t.Before(out)) {
			out = t
		}
	}
	return out, !out.IsZero()
}

type scanner func(dest ...any) error

func eachRow(ctx context.Context, db *sql.DB, query string, visit func(scanner) error) error {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return i18n.Errorf("consultar: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := visit(rows.Scan); err != nil {
			return i18n.Errorf("leer fila: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return i18n.Errorf("recorrer filas: %w", err)
	}
	return nil
}
