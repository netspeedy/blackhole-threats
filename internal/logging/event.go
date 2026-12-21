package logging

import (
	"fmt"

	log "github.com/sirupsen/logrus"
)

// With starts an entry on the standard logger for component, with fields given as key, value
// pairs, which every format writes in that order. An error added with WithError goes last.
func With(component string, keyValues ...any) *log.Entry {
	fields := log.Fields{componentKey: component}
	order := make([]string, 0, len(keyValues)/2)
	for i := 0; i+1 < len(keyValues); i += 2 {
		key := fmt.Sprint(keyValues[i])
		fields[key] = keyValues[i+1]
		order = append(order, key)
	}
	fields[orderKey] = order
	return log.WithFields(fields)
}

// Setting is one line of a start-up block. The console shows Label and Text, or Value when Text is
// empty; JSON and logfmt write Key and Value.
type Setting struct {
	Label string
	Key   string
	Value any
	Text  string
}

// Started logs a start-up block: the headline, then each setting on a line of its own under it.
// It's one event, so JSON writes it as a single object.
func Started(component, headline string, settings ...Setting) {
	log.WithFields(log.Fields{componentKey: component, settingsKey: settings}).Info(headline)
}
