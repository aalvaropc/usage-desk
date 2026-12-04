package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/aalvaropc/usage-desk/internal/i18n"
)

type flagName string

const (
	flagJSON    flagName = "json"
	flagDetails flagName = "details"
	flagFresh   flagName = "fresh"
	flagDays    flagName = "days"
	flagRetry   flagName = "retry"
)

const (
	usageDays   = 7
	trendDays   = 14
	maximumDays = 365
	helpColumn  = 27
)

type options struct {
	json    bool
	details bool
	fresh   bool
	retry   bool
	days    int
}

type command struct {
	name       string
	params     []string
	summary    string
	flags      []flagName
	days       int
	standalone bool
	run        func(a *app, ctx context.Context, values []string) error
}

func commands() []command {
	return []command{
		{name: "", summary: "cuánto te queda, cuándo se renueva y cuál usar", flags: []flagName{flagJSON, flagDetails, flagFresh}, run: (*app).limits},
		{name: "models", summary: "modelos usados por cuenta", flags: []flagName{flagJSON, flagDays}, days: usageDays, run: (*app).models},
		{name: "projects", summary: "proyectos que más consumen", flags: []flagName{flagJSON, flagDays}, days: usageDays, run: (*app).projects},
		{name: "trend", summary: "evolución de los límites semanales", flags: []flagName{flagJSON, flagDays}, days: trendDays, run: (*app).trend},
		{name: "doctor", summary: "estado de cada fuente", flags: []flagName{flagJSON, flagRetry}, run: (*app).doctor},
		{name: "account list", summary: "cuentas de Claude configuradas", run: (*app).listAccounts},
		{name: "account add", params: []string{"NAME"}, summary: "añade otra cuenta de Claude", run: (*app).addAccount},
		{name: "config language", params: []string{"en|es"}, summary: "idioma predeterminado (en o es)", run: (*app).setLanguage},
		{name: "config show", summary: "muestra la configuración", run: (*app).showConfig},
		{name: "help", summary: "esta ayuda", standalone: true, run: (*app).help},
	}
}

var flagHelp = []struct {
	name    flagName
	label   string
	summary string
}{
	{flagJSON, "--json", "salida en JSON"},
	{flagDetails, "--details", "añade los modelos de cada grupo y el ritmo exacto"},
	{flagFresh, "--fresh", "espera una lectura nueva en vez de mostrar la caché"},
	{flagDays, "--days N", "periodo en días"},
	{flagRetry, "--retry", "vuelve a consultar las fuentes bloqueadas o en pausa"},
}

func match(args []string) (command, []string, error) {
	all := commands()
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return all[0], args, nil
	}
	for _, c := range all[1:] {
		words := strings.Fields(c.name)
		if len(args) >= len(words) && slices.Equal(args[:len(words)], words) {
			return c, args[len(words):], nil
		}
	}
	return command{}, nil, misuseError{i18n.Errorf("comando no reconocido: %s", strings.Join(args, " "))}
}

func (c command) parse(args []string) (options, []string, error) {
	var o options
	set := c.flagSet(&o)
	if err := set.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{}, nil, flag.ErrHelp
		}
		return options{}, nil, misuseError{i18n.Errorf("opción no válida para %q: %s", c.usage(), c.allowed())}
	}
	if slices.Contains(c.flags, flagDays) && (o.days < 1 || o.days > maximumDays) {
		return options{}, nil, misuseError{i18n.Errorf("--days debe estar entre 1 y %d", maximumDays)}
	}
	if set.NArg() != len(c.params) {
		return options{}, nil, c.wrongArguments(set.Args())
	}
	return o, set.Args(), nil
}

func (c command) flagSet(o *options) *flag.FlagSet {
	set := flag.NewFlagSet("usage", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	for _, f := range c.flags {
		switch f {
		case flagJSON:
			set.BoolVar(&o.json, string(f), false, "")
		case flagDetails:
			set.BoolVar(&o.details, string(f), false, "")
		case flagFresh:
			set.BoolVar(&o.fresh, string(f), false, "")
		case flagRetry:
			set.BoolVar(&o.retry, string(f), false, "")
		case flagDays:
			set.IntVar(&o.days, string(f), c.days, "")
		}
	}
	return set
}

func (c command) wrongArguments(args []string) error {
	if c.name == "" {
		if _, _, err := match(args); err == nil {
			return misuseError{i18n.Errorf("escribe el comando antes de las opciones: usage %s ...", args[0])}
		}
	}
	return misuseError{i18n.Errorf("uso: %s", c.usage())}
}

func (c command) allowed() error {
	var labels []string
	for _, f := range flagHelp {
		if slices.Contains(c.flags, f.name) {
			labels = append(labels, f.label)
		}
	}
	if len(labels) == 0 {
		return i18n.Errorf("no admite opciones")
	}
	return i18n.Errorf("admite: %s", strings.Join(labels, ", "))
}

func (c command) usage() string {
	return strings.Join(append(strings.Fields("usage "+c.name), c.params...), " ")
}

func helpText(language i18n.Language) string {
	var b strings.Builder
	b.WriteString(language.Text("usage muestra el uso de Claude, Codex y Antigravity.\n\n"))
	for _, c := range commands() {
		fmt.Fprintf(&b, "  %-*s %s\n", helpColumn, c.usage(), language.Text(c.summary))
	}
	b.WriteString(language.Text("\nOpciones:\n"))
	for _, f := range flagHelp {
		fmt.Fprintf(&b, "  %-*s%s (%s)\n", helpColumn, f.label, language.Text(f.summary), strings.Join(commandsWith(f.name), ", "))
	}
	return b.String()
}

func commandsWith(f flagName) []string {
	var out []string
	for _, c := range commands() {
		if slices.Contains(c.flags, f) {
			out = append(out, c.usage())
		}
	}
	return out
}
