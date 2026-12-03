package collect

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

var errBlocked = i18n.Errorf("%w; para reintentar: usage doctor --retry", provider.ErrRanAsPrompt)

type Locator func(binary string) (process.Executable, error)

const pauseAfterTimeout = 5 * time.Minute

type Options struct {
	Fresh bool
	Retry bool
}

type timeoutError struct {
	limit time.Duration
}

func (t timeoutError) Error() string {
	return t.Localized(i18n.English)
}

func (t timeoutError) Localized(l i18n.Language) string {
	return l.Format("tardó más de %s; se reintenta en %s", t.limit, pauseAfterTimeout)
}

type Collector struct {
	Providers []provider.Provider
	Cache     Cache
	Locate    Locator
	Now       func() time.Time
	Timeout   time.Duration
}

type outcome struct {
	sources []quota.Source
	entry   entry
}

func (c Collector) Collect(ctx context.Context, o Options) ([]quota.Source, error) {
	cached := c.Cache.load()
	outcomes := make([]outcome, len(c.Providers))
	var wg sync.WaitGroup
	for i, p := range c.Providers {
		wg.Go(func() {
			outcomes[i] = c.resolve(ctx, p, cached[p.Info().Key], o)
		})
	}
	wg.Wait()
	var sources []quota.Source
	entries := make(map[string]entry, len(c.Providers))
	for i, p := range c.Providers {
		sources = append(sources, outcomes[i].sources...)
		entries[p.Info().Key] = outcomes[i].entry
	}
	saveErr := c.Cache.save(entries)
	if err := ctx.Err(); err != nil {
		return nil, i18n.Errorf("consulta cancelada: %w", err)
	}
	return sources, saveErr
}

func (c Collector) resolve(ctx context.Context, p provider.Provider, cached entry, o Options) outcome {
	info := p.Info()
	cached = cached.ownedBy(info.Identity)
	if o.Retry {
		cached = cached.unblocked()
	}
	if err := p.Ready(); err != nil {
		return c.failed(info, cached, err)
	}
	if !o.Fresh && cached.reusable(c.Now()) {
		return outcome{cached.Sources, cached}
	}
	exe, err := c.Locate(info.Binary)
	if err != nil {
		return c.failed(info, cached, err)
	}
	if cached.Blocked == exe.Fingerprint {
		return c.failed(info, cached, errBlocked)
	}
	if wait := cached.PausedTo.Sub(c.Now()); wait > 0 {
		return c.failed(info, cached, i18n.Errorf("tardó demasiado; se reintenta en %s", wait.Round(time.Second)))
	}
	sources, err := c.fetch(ctx, p, exe.Path)
	if err != nil {
		return c.failed(info, c.guarded(cached, exe, err), err)
	}
	return outcome{sources, entry{At: c.Now(), Identity: info.Identity, Sources: sources}}
}

func (c Collector) guarded(e entry, exe process.Executable, cause error) entry {
	var timeout timeoutError
	switch {
	case errors.Is(cause, provider.ErrRanAsPrompt):
		e.Blocked = exe.Fingerprint
	case errors.As(cause, &timeout):
		e.PausedTo = c.Now().Add(pauseAfterTimeout)
	}
	return e
}

func (c Collector) fetch(parent context.Context, p provider.Provider, path string) ([]quota.Source, error) {
	ctx, cancel := context.WithTimeout(parent, c.Timeout)
	defer cancel()
	sources, err := p.Fetch(ctx, path)
	if err != nil {
		if parent.Err() == nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, timeoutError{c.Timeout}
		}
		return nil, err
	}
	stamped := slices.Clone(sources)
	for i := range stamped {
		stamped[i].FetchedAt = c.Now()
	}
	return stamped, nil
}

func (c Collector) failed(info provider.Info, cached entry, cause error) outcome {
	var unavailable *provider.Unavailable
	if errors.As(cause, &unavailable) {
		return outcome{notice(info, unavailable.Status, unavailable), cached.emptied(info.Identity)}
	}
	if old := cached.stale(cause, c.Now()); len(old) > 0 {
		return outcome{old, cached}
	}
	return outcome{notice(info, quota.StatusError, cause), cached}
}

func notice(info provider.Info, status quota.Status, cause error) []quota.Source {
	s := info.Source
	s.Status, s.Message, s.MessageES = status, cause.Error(), i18n.Message(cause, i18n.Spanish)
	return []quota.Source{s}
}
