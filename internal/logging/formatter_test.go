package logging

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	gobgplog "github.com/osrg/gobgp/v3/pkg/log"
	log "github.com/sirupsen/logrus"
)

var testTime = time.Date(2026, time.December, 22, 3, 15, 31, 0, time.UTC)

func fire(t *testing.T, o *Output, level log.Level, msg string, entry *log.Entry) {
	t.Helper()
	entry.Time = testTime
	entry.Level = level
	entry.Message = msg
	if err := o.Fire(entry); err != nil {
		t.Fatalf("Fire() error = %v", err)
	}
}

func lines(b *bytes.Buffer) []string {
	return strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
}

// The format contract: the console prefix, the four levels and which stream each goes to,
// multi-line values, JSON, the journal's priority prefix and the start-up block.
func TestConsoleFormatContract(t *testing.T) {
	var stdout, stderr bytes.Buffer
	o := NewOutput(Console, Stream{Writer: &stdout}, Stream{Writer: &stderr})

	fire(t, o, log.InfoLevel, "Refresh finished", With("refresh", "result", "success", "feeds", 6, "prefixes", 14872, "duration", 39*time.Second))
	fire(t, o, log.DebugLevel, "Feed read", With("feed", "feed", "https://example.net/a b.txt"))
	fire(t, o, log.TraceLevel, "Trace", With("feed"))
	fire(t, o, log.WarnLevel, "Feed failed", With("feed", "feed", "drop.txt").WithError(fmt.Errorf(`503 "Service" Unavailable`)))
	fire(t, o, log.ErrorLevel, "Route update failed", With("refresh"))
	fire(t, o, log.FatalLevel, "Config invalid", With("config"))
	fire(t, o, log.PanicLevel, "Panic", With("gobgp"))

	wantStdout := []string{
		"2026-12-22T03:15:31Z INFO  refresh    Refresh finished | result=success feeds=6 prefixes=14872 duration=39s",
		`2026-12-22T03:15:31Z DEBUG feed       Feed read | feed="https://example.net/a b.txt"`,
		"2026-12-22T03:15:31Z DEBUG feed       Trace",
	}
	wantStderr := []string{
		`2026-12-22T03:15:31Z WARN  feed       Feed failed | feed=drop.txt error="503 \"Service\" Unavailable"`,
		"2026-12-22T03:15:31Z ERROR refresh    Route update failed",
		"2026-12-22T03:15:31Z ERROR config     Config invalid",
		"2026-12-22T03:15:31Z ERROR gobgp      Panic",
	}
	if got := lines(&stdout); strings.Join(got, "\n") != strings.Join(wantStdout, "\n") {
		t.Errorf("stdout:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantStdout, "\n"))
	}
	if got := lines(&stderr); strings.Join(got, "\n") != strings.Join(wantStderr, "\n") {
		t.Errorf("stderr:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantStderr, "\n"))
	}
}

func TestMultiLineValuesKeepThePrefixOnEveryLine(t *testing.T) {
	for _, journal := range []bool{false, true} {
		var stderr bytes.Buffer
		o := NewOutput(Console, Stream{Writer: &bytes.Buffer{}}, Stream{Writer: &stderr, Journal: journal})
		fire(t, o, log.ErrorLevel, "Route update failed", With("refresh").WithError(fmt.Errorf("first\nsecond\n\nfourth")))

		prefix := "2026-12-22T03:15:31Z ERROR refresh    "
		if journal {
			prefix = "<3>ERROR refresh    "
		}
		got := lines(&stderr)
		if len(got) != 4 {
			t.Fatalf("journal=%v: %d lines, want 4:\n%s", journal, len(got), stderr.String())
		}
		for _, line := range got {
			if !strings.HasPrefix(line, strings.TrimRight(prefix, " ")) {
				t.Errorf("journal=%v: line %q lacks the prefix %q", journal, line, prefix)
			}
		}
	}
}

func TestJournalModeUsesPrioritiesAndNoTimestamp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	o := NewOutput(Console, Stream{Writer: &stdout, Journal: true}, Stream{Writer: &stderr, Journal: true})
	fire(t, o, log.InfoLevel, "Status", With("server", "state", "serving"))
	fire(t, o, log.DebugLevel, "Feed read", With("feed"))
	fire(t, o, log.WarnLevel, "Feed failed", With("feed"))
	fire(t, o, log.ErrorLevel, "Route update failed", With("refresh"))

	want := "<6>INFO  server     Status | state=serving\n<7>DEBUG feed       Feed read\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	want = "<4>WARN  feed       Feed failed\n<3>ERROR refresh    Route update failed\n"
	if stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}

	// JSON and logfmt keep their time, and take the priority too.
	for _, format := range []Format{JSON, Logfmt} {
		var stdout, stderr bytes.Buffer
		o = NewOutput(format, Stream{Writer: &stdout, Journal: true}, Stream{Writer: &stderr, Journal: true})
		fire(t, o, log.InfoLevel, "Status", With("server"))
		fire(t, o, log.WarnLevel, "Feed failed", With("feed"))
		if !strings.HasPrefix(stdout.String(), "<6>") || !strings.Contains(stdout.String(), "2026-12-22T03:15:31Z") {
			t.Errorf("format %v: stdout = %q, want <6> and the time", format, stdout.String())
		}
		if !strings.HasPrefix(stderr.String(), "<4>") {
			t.Errorf("format %v: stderr = %q, want <4>", format, stderr.String())
		}
	}
}

