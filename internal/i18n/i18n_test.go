package i18n

import (
	"errors"
	"testing"
)

func TestErrorsKeepTheirCauseAndTranslateBeforeInsertingValues(t *testing.T) {
	cause := errors.New("raw upstream detail")
	err := Errorf("leer %s: %w", "mañana/semana", cause)
	if !errors.Is(err, cause) {
		t.Fatal("wrapped cause lost")
	}
	if got := Message(err, English); got != "read mañana/semana: raw upstream detail" {
		t.Fatal(got)
	}
	if got := Message(err, Spanish); got != "leer mañana/semana: raw upstream detail" {
		t.Fatal(got)
	}
}

func TestNestedErrorsUseTheRequestedLanguage(t *testing.T) {
	err := Errorf("configuración no válida: %w", Errorf("debe haber al menos una cuenta de Claude"))
	if got := Message(err, English); got != "invalid configuration: at least one Claude account is required" {
		t.Fatal(got)
	}
	if got := Message(err, Spanish); got != "configuración no válida: debe haber al menos una cuenta de Claude" {
		t.Fatal(got)
	}
}
