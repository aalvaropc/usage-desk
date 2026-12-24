package render

import (
	"strconv"
	"strings"
	"time"

	"github.com/aalvaropc/usage-desk/internal/i18n"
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

func (p locale) decimal(v float64) string {
	value := strconv.FormatFloat(v, 'f', 1, 64)
	if p.language == i18n.Spanish {
		return strings.ReplaceAll(value, ".", ",")
	}
	return value
}

func percent(v float64) string {
	return strconv.FormatFloat(v, 'f', 0, 64) + "%"
}

func share(v float64) string {
	return percent(percentScale * v)
}

func (p locale) quantity(n int64) string {
	v := float64(n)
	switch {
	case v >= billion:
		if p.language == i18n.Spanish {
			return p.decimal(v/billion) + " mil M"
		}
		return p.decimal(v/billion) + " B"
	case v >= million:
		return p.decimal(v/million) + " M"
	case v >= shortFrom:
		return p.decimal(v/thousand) + " k"
	}
	return strconv.FormatInt(n, 10)
}

func (p locale) moment(t, now time.Time) string {
	t = t.In(now.Location())
	switch t.Format(dayLayout) {
	case now.Format(dayLayout):
		return p.format("hoy %s", t.Format(clockLayout))
	case now.AddDate(0, 0, 1).Format(dayLayout):
		return p.format("mañana %s", t.Format(clockLayout))
	}
	day := weekdays[t.Weekday()]
	if p.language != i18n.Spanish {
		day = t.Format("Mon")
	}
	return day + " " + p.date(t) + " " + t.Format(clockLayout)
}

func (p locale) date(t time.Time) string {
	month := months[t.Month()-1]
	if p.language != i18n.Spanish {
		month = t.Format("Jan")
	}
	return p.format("%d %s", t.Day(), month)
}

func (p locale) ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return p.format("hace %d s", int(d.Seconds()))
	case d < time.Hour:
		return p.format("hace %d min", int(d.Minutes()))
	}
	return p.format("hace %d h", int(d.Hours()))
}

func (p locale) until(d time.Duration) string {
	minutes := int(d.Round(time.Minute).Minutes())
	switch {
	case minutes < 1:
		return p.tr("ahora")
	case minutes < minutesInHour:
		return p.format("en %d min", minutes)
	case minutes < minutesInDay:
		return p.format("en %d h %d min", minutes/minutesInHour, minutes%minutesInHour)
	}
	hours := int(d.Round(time.Hour).Hours())
	return p.format("en %d d %d h", hours/hoursInDay, hours%hoursInDay)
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
