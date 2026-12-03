package process

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
	"time"
)

// Use a native executable so these tests exercise CreateProcess on Windows too.
func TestProcessHelper(t *testing.T) {
	if os.Getenv("USAGE_PROCESS_HELPER") != "1" {
		return
	}
	switch os.Getenv("USAGE_PROCESS_MODE") {
	case "args":
		for i, arg := range os.Args {
			if arg == "--" {
				_ = json.NewEncoder(os.Stdout).Encode(os.Args[i+1:])
				break
			}
		}
	case "echo":
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		fmt.Print(line)
	case "wait":
		time.Sleep(20 * time.Second)
	default:
		fmt.Print("quota response")
	}
	os.Exit(0)
}

func helperCommand(t *testing.T, mode string) Command {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Command{Path: path, Args: []string{"-test.run=^TestProcessHelper$"}, Env: append(os.Environ(), "USAGE_PROCESS_HELPER=1", "USAGE_PROCESS_MODE="+mode)}
}

func TestRunnerReadsNativeExecutableOutput(t *testing.T) {
	raw, err := (Runner{Grace: time.Second}).Output(context.Background(), helperCommand(t, ""))
	if err != nil || string(raw) != "quota response" {
		t.Fatalf("%q: %v", raw, err)
	}
}

func TestRunnerTalksToANativeExecutable(t *testing.T) {
	var got string
	err := (Runner{Grace: time.Second}).Session(context.Background(), helperCommand(t, "echo"), func(in io.Writer, out io.Reader) error {
		if _, err := fmt.Fprintln(in, "read limits"); err != nil {
			return err
		}
		line, err := bufio.NewReader(out).ReadString('\n')
		got = line
		return err
	})
	if err != nil || got != "read limits\n" {
		t.Fatalf("%q: %v", got, err)
	}
}

func TestRunnerCancelsANativeExecutable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := (Runner{Grace: 100 * time.Millisecond}).Output(ctx, helperCommand(t, "wait"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}
