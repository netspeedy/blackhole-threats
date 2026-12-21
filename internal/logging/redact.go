package logging

import (
	"errors"
	"net/url"
	"strings"
)

const masked = "xxxxx"

// RedactURL is a URL as the log shows it, with the password and every query-string value replaced
// by xxxxx and the parameter names kept. A path without a scheme is returned as it is.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return redactUnparsed(raw)
	}
	if u.Scheme == "" {
		return raw
	}
	u.RawQuery = maskQuery(u.RawQuery)
	return u.Redacted()
}

// RedactURLError masks the URL that an HTTP request's or a URL parser's error quotes. An error that
// wraps one has its text fixed when it's wrapped, so the URL is masked in that text too.
func RedactURLError(err error) error {
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		return err
	}
	raw := urlErr.URL
	urlErr.URL = RedactURL(raw)
	if text := err.Error(); strings.Contains(text, raw) {
		return redactedError{text: strings.ReplaceAll(text, raw, urlErr.URL), err: err}
	}
	return err
}

type redactedError struct {
	text string
	err  error
}

func (e redactedError) Error() string { return e.text }

func (e redactedError) Unwrap() error { return e.err }

func maskQuery(query string) string {
	if query == "" {
		return ""
	}
	params := strings.Split(query, "&")
	for i, param := range params {
		if name, _, ok := strings.Cut(param, "="); ok {
			params[i] = name + "=" + masked
		}
	}
	return strings.Join(params, "&")
}

// redactUnparsed masks a URL that doesn't parse by hand: the password before the host, if there is
// one, and the query.
func redactUnparsed(raw string) string {
	base, query, hasQuery := strings.Cut(raw, "?")
	if scheme, rest, ok := strings.Cut(base, "://"); ok {
		if userinfo, host, ok := strings.Cut(rest, "@"); ok {
			if user, _, ok := strings.Cut(userinfo, ":"); ok {
				base = scheme + "://" + user + ":" + masked + "@" + host
			}
		}
	}
	if hasQuery {
		base += "?" + maskQuery(query)
	}
	return base
}
