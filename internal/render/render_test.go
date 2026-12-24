package render

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/aalvaropc/usage-desk/internal/history"
	"github.com/aalvaropc/usage-desk/internal/i18n"
	"github.com/aalvaropc/usage-desk/internal/quota"
	"github.com/aalvaropc/usage-desk/internal/report"
)

var (
	lima = time.FixedZone("-05", -5*3600)
	now  = time.Date(2026, 11, 30, 23, 56, 0, 0, lima)
)

func claudeSource() quota.Source {
	week := time.Date(2026, 12, 4, 7, 0, 0, 0, lima)
	return quota.Source{ID: "claude:1", Vendor: quota.Claude, Name: "Claude principal", Plan: "Max", Command: "claude", Status: quota.StatusOK, FetchedAt: now, Windows: []quota.Window{
		{Used: 11, ResetsAt: time.Date(2026, 12, 1, 3, 50, 0, 0, lima), Duration: quota.FiveHours},
		{Used: 48, ResetsAt: week, Duration: quota.Week},
		{Used: 82, ResetsAt: week, Duration: quota.Week, Model: "Fable"},
	}}
}

func codexSource() quota.Source {
	return quota.Source{
		ID: "codex", Vendor: quota.Codex, Name: "Codex", Plan: "Plus", Command: "codex", Status: quota.StatusOK, FetchedAt: now,
		Credits: []quota.Credit{{ExpiresAt: time.Date(2026, 12, 12, 16, 42, 0, 0, lima)}, {ExpiresAt: time.Date(2026, 12, 26, 0, 13, 0, 0, lima)}},
		Windows: []quota.Window{
			{Used: 82, ResetsAt: now.Add(2 * time.Hour), Duration: quota.FiveHours},
			{Used: 35, ResetsAt: time.Date(2026, 12, 6, 23, 13, 0, 0, lima), Duration: quota.Week},
		},
	}
}

func antigravitySource() quota.Source {
	return quota.Source{
		ID: "antigravity:claude/gpt", Vendor: quota.Antigravity, Name: "Antigravity Claude/GPT", Command: "agy", Status: quota.StatusOK, FetchedAt: now.Add(-40 * time.Second), Models: []string{"Claude Opus 5.5"},
		Windows: []quota.Window{
			{Used: 99, ResetsAt: time.Date(2026, 12, 3, 3, 40, 0, 0, lima), Duration: quota.Week},
			{Duration: quota.FiveHours},
		},
	}
}

func untouchedSource() quota.Source {
	return quota.Source{ID: "antigravity:gemini", Vendor: quota.Antigravity, Name: "Antigravity Gemini", Status: quota.StatusOK, FetchedAt: now, Command: "agy", Windows: []quota.Window{{Duration: quota.Week}, {Duration: quota.FiveHours}}}
}

func everySource() []quota.Source {
	pending := quota.Source{ID: "claude:2", Vendor: quota.Claude, Name: "Claude otra", Status: quota.StatusUnconfigured, Message: "sin iniciar"}
	return []quota.Source{claudeSource(), pending, codexSource(), antigravitySource()}
}

