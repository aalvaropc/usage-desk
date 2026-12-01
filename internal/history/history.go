package history

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

type AccountRef struct {
	ID      string
	Foreign bool
}

type Event struct {
	Time       time.Time
	Vendor     quota.Vendor
	Account    AccountRef
	Model      string
	Effort     string
	Project    string
	Subagent   bool
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

type LimitPoint struct {
	Time   time.Time
	Key    string
	Used   float64
	Resets time.Time
}

type Activity struct {
	Events       []Event
	Unidentified int
	Unreadable   int
}

type Reader interface {
	Vendor() quota.Vendor
	Read(ctx context.Context, since time.Time) (Activity, error)
}

type Failure struct {
	Vendor quota.Vendor
	Err    error
}

func (f Failure) Error() string {
	return fmt.Sprintf("no se pudo leer el historial de %s: %v", f.Vendor, f.Err)
}

type Log struct {
	Events   []Event
	Gaps     map[quota.Vendor]Gap
	Failures []Failure
}

type Gap struct {
	Unidentified int
	Unreadable   int
}

func Load(ctx context.Context, readers []Reader, since time.Time) Log {
	out := Log{Gaps: map[quota.Vendor]Gap{}}
	for _, r := range readers {
		a, err := r.Read(ctx, since)
		if err != nil {
			out.Failures = append(out.Failures, Failure{Vendor: r.Vendor(), Err: err})
			continue
		}
		out.Events = append(out.Events, a.Events...)
		if a.Unidentified+a.Unreadable > 0 {
			out.Gaps[r.Vendor()] = Gap{Unidentified: a.Unidentified, Unreadable: a.Unreadable}
		}
	}
	return out
}

func (a *Activity) merge(b Activity) {
	a.Events = append(a.Events, b.Events...)
	a.Unidentified += b.Unidentified
	a.Unreadable += b.Unreadable
}

func (a *Activity) sort() {
	slices.SortStableFunc(a.Events, func(x, y Event) int { return x.Time.Compare(y.Time) })
}

const (
	unknownProject = "?"
	projectDepth   = 2
)

func projectName(dir, home string) string {
	if dir == "" {
		return unknownProject
	}
	if home == "" || (dir != home && !strings.HasPrefix(dir, home+"/")) {
		return dir
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(dir, home), "/"), "/")
	parts = parts[:min(len(parts), projectDepth)]
	return strings.TrimSuffix("~/"+strings.Join(parts, "/"), "/")
}
