package logging

import (
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"

	log "github.com/sirupsen/logrus"
)

// Stream is one of the two places Output writes, and whether it's the systemd journal.
type Stream struct {
	Writer  io.Writer
	Journal bool
}

// StandardStreams returns standard output and standard error, each marked as the journal when
// it's the stream systemd names in JOURNAL_STREAM.
func StandardStreams() (stdout, stderr Stream) {
	journal := os.Getenv("JOURNAL_STREAM")
	return Stream{os.Stdout, IsJournal(os.Stdout, journal)}, Stream{os.Stderr, IsJournal(os.Stderr, journal)}
}

// IsJournal reports whether f is the stream journalStream identifies, as systemd writes it in
// JOURNAL_STREAM: the device and inode numbers, separated by a colon. A process that inherited
// the variable but writes somewhere else, such as a pipe, doesn't match.
func IsJournal(f *os.File, journalStream string) bool {
	var dev, ino uint64
	if _, err := fmt.Sscanf(journalStream, "%d:%d", &dev, &ino); err != nil {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && uint64(stat.Dev) == dev && uint64(stat.Ino) == ino
}

// Output writes each entry to stdout, or to stderr for warnings and errors, in one write, so lines
// from GoBGP's goroutines never interleave with ours.
type Output struct {
	mu     sync.Mutex
	format Format
	stdout Stream
	stderr Stream
}

func NewOutput(format Format, stdout, stderr Stream) *Output {
	return &Output{format: format, stdout: stdout, stderr: stderr}
}

// Use sends everything logger logs through o, and nowhere else.
func (o *Output) Use(logger *log.Logger) {
	logger.SetOutput(io.Discard)
	logger.SetFormatter(silent{})
	logger.ReplaceHooks(log.LevelHooks{})
	logger.AddHook(o)
}

func (o *Output) Levels() []log.Level {
	return log.AllLevels
}

func (o *Output) Fire(entry *log.Entry) error {
	stream := o.stdout
	if entry.Level <= log.WarnLevel {
		stream = o.stderr
	}
	line := render(o.format, stream.Journal, entry)

	o.mu.Lock()
	defer o.mu.Unlock()
	_, err := stream.Writer.Write(line)
	return err
}

// silent stands in for logrus's own formatter, whose output Use discards.
type silent struct{}

func (silent) Format(*log.Entry) ([]byte, error) {
	return nil, nil
}
