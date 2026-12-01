package render

import (
	"fmt"
	"io"
	"strings"
)

type Text struct {
	Style Style
}

type page struct {
	strings.Builder
	style Style
}

func (t Text) page() *page {
	return &page{style: t.Style}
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
		return fmt.Errorf("escribir salida: %w", err)
	}
	return nil
}
