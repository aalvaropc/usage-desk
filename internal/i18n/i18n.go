package i18n

import (
	"fmt"
	"strings"
)

type Language string

const (
	English Language = "en"
	Spanish Language = "es"
)

func (l Language) Valid() bool { return l == English || l == Spanish }

// Text translates message templates before values such as account names or paths
// are inserted. External data is never passed through the translation catalog.
func (l Language) Text(message string) string {
	if l != Spanish {
		if translated, ok := english[message]; ok {
			return translated
		}
	}
	return message
}

func (l Language) Format(message string, args ...any) string {
	values := append([]any(nil), args...)
	for i, value := range values {
		if err, ok := value.(error); ok {
			values[i] = Message(err, l)
		}
	}
	return fmt.Sprintf(strings.ReplaceAll(l.Text(message), "%w", "%v"), values...)
}

type localizedError struct {
	message string
	args    []any
	cause   error
}

func Errorf(message string, args ...any) error {
	return &localizedError{message: message, args: args, cause: unwrapFormat(message, args)}
}

func unwrapFormat(message string, args []any) error {
	if !strings.Contains(message, "%w") {
		return nil
	}
	if wrapped, ok := fmt.Errorf(message, args...).(interface{ Unwrap() error }); ok {
		return wrapped.Unwrap()
	}
	return nil
}

func (e *localizedError) Error() string               { return e.Localized(English) }
func (e *localizedError) Unwrap() error               { return e.cause }
func (e *localizedError) Localized(l Language) string { return l.Format(e.message, e.args...) }

func Message(err error, l Language) string {
	if localized, ok := err.(interface{ Localized(Language) string }); ok {
		return localized.Localized(l)
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var parts []string
		for _, cause := range joined.Unwrap() {
			parts = append(parts, Message(cause, l))
		}
		return strings.Join(parts, "\n")
	}
	return err.Error()
}
