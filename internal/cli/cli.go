package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/aalvaropc/usage-desk/internal/account"
	"github.com/aalvaropc/usage-desk/internal/config"
)

const (
	exitOK          = 0
	exitFailure     = 1
	exitMisuse      = 2
	exitInterrupted = 130
)

var errReported = errors.New("fallo ya mostrado")

type Env struct {
	Home   string
	Getenv func(string) string
	Out    io.Writer
	Err    io.Writer
	Now    func() time.Time
	Color  bool
}

type misuseError struct {
	text string
}

func (m misuseError) Error() string {
	return m.text
}

type app struct {
	env     Env
	paths   paths
	config  config.Config
	claude  []account.Resolved
	options options
}

func Run(ctx context.Context, args []string, env Env) int {
	err := execute(ctx, args, env)
	var misuse misuseError
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(env.Out, helpText())
		return exitOK
	case errors.As(err, &misuse):
		fmt.Fprintf(env.Err, "%s\nEjecuta: usage help\n", misuse.text)
		return exitMisuse
	case ctx.Err() != nil:
		return exitInterrupted
	case !errors.Is(err, errReported):
		fmt.Fprintln(env.Err, err)
	}
	return exitFailure
}

func execute(ctx context.Context, args []string, env Env) error {
	cmd, rest, err := match(args)
	if err != nil {
		return err
	}
	opts, values, err := cmd.parse(rest)
	if err != nil {
		return err
	}
	a := &app{env: env, options: opts, paths: resolvePaths(env.Home, env.Getenv)}
	if !cmd.standalone {
		if a.config, err = config.Load(a.paths.config); err != nil {
			return fmt.Errorf("configuración no válida: %w", err)
		}
		a.claude = account.Resolve(a.config.Claude, env.Home)
	}
	return cmd.run(a, ctx, values)
}

func (a *app) warn(err error) {
	if err != nil {
		fmt.Fprintln(a.env.Err, "aviso:", err)
	}
}
