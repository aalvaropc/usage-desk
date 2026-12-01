package report

import (
	"cmp"
	"slices"
	"time"

	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/readings"
)

const (
	rateBase       = 24 * time.Hour
	rateFreshness  = time.Hour
	sameWindow     = 10 * time.Minute
	DayLayout      = "2006-01-02"
	hoursPerDay    = 24
	unrankedSource = 1 << 10
)

type TrendDay struct {
	Day  string
	Used float64
}

type TrendRow struct {
	Source string
	Name   string
	Model  string
	Key    string
	Days   []TrendDay
	Rate   *float64
}

type Trend struct {
	At   time.Time
	Days int
	Rows []TrendRow
}

type KnownSource struct {
	ID   string
	Name string
}

func NewTrend(all []readings.Reading, known []KnownSource, now time.Time, days int) Trend {
	ordered := slices.Clone(all)
	slices.SortStableFunc(ordered, func(a, b readings.Reading) int { return a.Time.Compare(b.Time) })
	out := Trend{At: now, Days: days}
	names := sourceNames(ordered, known)
	for series, points := range weeklySeries(ordered, now.AddDate(0, 0, -days)) {
		_, model := quota.SplitKey(series.Key)
		out.Rows = append(out.Rows, TrendRow{
			Source: series.Source,
			Name:   names[series.Source],
			Model:  model,
			Key:    series.Key,
			Days:   lastPerDay(points, now.Location()),
			Rate:   recentRate(ordered, series, now),
		})
	}
	rank := func(id string) int {
		if i := slices.IndexFunc(known, func(k KnownSource) bool { return k.ID == id }); i >= 0 {
			return i
		}
		return unrankedSource
	}
	slices.SortFunc(out.Rows, func(a, b TrendRow) int {
		return cmp.Or(cmp.Compare(rank(a.Source), rank(b.Source)), cmp.Compare(a.Source, b.Source), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func (r TrendRow) UsedOn(day string) (float64, bool) {
	for _, d := range r.Days {
		if d.Day == day {
			return d.Used, true
		}
	}
	return 0, false
}

func (r TrendRow) Latest() float64 {
	if len(r.Days) == 0 {
		return 0
	}
	return r.Days[len(r.Days)-1].Used
}

func sourceNames(ordered []readings.Reading, known []KnownSource) map[string]string {
	out := map[string]string{}
	for _, r := range ordered {
		out[r.Source] = cmp.Or(r.Name, out[r.Source], r.Source)
	}
	for _, k := range known {
		out[k.ID] = k.Name
	}
	return out
}

func weeklySeries(ordered []readings.Reading, since time.Time) map[readings.Series][]readings.Reading {
	out := map[readings.Series][]readings.Reading{}
	for _, r := range ordered {
		if span, _ := quota.SplitKey(r.Key); span == quota.KeyWeekly && !r.Time.Before(since) {
			out[r.Series()] = append(out[r.Series()], r)
		}
	}
	return out
}

func lastPerDay(points []readings.Reading, loc *time.Location) []TrendDay {
	var out []TrendDay
	for _, r := range points {
		day := r.Time.In(loc).Format(DayLayout)
		if n := len(out); n > 0 && out[n-1].Day == day {
			out[n-1].Used = r.Used
			continue
		}
		out = append(out, TrendDay{Day: day, Used: r.Used})
	}
	return out
}

func recentRate(ordered []readings.Reading, series readings.Series, now time.Time) *float64 {
	var latest, base readings.Reading
	for _, r := range ordered {
		if r.Series() == series {
			latest = r
		}
	}
	if latest.Time.IsZero() || now.Sub(latest.Time) > rateFreshness {
		return nil
	}
	for _, r := range ordered {
		sameReset := r.Resets.Sub(latest.Resets).Abs() <= sameWindow
		if r.Series() == series && sameReset && latest.Time.Sub(r.Time) >= rateBase {
			base = r
		}
	}
	if base.Time.IsZero() || latest.Used < base.Used {
		return nil
	}
	rate := (latest.Used - base.Used) / latest.Time.Sub(base.Time).Hours() * hoursPerDay
	return &rate
}
