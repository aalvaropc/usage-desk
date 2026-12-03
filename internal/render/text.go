package render

import (
	"io"
	"strings"

	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/quota"
)

type Text struct {
	Style    Style
	Language i18n.Language
}

type locale struct{ language i18n.Language }

func (p locale) tr(message string) string { return p.language.Text(message) }
func (p locale) format(message string, args ...any) string {
	return p.language.Format(message, args...)
}

func (p locale) sourceMessage(s quota.Source) string {
	if p.language == i18n.Spanish && s.MessageES != "" {
		return s.MessageES
	}
	return s.Message
}

type page struct {
	locale
	strings.Builder
	style Style
}

func (t Text) page() *page {
	return &page{style: t.Style, locale: locale{language: t.Language}}
}

func (p *page) line(parts ...string) {
	for _, part := range parts {
		p.WriteString(part)
	}
	p.WriteByte('\n')
}

func (p *page) title(title, note string) {
	p.line(p.style.paint(bold, title), "  ", p.style.paint(dim, note))
}

func (p *page) flush(w io.Writer) error {
	if _, err := io.WriteString(w, p.String()); err != nil {
		return i18n.Errorf("escribir salida: %w", err)
	}
	return nil
}
