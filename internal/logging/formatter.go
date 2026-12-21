package logging

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	log "github.com/sirupsen/logrus"
)

// Format is how log lines are written.
type Format int

const (
	Console Format = iota
	JSON
	Logfmt
)

// ParseFormat returns the format a -log-format value names, and false with Console for a name it
// doesn't know.
func ParseFormat(name string) (Format, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "console":
		return Console, true
	case "json":
		return JSON, true
	case "logfmt":
		return Logfmt, true
	default:
		return Console, false
	}
}

const (
	componentKey = "component"
	orderKey     = "logging.order"
	settingsKey  = "logging.settings"

	defaultComponent = "server"
	settingsColumn   = 15
)

type field struct {
	key   string
	value any
}

type event struct {
	time      time.Time
	level     log.Level
	component string
	msg       string
	fields    []field
	settings  []Setting
}

func newEvent(entry *log.Entry) event {
	ev := event{
		time:      entry.Time,
		level:     entry.Level,
		component: defaultComponent,
		msg:       entry.Message,
	}
	if ev.time.IsZero() {
		ev.time = time.Now()
	}
	if component, ok := entry.Data[componentKey].(string); ok && component != "" {
		ev.component = component
	}
	ev.settings, _ = entry.Data[settingsKey].([]Setting)

	seen := map[string]bool{componentKey: true, orderKey: true, settingsKey: true, log.ErrorKey: true}
	order, _ := entry.Data[orderKey].([]string)
	for _, key := range order {
		if value, ok := entry.Data[key]; ok && !seen[key] {
			ev.fields = append(ev.fields, field{key, value})
			seen[key] = true
		}
	}
	var rest []string
	for key := range entry.Data {
		if !seen[key] {
			rest = append(rest, key)
		}
	}
	sort.Strings(rest)
	for _, key := range rest {
		ev.fields = append(ev.fields, field{key, entry.Data[key]})
	}
	if err, ok := entry.Data[log.ErrorKey]; ok {
		ev.fields = append(ev.fields, field{log.ErrorKey, err})
	}
	return ev
}

// levelName folds logrus's seven levels into the four we write. There's no FATAL: the exit code
// says that.
func levelName(level log.Level) string {
	switch {
	case level <= log.ErrorLevel:
		return "ERROR"
	case level == log.WarnLevel:
		return "WARN"
	case level == log.InfoLevel:
		return "INFO"
	default:
		return "DEBUG"
	}
}

// priority is the sd-daemon prefix journald reads a line's priority from.
func priority(level log.Level) int {
	switch {
	case level <= log.ErrorLevel:
		return 3
	case level == log.WarnLevel:
		return 4
	case level == log.InfoLevel:
		return 6
	default:
		return 7
	}
}

// render writes entry in format. In the journal, a JSON or logfmt line keeps its time and gets the
// priority prefix, which the journal strips, so the stored line is unchanged.
func render(format Format, journal bool, entry *log.Entry) []byte {
	ev := newEvent(entry)
	var line []byte
	switch format {
	case JSON:
		line = renderJSON(ev)
	case Logfmt:
		line = renderLogfmt(ev)
	default:
		return renderConsole(ev, journal)
	}
	if journal {
		line = append([]byte(fmt.Sprintf("<%d>", priority(ev.level))), line...)
	}
	return line
}

