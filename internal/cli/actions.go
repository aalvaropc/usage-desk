package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/aalvaropc/usage-desk/internal/collect"
	"github.com/aalvaropc/usage-desk/internal/history"
	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/provider/antigravity"
	"github.com/aalvaropc/usage-desk/internal/provider/claude"
	"github.com/aalvaropc/usage-desk/internal/provider/codex"
	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/readings"
	"github.com/aalvaropc/usage-desk/internal/render"
	"github.com/aalvaropc/usage-desk/internal/report"
)

const (
	queryTimeout  = 20 * time.Second
	directoryMode = 0o700
)

func (a *app) limits(ctx context.Context, _ []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	providers := a.providers()
	if a.env.Getenv(backgroundRefreshEnv) == "1" {
		_, err := a.collect(ctx, providers, collect.Options{Background: true})
		return err
	}
	if !a.options.fresh {
		if sources, refresh, ok := a.collector(providers).Snapshot(); ok {
			if err := ctx.Err(); err != nil {
				return err
			}
			if refresh {
				if err := a.startRefresh(); err != nil {
					a.warn(err)
				} else {
					r := report.NewLimits(sources, a.env.Now())
					r.Refreshing = true
					return a.renderer().Limits(a.env.Out, r)
				}
			} else {
				r := report.NewLimits(sources, a.env.Now())
				if err := a.renderer().Limits(a.env.Out, r); err != nil {
					return err
				}
				return requireLive(r)
			}
		}
	}
	r, err := a.collect(ctx, providers, collect.Options{Fresh: a.options.fresh})
	if err != nil {
		return err
	}
	if err := a.renderer().Limits(a.env.Out, r); err != nil {
		return err
	}
	return requireLive(r)
}

func (a *app) models(ctx context.Context, _ []string) error {
	log, names, err := a.activity(ctx)
	if err != nil {
		return err
	}
	return a.renderer().Models(a.env.Out, report.NewModels(log, names, a.options.days))
}

func (a *app) projects(ctx context.Context, _ []string) error {
	log, _, err := a.activity(ctx)
	if err != nil {
		return err
	}
	return a.renderer().Projects(a.env.Out, report.NewProjects(log, a.options.days))
}

func (a *app) trend(ctx context.Context, _ []string) error {
	all, err := readings.NewStore(a.paths.readings).Load()
	if err != nil {
		return err
	}
	points, unreadable, err := a.codexHistory().LimitPoints(ctx, a.since())
	if ctx.Err() != nil {
		return err
	}
	if err != nil {
		a.warn(history.Failure{Vendor: quota.Codex, Err: err})
	}
	if unreadable > 0 {
		a.warn(i18n.Errorf("%d archivos ilegibles en el historial de Codex", unreadable))
	}
	for _, p := range points {
		all = append(all, readings.Reading{Time: p.Time, Source: codex.ID, Key: p.Key, Used: p.Used, Resets: p.Resets})
	}
	var known []report.KnownSource
	for _, acc := range a.claude {
		if acc.Usable() {
			known = append(known, report.KnownSource{ID: acc.SourceID, Name: acc.Title()})
		}
	}
	known = append(known, report.KnownSource{ID: codex.ID, Name: codex.Name})
	return a.renderer().Trend(a.env.Out, report.NewTrend(all, known, a.env.Now(), a.options.days))
}

func (a *app) doctor(ctx context.Context, _ []string) error {
	providers := a.providers()
	r := report.Doctor{Tools: locateTools(providers), Locations: []report.Place{
		{Name: "config", Path: a.paths.config},
		{Name: "lecturas", Path: a.paths.readings},
		{Name: "caché", Path: a.paths.cache},
	}}
	var err error
	if r.Limits, err = a.collect(ctx, providers, collect.Options{Fresh: true, Retry: a.options.retry}); err != nil {
		return err
	}
	if err := a.renderer().Doctor(a.env.Out, r); err != nil {
		return err
	}
	return requireLive(r.Limits)
}

func (a *app) help(context.Context, []string) error {
	if _, err := fmt.Fprint(a.env.Out, helpText(a.config.Language)); err != nil {
		return i18n.Errorf("escribir ayuda: %w", err)
	}
	return nil
}

func (a *app) listAccounts(context.Context, []string) error {
	for _, acc := range a.claude {
		state := a.config.Language.Text("sin sesión")
		if acc.SignedIn {
			state = a.config.Language.Text("con sesión")
		}
		fmt.Fprintf(a.env.Out, "%-16s %-12s %s\n", acc.Name, state, acc.Root(a.env.Home))
	}
	return nil
}

