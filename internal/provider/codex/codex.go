package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/provider"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

const (
	binary = "codex"
	ID     = "codex"
	Name   = "Codex"
)

var errClosed = i18n.Errorf("la conexión con Codex se cerró")

type Runner interface {
	Session(ctx context.Context, cmd process.Command, talk func(in io.Writer, out io.Reader) error) error
}

type Client struct {
	runner Runner
}

func New(runner Runner) *Client {
	return &Client{runner: runner}
}

func (c *Client) Info() provider.Info {
	return provider.Info{Key: ID, Binary: binary, Source: base()}
}

func (c *Client) Ready() error {
	return nil
}

func (c *Client) Fetch(ctx context.Context, path string) ([]quota.Source, error) {
	var raw json.RawMessage
	cmd := process.Command{Path: path, Args: []string{"app-server"}, Env: process.Environ()}
	err := c.runner.Session(ctx, cmd, func(in io.Writer, out io.Reader) error {
		var err error
		raw, err = readLimits(in, out)
		return err
	})
	if err != nil {
		return nil, err
	}
	source, err := parse(raw)
	if err != nil {
		return nil, err
	}
	return []quota.Source{source}, nil
}

func base() quota.Source {
	return quota.Source{ID: ID, Vendor: quota.Codex, Name: Name, Command: binary}
}

type request struct {
	ID     int    `json:"id,omitempty"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

type response struct {
	ID     json.RawMessage `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
}

type connection struct {
	enc *json.Encoder
	dec *json.Decoder
	id  int
}

func readLimits(in io.Writer, out io.Reader) (json.RawMessage, error) {
	conn := &connection{enc: json.NewEncoder(in), dec: json.NewDecoder(out)}
	client := map[string]any{"clientInfo": map[string]string{"name": "usage", "version": "1"}}
	if _, err := conn.call("initialize", client); err != nil {
		return nil, err
	}
	if err := conn.send(request{Method: "initialized"}); err != nil {
		return nil, err
	}
	return conn.call("account/rateLimits/read", nil)
}

func (c *connection) call(method string, params any) (json.RawMessage, error) {
	c.id++
	if err := c.send(request{ID: c.id, Method: method, Params: params}); err != nil {
		return nil, err
	}
	for {
		var msg response
		if err := c.dec.Decode(&msg); err != nil {
			return nil, errClosed
		}
		if string(msg.ID) != fmt.Sprint(c.id) {
			continue
		}
		if msg.Error != nil {
			return nil, i18n.Errorf("solicitud %s rechazada por Codex (código %d)", method, msg.Error.Code)
		}
		return msg.Result, nil
	}
}

func (c *connection) send(r request) error {
	if err := c.enc.Encode(r); err != nil {
		return errClosed
	}
	return nil
}
