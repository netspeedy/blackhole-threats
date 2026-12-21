package logging

import (
	"strings"

	gobgplog "github.com/osrg/gobgp/v3/pkg/log"
	log "github.com/sirupsen/logrus"
)

// GoBGPLogger passes the embedded GoBGP server's lines on with gobgp as the component, keeping
// GoBGP's own messages and fields and mapping its levels onto ours.
type GoBGPLogger struct {
	logger *log.Logger
}

func NewGoBGPLogger(level log.Level, output *Output) *GoBGPLogger {
	logger := log.New()
	output.Use(logger)
	logger.SetLevel(level)

	return &GoBGPLogger{logger: logger}
}

func (l *GoBGPLogger) entry(fields gobgplog.Fields) *log.Entry {
	normalized := make(log.Fields, len(fields)+1)
	for key, value := range fields {
		normalized[strings.ToLower(key)] = value
	}
	normalized[componentKey] = "gobgp"

	return l.logger.WithFields(normalized)
}

func (l *GoBGPLogger) Panic(msg string, fields gobgplog.Fields) {
	l.entry(fields).Panic(msg)
}

func (l *GoBGPLogger) Fatal(msg string, fields gobgplog.Fields) {
	l.entry(fields).Fatal(msg)
}

func (l *GoBGPLogger) Error(msg string, fields gobgplog.Fields) {
	l.entry(fields).Error(msg)
}

func (l *GoBGPLogger) Warn(msg string, fields gobgplog.Fields) {
	l.entry(fields).Warn(msg)
}

func (l *GoBGPLogger) Info(msg string, fields gobgplog.Fields) {
	l.entry(fields).Info(msg)
}

func (l *GoBGPLogger) Debug(msg string, fields gobgplog.Fields) {
	l.entry(fields).Debug(msg)
}

func (l *GoBGPLogger) SetLevel(level gobgplog.LogLevel) {
	l.logger.SetLevel(log.Level(level))
}

func (l *GoBGPLogger) GetLevel() gobgplog.LogLevel {
	return gobgplog.LogLevel(l.logger.GetLevel())
}
