package render

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aalvaropc/usage-desk/internal/quota"
)

type color string

const (
	dim    color = "2"
	bold   color = "1"
	green  color = "32"
	yellow color = "33"
	red    color = "31"
	cyan   color = "36"
)

const ellipsis = "…"

type Style struct {
	Color   bool
	Details bool
}

func (s Style) paint(c color, text string) string {
	if !s.Color || text == "" {
		return text
	}
	return "\x1b[" + string(c) + "m" + text + "\x1b[0m"
}

func (s Style) strong(c color, text string) string {
	return s.paint(bold+";"+c, text)
}

func stateColor(st quota.State) color {
	switch st {
	case quota.StateAvailable:
		return green
	case quota.StateLow:
		return yellow
	case quota.StateCritical, quota.StateExhausted:
		return red
	case quota.StateUnknown:
		return dim
	}
	return dim
}

func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, text)
}

func cell(text string, width int) string {
	text = fit(text, width)
	return text + padding(text, width)
}

func number(text string, width int) string {
	text = fit(text, width)
	return padding(text, width) + text
}

func fit(text string, width int) string {
	text = clean(text)
	if utf8.RuneCountInString(text) <= width {
		return text
	}
	return string([]rune(text)[:width-1]) + ellipsis
}

func padding(text string, width int) string {
	return strings.Repeat(" ", max(0, width-utf8.RuneCountInString(text)))
}
