package quota

import "time"

type Outlook string

const (
	OutlookUnknown Outlook = ""
	OutlookEnough  Outlook = "enough"
	OutlookTight   Outlook = "tight"
	OutlookShort   Outlook = "short"
)

const (
	evenPace       = 1.0
	fastPace       = 1.1
	minimumElapsed = 0.10
)

func (w Window) Pace(now time.Time) (float64, bool) {
	if w.Left() <= 0 || w.ResetsAt.IsZero() || w.Duration <= 0 {
		return 0, false
	}
	elapsed := 1 - w.remainingShare(now)
	if elapsed < minimumElapsed || elapsed > 1 {
		return 0, false
	}
	return w.Used / fullPercent / elapsed, true
}

func (w Window) Outlook(now time.Time) Outlook {
	pace, ok := w.Pace(now)
	switch {
	case !ok:
		return OutlookUnknown
	case pace > fastPace:
		return OutlookShort
	case pace > evenPace:
		return OutlookTight
	}
	return OutlookEnough
}

func (w Window) remainingShare(now time.Time) float64 {
	if w.ResetsAt.IsZero() || w.Duration <= 0 {
		return 1
	}
	return float64(w.ResetsAt.Sub(now)) / float64(w.Duration)
}