// renderConsole writes the event as one or more lines, each with the full prefix, so a multi-line
// value or a start-up block never leaves a line without its time, level and component.
func renderConsole(ev event, journal bool) []byte {
	var text strings.Builder
	text.WriteString(ev.msg)
	sep := " | "
	for _, f := range ev.fields {
		text.WriteString(sep)
		sep = " "
		text.WriteString(f.key)
		text.WriteByte('=')
		text.WriteString(quote(textValue(f.value)))
	}
	width := settingsColumn
	for _, s := range ev.settings {
		width = max(width, len(s.Label)+3)
	}
	for _, s := range ev.settings {
		value := s.Text
		if value == "" {
			value = textValue(s.Value)
		}
		fmt.Fprintf(&text, "\n  %-*s%s", width, s.Label+":", value)
	}

	prefix := fmt.Sprintf("%s %-5s %-10s ", ev.time.UTC().Format(time.RFC3339), levelName(ev.level), ev.component)
	if journal {
		prefix = fmt.Sprintf("<%d>%-5s %-10s ", priority(ev.level), levelName(ev.level), ev.component)
	}
	var b bytes.Buffer
	for _, line := range strings.Split(text.String(), "\n") {
		b.WriteString(strings.TrimRight(prefix+line, " "))
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func renderJSON(ev event) []byte {
	var b bytes.Buffer
	b.WriteString(`{"time":`)
	writeJSON(&b, ev.time.UTC().Format(time.RFC3339))
	b.WriteString(`,"level":`)
	writeJSON(&b, levelName(ev.level))
	b.WriteString(`,"component":`)
	writeJSON(&b, ev.component)
	b.WriteString(`,"msg":`)
	writeJSON(&b, ev.msg)
	for _, s := range ev.settings {
		b.WriteByte(',')
		writeJSON(&b, s.Key)
		b.WriteByte(':')
		writeJSON(&b, jsonValue(s.Value))
	}
	for _, f := range ev.fields {
		b.WriteByte(',')
		writeJSON(&b, f.key)
		b.WriteByte(':')
		writeJSON(&b, jsonValue(f.value))
	}
	b.WriteString("}\n")
	return b.Bytes()
}

// renderLogfmt keeps logrus's level names and sorts every field by key, for anything that parses
// that shape.
func renderLogfmt(ev event) []byte {
	values := map[string]any{componentKey: ev.component}
	for _, s := range ev.settings {
		values[s.Key] = s.Value
	}
	for _, f := range ev.fields {
		values[f.key] = f.value
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	var b bytes.Buffer
	fmt.Fprintf(&b, "time=%s level=%s msg=%s", ev.time.UTC().Format(time.RFC3339), ev.level, logfmtValue(ev.msg))
	for _, key := range keys {
		fmt.Fprintf(&b, " %s=%s", key, logfmtValue(textValue(values[key])))
	}
	b.WriteByte('\n')
	return b.Bytes()
}

func logfmtValue(text string) string {
	if strings.ContainsAny(text, " \t\n\r\"'=") {
		return strconv.Quote(text)
	}
	return text
}

// quote double-quotes a console value only when it holds a space, a quote or an equals sign.
func quote(text string) string {
	if !strings.ContainsAny(text, " \"=") {
		return text
	}
	text = strings.ReplaceAll(text, `\`, `\\`)
	return `"` + strings.ReplaceAll(text, `"`, `\"`) + `"`
}

func textValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case time.Duration:
		return FormatDuration(v)
	case time.Time:
		return v.UTC().Format(time.RFC3339)
	case []string:
		return strings.Join(v, ",")
	case error:
		return v.Error()
	case fmt.Stringer:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}

// jsonValue keeps numbers, booleans and lists as JSON has them, and writes everything else the
// way the console does.
func jsonValue(value any) any {
	switch v := value.(type) {
	case nil, string, bool, []string,
		int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return v
	default:
		return textValue(v)
	}
}

func writeJSON(b *bytes.Buffer, value any) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		_ = encoder.Encode(fmt.Sprint(value))
	}
	b.Write(bytes.TrimRight(out.Bytes(), "\n"))
}

// FormatDuration writes d in two units at most, dropping a zero second unit: 850ms, 41s, 5m29s,
// 2h, 20h25m, 3d4h.
func FormatDuration(d time.Duration) string {
	if d < 0 {
		return "-" + FormatDuration(-d)
	}
	if ms := d.Round(time.Millisecond); ms < time.Second {
		return fmt.Sprintf("%dms", ms.Milliseconds())
	}
	if s := d.Round(time.Second); s < time.Minute {
		return fmt.Sprintf("%ds", s/time.Second)
	} else if s < time.Hour {
		return units(int64(s/time.Minute), "m", int64(s%time.Minute/time.Second), "s")
	}
	if m := d.Round(time.Minute); m < 24*time.Hour {
		return units(int64(m/time.Hour), "h", int64(m%time.Hour/time.Minute), "m")
	}
	h := d.Round(time.Hour)
	return units(int64(h/(24*time.Hour)), "d", int64(h%(24*time.Hour)/time.Hour), "h")
}

func units(major int64, majorUnit string, minor int64, minorUnit string) string {
	if minor == 0 {
		return fmt.Sprintf("%d%s", major, majorUnit)
	}
	return fmt.Sprintf("%d%s%d%s", major, majorUnit, minor, minorUnit)
}
