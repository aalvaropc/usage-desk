package process

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWindowsBatchLaunchersPreserveArgumentsAndSpecialPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "space & percent% !")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "provider.cmd")
	native, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(native)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "provider.exe"), raw, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("@echo off\r\n@\"%~dp0provider.exe\" %*\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := helperCommand(t, "args")
	cmd.Path = path
	args := []string{"--setting-sources", "", "--tools", "", "a & b %PATH% !"}
	cmd.Args = append(cmd.Args, "--")
	cmd.Args = append(cmd.Args, args...)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := (Runner{Grace: time.Second}).Output(ctx, cmd)
	var got []string
	if err != nil || json.Unmarshal(out, &got) != nil {
		t.Fatalf("%q: %v", out, err)
	}
	if len(got) != len(args) {
		t.Fatalf("args = %#v", got)
	}
	for i := range args {
		if got[i] != args[i] {
			t.Fatalf("args = %#v", got)
		}
	}
}
