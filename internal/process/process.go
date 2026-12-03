package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
)

const DefaultGrace = time.Second

type Command struct {
	Path string
	Args []string
	Env  []string
}

type Runner struct {
	Dir   string
	Grace time.Duration
}

type ExitError struct {
	Code int
}

func (e *ExitError) Error() string {
	return e.Localized(i18n.English)
}

func (e *ExitError) Localized(l i18n.Language) string {
	return l.Format("terminó con código %d", e.Code)
}

type Executable struct {
	Path        string
	Fingerprint string
}

func (r Runner) Output(ctx context.Context, c Command) ([]byte, error) {
	cmd := r.prepare(ctx, c)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		return out.Bytes(), nil
	case errors.As(err, &exit):
		return out.Bytes(), &ExitError{Code: exit.ExitCode()}
	}
	return nil, i18n.Errorf("no se pudo ejecutar: %w", err)
}

func (r Runner) Session(ctx context.Context, c Command, talk func(in io.Writer, out io.Reader) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := r.prepare(ctx, c)
	in, err := cmd.StdinPipe()
	if err != nil {
		return i18n.Errorf("abrir entrada: %w", err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return i18n.Errorf("abrir salida: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return i18n.Errorf("no se pudo ejecutar: %w", err)
	}
	release := context.AfterFunc(ctx, func() { _ = out.Close() })
	talkErr := talk(in, out)
	release()
	if talkErr != nil && ctx.Err() != nil {
		talkErr = ctx.Err()
	}
	_ = in.Close()
	expire := time.AfterFunc(r.Grace, cancel)
	defer expire.Stop()
	_ = cmd.Wait()
	return talkErr
}

func (r Runner) prepare(ctx context.Context, c Command) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Path, c.Args...)
	cmd.Dir, cmd.Env, cmd.WaitDelay = r.Dir, c.Env, r.Grace
	cmd.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return cmd.Process.Kill()
		}
		return cmd.Process.Signal(os.Interrupt)
	}
	configureCommand(cmd)
	return cmd
}

func Environ(without ...string) []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(without, name)
	})
}

func Locate(binary string) (Executable, error) {
	path, err := exec.LookPath(binary)
	if err != nil {
		return Executable{}, i18n.Errorf("%s no está instalado", binary)
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return Executable{}, i18n.Errorf("resolver %s: %w", binary, err)
	}
	info, err := os.Stat(target)
	if err != nil {
		return Executable{}, i18n.Errorf("consultar %s: %w", binary, err)
	}
	print := fmt.Sprintf("%s|%d|%d", target, info.Size(), info.ModTime().UnixNano())
	return Executable{Path: path, Fingerprint: print}, nil
}
