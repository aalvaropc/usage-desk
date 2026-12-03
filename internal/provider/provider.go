package provider

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/process"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

var ErrRanAsPrompt = i18n.Errorf("el CLI no reconoció /usage como comando")

type Info struct {
	Key      string
	Binary   string
	Identity string
	Source   quota.Source
}

type Provider interface {
	Info() Info
	Ready() error
	Fetch(ctx context.Context, binary string) ([]quota.Source, error)
}

type Unavailable struct {
	Status   quota.Status
	Reason   string
	ReasonES string
}

func (u *Unavailable) Error() string {
	return u.Reason
}

func (u *Unavailable) Localized(l i18n.Language) string {
	if l == i18n.Spanish && u.ReasonES != "" {
		return u.ReasonES
	}
	return u.Reason
}

func Answer(raw []byte, err error) ([]byte, error) {
	var exit *process.ExitError
	if errors.As(err, &exit) && json.Valid(raw) {
		return raw, nil
	}
	return raw, err
}
