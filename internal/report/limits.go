package report

import (
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

type Limits struct {
	At         time.Time
	Sources    []quota.Source
	Summary    quota.Summary
	Refreshing bool
}

func NewLimits(sources []quota.Source, now time.Time) Limits {
	return Limits{At: now, Sources: sources, Summary: quota.Summarize(sources, now)}
}

func (l Limits) Live() bool {
	for _, s := range l.Sources {
		if s.Live() {
			return true
		}
	}
	return false
}

type Place struct {
	Name string
	Path string
}

type Doctor struct {
	Tools     []Place
	Locations []Place
	Limits    Limits
}
