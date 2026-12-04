package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/aalvaropc/usage-desk/internal/account"
	"github.com/aalvaropc/usage-desk/internal/config"
	"github.com/aalvaropc/usage-desk/internal/i18n"
)

const (
	exitOK          = 0
	exitFailure     = 1
	exitMisuse      = 2
	exitInterrupted = 130
)

var errReported = errors.New("fallo ya mostrado")

type Env struct {
	Home         string
	Getenv       func(string) string
	Out          io.Writer
	Err          io.Writer
	Now          func() time.Time
	Color        bool
	StartRefresh func() error
}

type misuseError struct{ error }

func (m misuseError) Error() string { return m.error.Error() }

type app struct {
	env     Env
	paths   paths
	config  config.Config
	claude  []account.Resolved
	options options
}

func Run(ctx context.Context, args []string, env Env) int {
	locations := resolvePaths(env.Home, env.Getenv)
	cfg, configErr := config.Load(locations.config)
	language := cfg.Language
	err := execute(ctx, args, env, locations, cfg, configErr)
	var misuse misuseError
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(env.Out, helpText(language))
		return exitOK
	case errors.As(err, &misuse):
		fmt.Fprintf(env.Err, "%s\n%s\n", i18n.Message(misuse.error, language), language.Text("Ejecuta: usage help"))
		return exitMisuse
	case ctx.Err() != nil:
		return exitInterrupted
	case !errors.Is(err, errReported):
		fmt.Fprintln(env.Err, i18n.Message(err, language))
	}
	return exitFailure
}

func execute(ctx context.Context, args []string, env Env, locations paths, cfg config.Config, configErr error) error {
	cmd, rest, err := match(args)
	if err != nil {
		return err
	}
	opts, values, err := cmd.parse(rest)
	if err != nil {
		return err
	}
	a := &app{env: env, options: opts, paths: locations, config: cfg}
	if !cmd.standalone {
		if configErr != nil {
			return i18n.Errorf("configuración no válida: %w", configErr)
		}
		accounts := append([]account.Account(nil), a.config.Claude...)
		// An explicit account directory wins; otherwise follow the CLI's override.
		if dir := env.Getenv("CLAUDE_CONFIG_DIR"); filepath.IsAbs(dir) {
			for i := range accounts {
				if accounts[i].Dir == "" {
					accounts[i].Dir = dir
				}
			}
		}
		a.claude = account.Resolve(accounts, env.Home)
	}
	return cmd.run(a, ctx, values)
}

func (a *app) warn(err error) {
	if err != nil {
		fmt.Fprintln(a.env.Err, a.config.Language.Text("aviso:"), i18n.Message(err, a.config.Language))
	}
}