func (a *app) addAccount(_ context.Context, values []string) error {
	next, added, err := a.config.WithAccount(values[0], a.env.Home)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(added.Dir, directoryMode); err != nil {
		return i18n.Errorf("crear carpeta de la cuenta: %w", err)
	}
	if err := next.Save(a.paths.config); err != nil {
		return err
	}
	fmt.Fprint(a.env.Out, a.config.Language.Format("Cuenta %q añadida. Inicia sesión una vez:\n\n  %s\n\nDentro, usa /login con la otra cuenta.\n", added.Name, added.Command()))
	return nil
}

func (a *app) providers() []provider.Provider {
	runner := process.Runner{Dir: a.workDir(), Grace: process.DefaultGrace}
	return append(claude.New(a.claude, runner, a.env.Now), codex.New(runner), antigravity.New(runner))
}

func (a *app) collector(providers []provider.Provider) collect.Collector {
	return collect.Collector{
		Providers: providers,
		Cache:     collect.NewCache(a.paths.cache),
		Locate:    process.Locate,
		Now:       a.env.Now,
		Timeout:   queryTimeout,
		Record:    readings.NewStore(a.paths.readings).Append,
	}
}

func (a *app) collect(ctx context.Context, providers []provider.Provider, o collect.Options) (report.Limits, error) {
	sources, err := a.collector(providers).Collect(ctx, o)
	if ctx.Err() != nil {
		return report.Limits{}, err
	}
	a.warn(err)
	now := a.env.Now()
	return report.NewLimits(sources, now), nil
}

func (a *app) workDir() string {
	if err := os.MkdirAll(a.paths.cache, directoryMode); err != nil {
		return os.TempDir()
	}
	return a.paths.cache
}

func (a *app) activity(ctx context.Context) (history.Log, map[string]string, error) {
	names := map[string]string{}
	accounts := make([]history.ClaudeAccount, 0, len(a.claude))
	for _, acc := range a.claude {
		entry := history.ClaudeAccount{Root: filepath.Join(acc.Root(a.env.Home), "projects")}
		if acc.Usable() {
			entry.Org, entry.ID = acc.Org, acc.ID
			names[acc.ID] = acc.Name
		}
		accounts = append(accounts, entry)
	}
	readers := []history.Reader{
		history.Claude{Accounts: accounts, Home: a.env.Home},
		a.codexHistory(),
		history.Antigravity{Root: a.paths.antigravity, Home: a.env.Home},
	}
	log := history.Load(ctx, readers, a.since())
	if err := ctx.Err(); err != nil {
		return history.Log{}, nil, i18n.Errorf("lectura cancelada: %w", err)
	}
	for _, f := range log.Failures {
		a.warn(f)
	}
	if len(log.Failures) == len(readers) {
		return history.Log{}, nil, errReported
	}
	return log, names, nil
}

func (a *app) codexHistory() history.Codex {
	return history.Codex{Root: a.paths.codex, Home: a.env.Home}
}

func (a *app) since() time.Time {
	return a.env.Now().AddDate(0, 0, -a.options.days)
}

func (a *app) renderer() render.Renderer {
	if a.options.json {
		return render.JSON{}
	}
	return render.Text{Style: render.Style{Color: a.env.Color, Details: a.options.details}, Language: a.config.Language}
}

func requireLive(r report.Limits) error {
	if r.Live() {
		return nil
	}
	return errReported
}

func locateTools(providers []provider.Provider) []report.Place {
	var out []report.Place
	seen := map[string]bool{}
	for _, p := range providers {
		binary := p.Info().Binary
		if seen[binary] {
			continue
		}
		seen[binary] = true
		place := report.Place{Name: binary}
		if exe, err := process.Locate(binary); err == nil {
			place.Path = exe.Path
		}
		out = append(out, place)
	}
	return out
}

func (a *app) setLanguage(_ context.Context, values []string) error {
	language := i18n.Language(values[0])
	if !language.Valid() {
		return misuseError{i18n.Errorf("idioma no válido %q: usa en o es", values[0])}
	}
	next := a.config
	next.Language = language
	if err := next.Save(a.paths.config); err != nil {
		return err
	}
	_, err := fmt.Fprint(a.env.Out, language.Text("Idioma predeterminado: español (es).\n"))
	return err
}

func (a *app) showConfig(_ context.Context, _ []string) error {
	_, err := fmt.Fprintf(a.env.Out, "%s: %s\nconfig: %s\n", a.config.Language.Text("idioma"), a.config.Language, a.paths.config)
	return err
}
