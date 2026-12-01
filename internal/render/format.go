package render

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	thousand      = 1e3
	million       = 1e6
	billion       = 1e9
	shortFrom     = 10 * thousand
	clockLayout   = "15:04"
	dayLayout     = "2006-01-02"
	minutesInHour = 60
	minutesInDay  = 24 * minutesInHour
	hoursInDay    = 24
	barCells      = 10
	cellPercent   = 100 / barCells
	percentScale  = 100
)

var (
	weekdays = [...]string{"dom", "lun", "mar", "mié", "jue", "vie", "sáb"}
	months   = [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}
)

func decimal(v float64) string {
	return strings.ReplaceAll(strconv.FormatFloat(v, 'f', 1, 64), ".", ",")
}

func percent(v float64) string {
	return fmt.Sprintf("%.0f%%", v)
}

func share(v float64) string {
	return percent(percentScale * v)
}

func quantity(n int64) string {
	v := float64(n)
	switch {
	case v >= billion:
		return decimal(v/billion) + " mil M"
	case v >= million:
		return decimal(v/million) + " M"
	case v >= shortFrom:
		return decimal(v/thousand) + " k"
	}
	return strconv.FormatInt(n, 10)
}

func moment(t, now time.Time) string {
	t = t.In(now.Location())
	switch t.Format(dayLayout) {
	case now.Format(dayLayout):
		return "hoy " + t.Format(clockLayout)
	case now.AddDate(0, 0, 1).Format(dayLayout):
		return "mañana " + t.Format(clockLayout)
	}
	return weekdays[t.Weekday()] + " " + date(t) + " " + t.Format(clockLayout)
}

func date(t time.Time) string {
	return fmt.Sprintf("%d %s", t.Day(), months[t.Month()-1])
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("hace %d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("hace %d min", int(d.Minutes()))
	}
	return fmt.Sprintf("hace %d h", int(d.Hours()))
}

func until(d time.Duration) string {
	minutes := int(d.Round(time.Minute).Minutes())
	switch {
	case minutes < 1:
		return "ahora"
	case minutes < minutesInHour:
		return fmt.Sprintf("en %d min", minutes)
	case minutes < minutesInDay:
		return fmt.Sprintf("en %d h %d min", minutes/minutesInHour, minutes%minutesInHour)
	}
	return fmt.Sprintf("en %d d %d h", minutes/minutesInDay, minutes/minutesInHour%hoursInDay)
}

func remaining(left float64) string {
	if left > 0 && left < 1 {
		return "<1%"
	}
	return percent(left)
}

func bar(left float64) string {
	full := min(barCells, int(left/cellPercent+0.5))
	if left > 0 {
		full = max(1, full)
	}
	return strings.Repeat("█", full) + strings.Repeat("░", barCells-full)
}