func limits(t *testing.T, style Style, sources ...quota.Source) string {
	t.Helper()
	var b bytes.Buffer
	if err := (Text{Style: style, Language: i18n.Spanish}).Limits(&b, report.NewLimits(sources, now)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func lineWith(t *testing.T, out string, texts ...string) string {
	t.Helper()
	for _, l := range strings.Split(out, "\n") {
		if containsAll(l, texts) {
			return l
		}
	}
	t.Fatalf("%q not found in:\n%s", texts, out)
	return ""
}

func containsAll(line string, texts []string) bool {
	for _, text := range texts {
		if !strings.Contains(line, text) {
			return false
		}
	}
	return true
}

func TestLimitsShowWhatIsLeftAndWhenItRenews(t *testing.T) {
	out := limits(t, Style{}, everySource()...)
	lineWith(t, out, "CLAUDE principal · Max", "disponible")
	lineWith(t, out, "  Semana ", "52%", "en 3 d 7 h", "vie 4 dic 07:00", "alcanza")
	lineWith(t, out, "Sesión (5 h)", "89%", "mañana 03:50", "en 3 h 54 min")
	lineWith(t, out, "Semana Fable", "18%", "no alcanza")
	if strings.Contains(out, "48%") {
		t.Error("used percentage must not be mixed with what is left")
	}
	if strings.Contains(out, "\x1b[") {
		t.Error("color must be off")
	}
}

func TestSummaryUsesPlainGroups(t *testing.T) {
	out := limits(t, Style{}, append(everySource(), untouchedSource())...)
	lineWith(t, out, "USA AHORA", "Claude principal", "52% de la semana", "→ claude")
	lineWith(t, out, "EN RESERVA", "Codex", "18% de las 5 h", "se renueva mañana 01:56")
	lineWith(t, out, "EN RESERVA", "Antigravity Gemini", "queda 100% de la semana, sin empezar")
	lineWith(t, out, "EVITA", "Antigravity Claude/GPT", "1% de la semana", "jue 3 dic 03:40")
	lineWith(t, out, "OJO", "Fable", "18% de la semana")
}

func TestSummaryNamesTheRightPeriodForModelLimits(t *testing.T) {
	s := codexSource()
	s.Windows = append(s.Windows, quota.Window{Model: "Spark", Used: 95, ResetsAt: now.Add(time.Hour), Duration: quota.FiveHours})
	lineWith(t, limits(t, Style{}, s), "OJO", "Spark en Codex", "5% de las 5 h")
}

func TestSummaryWarnsAboutQuotaThatExpires(t *testing.T) {
	s := claudeSource()
	s.Windows = []quota.Window{{Used: 40, ResetsAt: now.Add(3 * time.Hour), Duration: quota.Week}}
	lineWith(t, limits(t, Style{}, s), "USA AHORA", "queda 60% de la semana y se pierde mañana 02:56")
}

func TestSummaryWithoutUsableSourceSaysSo(t *testing.T) {
	out := limits(t, Style{}, quota.Source{Name: "Codex", Status: quota.StatusError, Message: "no está instalado"})
	lineWith(t, out, "USA AHORA", "ninguna")
	lineWith(t, out, "CODEX", "no disponible")
}

func TestLimitsShowStateOfEachSource(t *testing.T) {
	out := limits(t, Style{}, everySource()...)
	lineWith(t, out, "CODEX · Plus", "poco margen")
	lineWith(t, out, "ANTIGRAVITY Claude/GPT", "casi agotado")
	if l := lineWith(t, out, "CLAUDE otra", "por configurar"); strings.Contains(l, "%") {
		t.Errorf("unavailable source shows numbers: %q", l)
	}
}

func TestLimitsDescribeEveryPeriod(t *testing.T) {
	s := codexSource()
	s.Windows = []quota.Window{{Used: 10, ResetsAt: now.Add(100 * time.Hour), Duration: 30 * 24 * time.Hour}, {Used: 1, Duration: 36 * time.Hour}, {Used: 1, Name: "monthly"}, {Used: 1, Duration: 24 * time.Hour}}
	out := limits(t, Style{}, s)
	lineWith(t, out, "USA AHORA", "90% de 30 días")
	for _, label := range []string{"  30 días ", "  36 horas ", "  monthly ", "  1 día "} {
		lineWith(t, out, label)
	}
}

func TestLimitsTellUnstartedFromUnknownReset(t *testing.T) {
	lineWith(t, limits(t, Style{}, antigravitySource()), "5 horas", "100%", "sin empezar")
	s := claudeSource()
	s.Windows = []quota.Window{{Used: 50, Duration: quota.Week}}
	lineWith(t, limits(t, Style{}, s), "  Semana ", "50%", "sin fecha")
}

func TestLimitsTellAlmostNothingFromNothing(t *testing.T) {
	s := antigravitySource()
	s.Windows[0].Used = 99.6
	lineWith(t, limits(t, Style{}, s), "  Semana ", "<1%")
	s.Windows[0].Used = 100
	if l := lineWith(t, limits(t, Style{}, s), "ANTIGRAVITY", "agotado"); strings.Contains(l, "casi") {
		t.Errorf("header = %q", l)
	}
}

func TestLimitsDescribeFreeResets(t *testing.T) {
	cases := map[string][]quota.Credit{
		"+ 2 reinicios gratis, el primero vence sáb 12 dic 16:42": codexSource().Credits,
		"+ 1 reinicio gratis, vence sáb 12 dic 16:42":             codexSource().Credits[:1],
		"+ 1 reinicio gratis":                                     {{}},
	}
	for want, credits := range cases {
		s := codexSource()
		s.Credits = credits
		if l := lineWith(t, limits(t, Style{}, s), "gratis"); strings.TrimSpace(l) != want {
			t.Errorf("credits = %q, want %q", l, want)
		}
	}
	s := codexSource()
	s.Credits = codexSource().Credits[:1]
	var b bytes.Buffer
	if err := (Text{}).Limits(&b, report.NewLimits([]quota.Source{s}, now)); err != nil {
		t.Fatal(err)
	}
	lineWith(t, b.String(), "+ 1 free reset, expires Sat 12 Dec 16:42")
}

func TestLimitsColorFollowsWhatIsLeft(t *testing.T) {
	out := limits(t, Style{Color: true}, everySource()...)
	for label, code := range map[string]string{"Sesión (5 h)": "32", "Semana Fable": "33"} {
		if l := lineWith(t, out, label); !strings.Contains(l, "\x1b["+code+"m█") {
			t.Errorf("%s = %q", label, l)
		}
	}
}

func TestDetailsAddModelsAndPace(t *testing.T) {
	if strings.Contains(limits(t, Style{}, everySource()...), "Claude Opus 5.5") {
		t.Error("models must be hidden by default")
	}
	out := limits(t, Style{Details: true}, everySource()...)
	lineWith(t, out, "Claude Opus 5.5")
	lineWith(t, out, "  Semana ", "0,9x")
}

func TestLimitsShowAgeOnceAndOnlyWhenItMatters(t *testing.T) {
	out := limits(t, Style{}, everySource()...)
	if strings.Count(out, "hace 40 s") != 1 || !strings.Contains(strings.SplitN(out, "\n", 2)[0], "hace 40 s") {
		t.Errorf("out = %s", out)
	}
	s := codexSource()
	s.FetchedAt = now.Add(-12 * time.Second)
	if out := limits(t, Style{}, s); strings.Contains(out, "hace") {
		t.Errorf("out = %s", out)
	}
}

func TestLimitsMarkStaleData(t *testing.T) {
	s := claudeSource()
	s.Stale, s.Message, s.FetchedAt = true, "falló", now.Add(-2*time.Hour)
	lineWith(t, limits(t, Style{}, s), "falló", "hace 2 h")
}

func TestLimitsListShortWindowFirstWithoutChangingTheInput(t *testing.T) {
	s := antigravitySource()
	out := limits(t, Style{}, s)
	if strings.Index(out, "  5 horas") > strings.Index(out, "  Semana") {
		t.Errorf("out = %s", out)
	}
	if s.Windows[0].Duration != quota.Week {
		t.Error("the input must not be reordered")
	}
}

func activity() history.Log {
	account := history.AccountRef{ID: "A"}
	return history.Log{
		Gaps: map[quota.Vendor]history.Gap{quota.Codex: {Unidentified: 3, Unreadable: 1}},
		Events: []history.Event{
			{Vendor: quota.Claude, Account: account, Model: "claude-opus-5-5", Project: "~/github/app", Output: 1_500_000, Input: 10, CacheRead: 90},
			{Vendor: quota.Claude, Account: account, Model: "claude-opus-5-5", Project: "~/github/app", Output: 500_000, CacheRead: 100, Subagent: true},
			{Vendor: quota.Claude, Account: history.AccountRef{ID: "f00dbabe", Foreign: true}, Model: "m"},
			{Vendor: quota.Claude, Model: "m"},
			{Vendor: quota.Codex, Model: "gpt-6.2-sol", Effort: "high", Project: "~/github/app", Output: 2_000, Input: 50, CacheRead: 50},
			{Vendor: quota.Antigravity, Model: "gemini-4-neon", Project: "?", Output: 900},
		},
	}
}

func models(t *testing.T, log history.Log) string {
	t.Helper()
	var b bytes.Buffer
	if err := (Text{Language: i18n.Spanish}).Models(&b, report.NewModels(log, map[string]string{"A": "principal"}, 7)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func projects(t *testing.T, log history.Log) string {
	t.Helper()
	var b bytes.Buffer
	if err := (Text{Language: i18n.Spanish}).Projects(&b, report.NewProjects(log, 7)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestModelsAreGroupedByAccount(t *testing.T) {
	out := models(t, activity())
	lineWith(t, out, "CLAUDE principal")
	lineWith(t, out, "CLAUDE otra cuenta (f00d)")
	lineWith(t, out, "CLAUDE sin atribuir")
	lineWith(t, out, "claude-opus-5-5", "2,0 M", "95%")
	lineWith(t, out, "gpt-6.2-sol (high)")
	lineWith(t, out, "3 registros sin identificar, 1 archivos ilegibles")
	if l := lineWith(t, out, "gemini-4-neon", "900"); strings.Contains(l, "%") {
		t.Errorf("gemini = %q", l)
	}
}

func TestProjectsShowShareAndSubagents(t *testing.T) {
	lineWith(t, projects(t, activity()), "~/github/app", "50%")
}

func TestEmptyHistorySaysSo(t *testing.T) {
	lineWith(t, models(t, history.Log{}), "No hay actividad")
	lineWith(t, projects(t, history.Log{}), "No hay actividad")
}

func TestUntrustedTextCannotControlTheTerminal(t *testing.T) {
	log := history.Log{Events: []history.Event{{Vendor: quota.Codex, Project: "a\x1b[2J\nb", Model: "m\x1b]0;x\a"}}}
	s := codexSource()
	s.Name, s.Plan, s.Message, s.Stale, s.Models = "Codex\x1b[1m", "P\x1b[1m", "x\x1b[1m", true, []string{"m\x1b[1m"}
	for _, out := range []string{projects(t, log), models(t, log), limits(t, Style{Details: true}, s)} {
		if strings.ContainsAny(out, "\x1b\a") {
			t.Errorf("out = %q", out)
		}
	}
}

func TestLongNamesKeepColumnsAligned(t *testing.T) {
	log := history.Log{Events: []history.Event{{Vendor: quota.Codex, Model: strings.Repeat("m", 60)}, {Vendor: quota.Codex, Model: "short"}}}
	out := models(t, log)
	long, short := lineWith(t, out, "mmm…"), lineWith(t, out, "short")
	if len([]rune(long)) != len([]rune(short)) {
		t.Fatalf("misaligned:\n%s\n%s", long, short)
	}
}

func TestTrendDrawsOneCellPerDay(t *testing.T) {
	rate := 24.0
	row := report.TrendRow{Name: "Codex", Days: []report.TrendDay{{Day: "2026-11-28", Used: 5}, {Day: "2026-11-30", Used: 80}}, Rate: &rate}
	var b bytes.Buffer
	if err := (Text{Language: i18n.Spanish}).Trend(&b, report.Trend{At: now, Days: 4, Rows: []report.TrendRow{row}}); err != nil {
		t.Fatal(err)
	}
	lineWith(t, b.String(), "Codex", "·▁·▇", "80%", "+24,0 puntos/día")
	b.Reset()
	if err := (Text{Language: i18n.Spanish}).Trend(&b, report.Trend{At: now, Days: 4}); err != nil {
		t.Fatal(err)
	}
	lineWith(t, b.String(), "Aún no hay lecturas")
}

func TestQuantity(t *testing.T) {
	for n, want := range map[int64]string{900: "900", 9_999: "9999", 12_345: "12,3 k", 2_000_000: "2,0 M", 3_500_000_000: "3,5 mil M"} {
		if got := (locale{language: i18n.Spanish}).quantity(n); got != want {
			t.Errorf("quantity(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestBar(t *testing.T) {
	for left, want := range map[float64]int{0: 0, 0.4: 1, 14: 1, 46: 5, 100: 10} {
		if got := strings.Count(bar(left), "█"); got != want {
			t.Errorf("bar(%v) = %d cells, want %d", left, got, want)
		}
	}
}

func TestJSONIsVersionedAndStructured(t *testing.T) {
	var b bytes.Buffer
	if err := (JSON{}).Limits(&b, report.NewLimits(everySource(), now)); err != nil {
		t.Fatal(err)
	}
	var got limitsDTO
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Version != schemaVersion || got.Sources[0].Windows[1].Pace == nil || got.Sources[0].Windows[1].Left != 52 {
		t.Errorf("json = %s", b.String())
	}
	if got.Ranking[0].Source != "claude:1" || got.Avoid[0].Source != "antigravity:claude/gpt" || got.Models[0].Key != "weekly:Fable" {
		t.Errorf("json = %s", b.String())
	}
}

func TestJSONListsAreNeverNull(t *testing.T) {
	var b bytes.Buffer
	log := history.Log{}
	for _, err := range []error{
		JSON{}.Limits(&b, report.NewLimits([]quota.Source{{ID: "x"}}, now)),
		JSON{}.Models(&b, report.NewModels(log, nil, 7)),
		JSON{}.Projects(&b, report.NewProjects(log, 7)),
		JSON{}.Trend(&b, report.Trend{}),
		JSON{}.Doctor(&b, report.Doctor{}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(b.String(), "null") {
		t.Fatalf("json = %s", b.String())
	}
}

func TestRefreshingSnapshotNeverRecommendsStaleQuota(t *testing.T) {
	s := claudeSource()
	s.Stale = true
	s.Message = "refreshing in the background"
	r := report.NewLimits([]quota.Source{s}, now)
	r.Refreshing = true
	var b bytes.Buffer
	if err := (Text{}).Limits(&b, r); err != nil {
		t.Fatal(err)
	}
	lineWith(t, b.String(), "REFRESHING", "last reading")
	if strings.Contains(b.String(), "USE NOW") || strings.Contains(b.String(), "not enough") || strings.Contains(b.String(), "none: all") {
		t.Fatal(b.String())
	}
	b.Reset()
	if err := (JSON{}).Limits(&b, r); err != nil {
		t.Fatal(err)
	}
	var dto limitsDTO
	if err := json.Unmarshal(b.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	if !dto.Refreshing || len(dto.Ranking) != 0 || len(dto.Suggestions) != 0 || dto.Sources[0].Windows[0].Pace != nil {
		t.Fatal(b.String())
	}
}

func TestAvoidIncludesActiveFreeResetCreditsAndOmitsExpired(t *testing.T) {
	s := codexSource()
	s.Windows = []quota.Window{
		{Used: 32, ResetsAt: now.Add(2 * time.Hour), Duration: quota.FiveHours},
		{Used: 100, ResetsAt: now.Add(61 * time.Hour), Duration: quota.Week},
	}
	s.Credits = []quota.Credit{
		{ExpiresAt: now.Add(-time.Hour)},
		{ExpiresAt: time.Date(2026, 12, 26, 0, 13, 0, 0, lima)},
	}
	out := limits(t, Style{}, s)
	lineWith(t, out, "EVITA", "Codex", "1 reinicio gratis, vence sáb 26 dic 00:13")
	lineWith(t, out, "+ 1 reinicio gratis, vence sáb 26 dic 00:13")
	var b bytes.Buffer
	if err := (JSON{}).Limits(&b, report.NewLimits([]quota.Source{s}, now)); err != nil {
		t.Fatal(err)
	}
	var dto limitsDTO
	if err := json.Unmarshal(b.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	if len(dto.Sources[0].Credits) != 1 || !dto.Sources[0].Credits[0].ExpiresAt.Equal(s.Credits[1].ExpiresAt) {
		t.Fatalf("credits = %+v", dto.Sources[0].Credits)
	}
}

func TestExhaustedWeeklySuppressesPaceOnBlockedWindows(t *testing.T) {
	s := codexSource()
	s.Windows = []quota.Window{
		{Used: 32, ResetsAt: now.Add(2 * time.Hour), Duration: quota.FiveHours},
		{Used: 100, ResetsAt: now.Add(61 * time.Hour), Duration: quota.Week},
	}
	out := limits(t, Style{Details: true}, s)
	for _, label := range []string{"  5 horas ", "  Semana "} {
		l := lineWith(t, out, label)
		if !strings.HasSuffix(strings.TrimSpace(l), noValue) {
			t.Errorf("%s should hide pace: %q", label, l)
		}
	}
	var b bytes.Buffer
	if err := (JSON{}).Limits(&b, report.NewLimits([]quota.Source{s}, now)); err != nil {
		t.Fatal(err)
	}
	var dto limitsDTO
	if err := json.Unmarshal(b.Bytes(), &dto); err != nil {
		t.Fatal(err)
	}
	for _, w := range dto.Sources[0].Windows {
		if w.Pace != nil || w.Outlook != quota.OutlookUnknown {
			t.Errorf("window %s = pace %v outlook %q, want hidden", w.Key, w.Pace, w.Outlook)
		}
	}

	shortOnly := codexSource()
	shortOnly.Windows = []quota.Window{
		{Used: 100, ResetsAt: now.Add(2 * time.Hour), Duration: quota.FiveHours},
		{Used: 30, ResetsAt: now.Add(84 * time.Hour), Duration: quota.Week},
	}
	lineWith(t, limits(t, Style{}, shortOnly), "  Semana ", "alcanza")
}

func TestUntilRoundsHoursForLongDurations(t *testing.T) {
	p := locale{language: i18n.Spanish}
	cases := []struct {
		d    time.Duration
		want string
	}{
		{4*24*time.Hour + 22*time.Hour + 55*time.Minute, "en 4 d 23 h"},
		{24*time.Hour + 16*time.Hour + 57*time.Minute, "en 1 d 17 h"},
		{2*24*time.Hour + 13*time.Hour + 15*time.Minute, "en 2 d 13 h"},
	}
	for _, tc := range cases {
		if got := p.until(tc.d); got != tc.want {
			t.Errorf("until(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestComfortableShortWindowShowsAvailableWhenFreshAndLowWhenStale(t *testing.T) {
	s := claudeSource()
	s.Windows = []quota.Window{
		{Used: 78, ResetsAt: now.Add(45 * time.Minute), Duration: quota.FiveHours},
		{Used: 28, ResetsAt: now.Add(119 * time.Hour), Duration: quota.Week},
	}
	lineWith(t, limits(t, Style{}, s), "CLAUDE principal · Max", "disponible")
	s.Stale, s.Message = true, "falló"
	lineWith(t, limits(t, Style{}, s), "CLAUDE principal · Max", "poco margen")
}