// A feed URL can carry a password or an API key in its query. Neither may reach the log, in the
// feed field or in the error text of a failed request, which quotes the URL.
func TestURLSecretsAreMasked(t *testing.T) {
	raw := "http://user:hunter2@127.0.0.1:1/drop.txt?key=SECRET&format=json&full"
	_, err := (&http.Client{Timeout: 5 * time.Second}).Get(raw)
	if err == nil {
		t.Fatal("the request to a closed port succeeded")
	}

	var stderr bytes.Buffer
	o := NewOutput(Console, Stream{Writer: &bytes.Buffer{}}, Stream{Writer: &stderr})
	fire(t, o, log.WarnLevel, "Feed failed", With("feed", "feed", RedactURL(raw)).WithError(RedactURLError(fmt.Errorf("read feed: %w", err))))

	out := stderr.String()
	for _, secret := range []string{"hunter2", "SECRET", "json"} {
		if strings.Contains(out, secret) {
			t.Errorf("the log shows %q:\n%s", secret, out)
		}
	}
	if want := "http://user:xxxxx@127.0.0.1:1/drop.txt?key=xxxxx&format=xxxxx&full"; strings.Count(out, want) != 2 {
		t.Errorf("want %s in the feed field and in the error:\n%s", want, out)
	}

	if got := RedactURL("https://user:hunter2@example.net:port/drop.txt?key=SECRET"); strings.Contains(got, "hunter2") || strings.Contains(got, "SECRET") {
		t.Errorf("RedactURL of a URL that doesn't parse = %q, still holding a secret", got)
	}
	if got := RedactURL("/var/lib/blackhole-threats/drop.txt"); got != "/var/lib/blackhole-threats/drop.txt" {
		t.Errorf("RedactURL of a path = %q, want it unchanged", got)
	}
}

