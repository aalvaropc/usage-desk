package history

import (
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func numberField(n int, v uint64) []byte {
	return append(binary.AppendUvarint(nil, uint64(n)<<wireBits), binary.AppendUvarint(nil, v)...)
}

func bytesField(n int, parts ...[]byte) []byte {
	var body []byte
	for _, p := range parts {
		body = append(body, p...)
	}
	head := binary.AppendUvarint(nil, uint64(n)<<wireBits|wireBytes)
	return append(binary.AppendUvarint(head, uint64(len(body))), body...)
}

func generation(thinking, answer uint64) []byte {
	usage := bytesField(bodyUsage, numberField(2, 100), numberField(usageOutput, 30), numberField(usageThinking, thinking), numberField(usageAnswer, answer))
	return append(bytesField(generationBody, usage, bytesField(bodyModel, []byte("gemini-4-neon"))), bytesField(generationSteps, []byte{4})...)
}

func database(t *testing.T, path string, statements ...string) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, s := range statements {
		execute(t, db, s)
	}
	return db
}

func execute(t *testing.T, db *sql.DB, statement string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), statement, args...); err != nil {
		t.Fatal(err)
	}
}

func conversation(t *testing.T, root, id string, data []byte) {
	t.Helper()
	fill(t, database(t, filepath.Join(root, "conversations", id+".db")), data)
}

func fill(t *testing.T, db *sql.DB, data []byte) {
	t.Helper()
	execute(t, db, "create table steps(idx integer, metadata blob)")
	execute(t, db, "create table gen_metadata(idx integer, data blob)")
	at := uint64(time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC).Unix())
	execute(t, db, "insert into steps values(4,?)", bytesField(stepStamp, numberField(stampSeconds, at)))
	execute(t, db, "insert into gen_metadata values(0,?)", data)
}

func TestAntigravityReadsModelDateOutputAndProject(t *testing.T) {
	root := t.TempDir()
	conversation(t, root, "c1", generation(10, 20))
	database(t, filepath.Join(root, "conversation_summaries.db"),
		"create table conversation_summaries(conversation_id text, workspace_uris text)",
		`insert into conversation_summaries values('c1','["file:///home/u/github/app"]')`)
	got := read(t, Antigravity{Root: root, Home: home})
	if len(got.Events) != 1 || got.Unidentified+got.Unreadable != 0 {
		t.Fatalf("activity = %+v", got)
	}
	e := got.Events[0]
	if e.Model != "gemini-4-neon" || e.Output != 30 || e.Time.Hour() != 10 || e.Project != "~/github/app" {
		t.Fatalf("event = %+v", e)
	}
}

func TestWindowsWorkspaceURIsMapToTheHomeDirectory(t *testing.T) {
	folder, ok := firstFolder(`["file:///C:/Users/Alice/My%20Projects/app"]`)
	if !ok || projectName(folder, `C:\Users\Alice`) != "~/My Projects/app" {
		t.Fatalf("folder = %q", folder)
	}
}

func TestAntigravityCountsWhatItCannotRead(t *testing.T) {
	root := t.TempDir()
	conversation(t, root, "c1", generation(1, 1))
	conversation(t, root, "c2", []byte{0xff, 0xff, 0xff})
	write(t, filepath.Join(root, "conversations", "c3.db"), "not a database")
	got := read(t, Antigravity{Root: root, Home: home})
	if len(got.Events) != 0 || got.Unidentified != 2 || got.Unreadable != 1 {
		t.Fatalf("activity = %+v", got)
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(generation(10, 20))
	f.Add([]byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = decodeGeneration(data, map[uint64]time.Time{4: since})
	})
}

func TestAntigravityFolderIsNeverModified(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "conversations", "c1.db")
	db := database(t, path, "pragma journal_mode=wal", "create table steps(idx integer, metadata blob)", "create table gen_metadata(idx integer, data blob)")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	read(t, Antigravity{Root: root})
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v err = %v", entries, err)
	}
}

func TestAntigravitySeesChangesStillInTheWriteAheadLog(t *testing.T) {
	root := t.TempDir()
	db := database(t, filepath.Join(root, "conversations", "c1.db"), "pragma journal_mode=wal")
	fill(t, db, generation(10, 20))
	if got := read(t, Antigravity{Root: root}).Events; len(got) != 1 {
		t.Fatalf("events = %+v", got)
	}
}

func TestAntigravityIgnoresAnEmptyWriteAheadLog(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "conversations", "c1.db")
	db := database(t, path, "pragma journal_mode=wal")
	fill(t, db, generation(10, 20))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+"-wal", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := read(t, Antigravity{Root: root}).Events; len(got) != 1 {
		t.Errorf("events = %+v", got)
	}
	if _, err := os.Stat(path + "-shm"); err == nil {
		t.Error("reading must not create files")
	}
	old := since.Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if modifiedSince(path, since) {
		t.Error("an empty write-ahead log is not a change")
	}
}
