package claude

import (
	"context"
	"time"

	"github.com/aalvaropc/usage-desk/internal/account"
	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const binary = "claude"

var usageArgs = []string{"-p", "/usage", "--output-format", "json", "--no-session-persistence", "--setting-sources", "", "--strict-mcp-config", "--tools", ""}

type Runner interface {
	Output(ctx context.Context, cmd process.Command) ([]byte, error)
}

type Client struct {
	account account.Resolved
	runner  Runner
	now     func() time.Time
}

func New(accounts []account.Resolved, runner Runner, now func() time.Time) []provider.Provider {
	out := make([]provider.Provider, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, &Client{account: a, runner: runner, now: now})
	}
	return out
}

func (c *Client) Info() provider.Info {
	return provider.Info{
		Key:      "claude:" + c.account.Name,
		Binary:   binary,
		Identity: c.account.ID,
		Source: quota.Source{
			ID:      c.account.SourceID,
			Vendor:  quota.Claude,
			Name:    c.account.Title(),
			Plan:    c.account.Plan,
			Command: c.account.Command(),
		},
	}
}

func (c *Client) Ready() error {
	switch {
	case c.account.DuplicateOf != "":
		return unavailable(quota.StatusError, "es la misma cuenta que %s", c.account.DuplicateOf)
	case c.account.SignedIn:
		return nil
	case c.account.Dir == "":
		return c.signIn(quota.StatusNoSession)
	}
	return c.signIn(quota.StatusUnconfigured)
}

func (c *Client) Fetch(ctx context.Context, path string) ([]quota.Source, error) {
	env := append(process.Environ("CLAUDE_CONFIG_DIR", "CLAUDECODE"), c.account.Environ()...)
	raw, err := provider.Answer(c.runner.Output(ctx, process.Command{Path: path, Args: usageArgs, Env: env}))
	if err != nil {
		return nil, err
	}
	windows, err := parse(raw, c.now())
	if err != nil {
		return nil, err
	}
	if len(windows) == 0 {
		return nil, c.signIn(quota.StatusNoSession)
	}
	source := c.Info().Source
	source.Status, source.Windows = quota.StatusOK, windows
	return []quota.Source{source}, nil
}

func (c *Client) signIn(status quota.Status) error {
	return unavailable(status, "ejecuta %s y luego /login", c.account.Command())
}

func unavailable(status quota.Status, message string, args ...any) error {
	return &provider.Unavailable{Status: status, Reason: i18n.English.Format(message, args...), ReasonES: i18n.Spanish.Format(message, args...)}
}
