package antigravity

import (
	"context"

	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	binary = "agy"
	id     = "antigravity"
	name   = "Antigravity"
)

var usageArgs = []string{"-p", "/usage", "--output-format", "json"}

type Runner interface {
	Output(ctx context.Context, cmd process.Command) ([]byte, error)
}

type Client struct {
	runner Runner
}

func New(runner Runner) *Client {
	return &Client{runner: runner}
}

func (c *Client) Info() provider.Info {
	return provider.Info{Key: id, Binary: binary, Source: base("")}
}

func (c *Client) Ready() error {
	return nil
}

func (c *Client) Fetch(ctx context.Context, path string) ([]quota.Source, error) {
	raw, err := provider.Answer(c.runner.Output(ctx, process.Command{Path: path, Args: usageArgs, Env: process.Environ()}))
	if err != nil {
		return nil, err
	}
	return parse(raw)
}