func TestIsJournalMatchesTheStreamJournalStreamNames(t *testing.T) {
	dir := t.TempDir()
	journal, err := os.Create(filepath.Join(dir, "journal"))
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	other, err := os.Create(filepath.Join(dir, "other"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()

	info, err := journal.Stat()
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	journalStream := fmt.Sprintf("%d:%d", uint64(stat.Dev), uint64(stat.Ino))

	if !IsJournal(journal, journalStream) {
		t.Errorf("IsJournal(journal, %q) = false, want true", journalStream)
	}
	if IsJournal(other, journalStream) {
		t.Errorf("IsJournal(other, %q) = true, want false", journalStream)
	}
	if IsJournal(journal, "") {
		t.Error(`IsJournal(journal, "") = true, want false`)
	}
}

func TestJSONMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	o := NewOutput(JSON, Stream{Writer: &stdout}, Stream{Writer: &stderr})
	fire(t, o, log.InfoLevel, "Refresh finished", With("refresh", "result", "success", "prefixes", 14872, "duration", 39*time.Second))
	fire(t, o, log.WarnLevel, "Feed failed", With("feed", "feed", "drop.txt").WithError(fmt.Errorf("line one\nline two")))

	want := `{"time":"2026-12-22T03:15:31Z","level":"INFO","component":"refresh","msg":"Refresh finished","result":"success","prefixes":14872,"duration":"39s"}` + "\n"
	if stdout.String() != want {
		t.Errorf("stdout = %s\nwant      %s", stdout.String(), want)
	}
	var warning map[string]any
	if err := json.Unmarshal(stderr.Bytes(), &warning); err != nil {
		t.Fatalf("stderr %q isn't one JSON object: %v", stderr.String(), err)
	}
	if warning["level"] != "WARN" || warning["error"] != "line one\nline two" {
		t.Errorf("warning = %v, want level WARN and the error intact", warning)
	}
}

// Not parallel: it sends the standard logger to buffers.
func TestStartUpBlockReachesTheConsole(t *testing.T) {
	var stdout, stderr bytes.Buffer
	logger := log.StandardLogger()
	out, formatter, hooks := logger.Out, logger.Formatter, logger.Hooks
	o := NewOutput(Console, Stream{Writer: &stdout}, Stream{Writer: &stderr})
	o.Use(logger)
	t.Cleanup(func() {
		logger.SetOutput(out)
		logger.SetFormatter(formatter)
		logger.ReplaceHooks(hooks)
	})

	Started("server", "blackhole-threats 1.2.0 started",
		Setting{Label: "Config", Key: "config", Value: "/etc/blackhole-threats.yaml"},
		Setting{Label: "Refresh", Key: "refresh", Value: 2 * time.Hour, Text: "every 2h"},
		Setting{Label: "Peers", Key: "peers", Value: []string{"10.28.10.1", "fd28::1"}},
	)

	got := lines(&stdout)
	if len(got) != 4 {
		t.Fatalf("stdout has %d lines, want 4:\n%s", len(got), stdout.String())
	}
	for i, want := range []string{
		"INFO  server     blackhole-threats 1.2.0 started",
		"INFO  server       Config:        /etc/blackhole-threats.yaml",
		"INFO  server       Refresh:       every 2h",
		"INFO  server       Peers:         10.28.10.1,fd28::1",
	} {
		if !strings.HasSuffix(got[i], " "+want) || !strings.HasPrefix(got[i], "20") {
			t.Errorf("line %d = %q, want a timestamp then %q", i, got[i], want)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want nothing", stderr.String())
	}

	stdout.Reset()
	o = NewOutput(JSON, Stream{Writer: &stdout}, Stream{Writer: &stderr})
	o.Use(logger)
	Started("server", "blackhole-threats 1.2.0 started", Setting{Label: "Refresh", Key: "refresh", Value: 2 * time.Hour})
	var block map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &block); err != nil {
		t.Fatalf("JSON start-up block %q isn't one object: %v", stdout.String(), err)
	}
	if block["msg"] != "blackhole-threats 1.2.0 started" || block["refresh"] != "2h" {
		t.Errorf("JSON start-up block = %v", block)
	}
}

func TestGoBGPLevelsMapOntoOurs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	l := NewGoBGPLogger(log.DebugLevel, NewOutput(Console, Stream{Writer: &stdout, Journal: true}, Stream{Writer: &stderr, Journal: true}))
	l.Info("Peer Up", gobgplog.Fields{"Topic": "Peer", "Key": "10.28.10.1"})
	l.Warn("Peer Down", gobgplog.Fields{"Topic": "Peer"})
	l.Error("Failed to add Peer", gobgplog.Fields{"Error": fmt.Errorf("refused")})

	if want := "<6>INFO  gobgp      Peer Up | key=10.28.10.1 topic=Peer\n"; stdout.String() != want {
		t.Errorf("stdout = %q, want %q", stdout.String(), want)
	}
	if want := "<4>WARN  gobgp      Peer Down | topic=Peer\n<3>ERROR gobgp      Failed to add Peer | error=refused\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                                     "0ms",
		850 * time.Millisecond:                "850ms",
		999600 * time.Microsecond:             "1s",
		41*time.Second + 300*time.Millisecond: "41s",
		59*time.Second + 600*time.Millisecond: "1m",
		5*time.Minute + 29*time.Second:        "5m29s",
		2 * time.Hour:                         "2h",
		20*time.Hour + 25*time.Minute:         "20h25m",
		76 * time.Hour:                        "3d4h",
	} {
		if got := FormatDuration(d); got != want {
			t.Errorf("FormatDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestParseFormatFallsBackToConsole(t *testing.T) {
	if format, ok := ParseFormat("yaml"); ok || format != Console {
		t.Errorf(`ParseFormat("yaml") = %v, %v, want Console, false`, format, ok)
	}
}
