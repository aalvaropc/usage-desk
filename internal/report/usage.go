package report

import (
	"cmp"
	"slices"

	"github.com/aalvaropc/usage-desk/internal/history"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

type Usage struct {
	Requests   int
	Subagents  int
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

type ModelRow struct {
	Vendor  quota.Vendor
	Account Account
	Model   string
	Effort  string
	Usage
}

type ProjectRow struct {
	Vendor  quota.Vendor
	Project string
	Usage
}

type Account struct {
	history.AccountRef
	Name string
}

type Models struct {
	Days int
	Rows []ModelRow
	Gaps map[quota.Vendor]history.Gap
}

type Projects struct {
	Days int
	Rows []ProjectRow
}

func NewModels(log history.Log, names map[string]string, days int) Models {
	type key struct {
		vendor        quota.Vendor
		account       history.AccountRef
		model, effort string
	}
	out := Models{Days: days, Gaps: log.Gaps}
	for _, t := range tally(log.Events, func(e history.Event) key { return key{e.Vendor, e.Account, e.Model, e.Effort} }) {
		out.Rows = append(out.Rows, ModelRow{
			Vendor:  t.key.vendor,
			Account: Account{AccountRef: t.key.account, Name: names[t.key.account.ID]},
			Model:   t.key.model,
			Effort:  t.key.effort,
			Usage:   t.usage,
		})
	}
	slices.SortStableFunc(out.Rows, func(a, b ModelRow) int {
		return cmp.Or(compareVendor(a.Vendor, b.Vendor), compareAccount(a.Account, b.Account), cmp.Compare(b.Requests, a.Requests))
	})
	return out
}

func NewProjects(log history.Log, days int) Projects {
	type key struct {
		vendor  quota.Vendor
		project string
	}
	out := Projects{Days: days}
	for _, t := range tally(log.Events, func(e history.Event) key { return key{e.Vendor, e.Project} }) {
		out.Rows = append(out.Rows, ProjectRow{Vendor: t.key.vendor, Project: t.key.project, Usage: t.usage})
	}
	slices.SortStableFunc(out.Rows, func(a, b ProjectRow) int {
		return cmp.Or(compareVendor(a.Vendor, b.Vendor), cmp.Compare(b.Requests, a.Requests))
	})
	return out
}

func (p Projects) Requests(v quota.Vendor) int {
	total := 0
	for _, r := range p.Rows {
		if r.Vendor == v {
			total += r.Requests
		}
	}
	return total
}

func (u Usage) CacheShare() (float64, bool) {
	total := u.Input + u.CacheRead + u.CacheWrite
	if total == 0 {
		return 0, false
	}
	return float64(u.CacheRead) / float64(total), true
}

func (u Usage) SubagentShare() float64 {
	if u.Requests == 0 {
		return 0
	}
	return float64(u.Subagents) / float64(u.Requests)
}

func (u *Usage) add(e history.Event) {
	u.Requests++
	if e.Subagent {
		u.Subagents++
	}
	u.Input += e.Input
	u.Output += e.Output
	u.CacheRead += e.CacheRead
	u.CacheWrite += e.CacheWrite
}

type total[K comparable] struct {
	key   K
	usage Usage
}

func tally[K comparable](events []history.Event, keyOf func(history.Event) K) []total[K] {
	index := map[K]int{}
	var out []total[K]
	for _, e := range events {
		k := keyOf(e)
		i, seen := index[k]
		if !seen {
			i = len(out)
			index[k] = i
			out = append(out, total[K]{key: k})
		}
		out[i].usage.add(e)
	}
	return out
}

func compareVendor(a, b quota.Vendor) int {
	return cmp.Compare(slices.Index(quota.Vendors, a), slices.Index(quota.Vendors, b))
}

func compareAccount(a, b Account) int {
	return cmp.Or(cmp.Compare(a.rank(), b.rank()), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
}

func (a Account) rank() int {
	switch {
	case a.ID == "":
		return 2
	case a.Foreign:
		return 1
	}
	return 0
}
