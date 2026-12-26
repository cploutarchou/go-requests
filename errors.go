package go_requests

import (
	"errors"
	"net/url"
	"strings"
)

// ErrorContentType is the error type for content type errors
type ErrorContentType error

var (
	// ErrUnsupportedContentType means that Response.Unmarshal can't read this content type.
	ErrUnsupportedContentType = errors.New("unsupported content type")
	// ErrNoContentType means that the response has no Content-Type header.
	ErrNoContentType = errors.New("no content type")
	// ErrResponseTooLarge means that the response body is too big. See WithMaxResponseSize.
	ErrResponseTooLarge = errors.New("response body exceeds the limit")
	// ErrTooManyRedirects means that we stopped after 10 redirects.
	ErrTooManyRedirects = errors.New("stopped after 10 redirects")
	// ErrInsecureRedirect means that a redirect goes from https to http, where other people on the network can read
	// everything. WithInsecureRedirects and clients from NewBuilder allow it, but not if we have to send the body again.
	ErrInsecureRedirect = errors.New("refused a redirect from https to http")

	errBodyUsedUp = errors.New("a redirect asks for the request body again, but it can be read only once")
)

// HTTPError is the error from Response.RaiseForStatus for a 4xx or 5xx status.
type HTTPError struct {
	// Response is the full response with its body.
	Response *Response
}

// Error returns a text like "GET https://example.com/items?page=xxxxx: 404 Not Found". It hides passwords and query
// values, so you can log it.
func (e *HTTPError) Error() string {
	return e.Response.method + " " + redactURL(e.Response.URL()) + ": " + e.Response.status
}

// UnsupportedContentType is the error type for unsupported content type errors. It is returned when the content type is not supported by the library.
// It returns ErrUnsupportedContentType.
func UnsupportedContentType() ErrorContentType { return ErrUnsupportedContentType }

// NoContentType is the error type for no content type errors. It is returned when the content type is not set.
// It returns ErrNoContentType.
func NoContentType() ErrorContentType { return ErrNoContentType }

// hidden is what we show instead of a secret. URL.Redacted in net/url uses the same text.
const hidden = "xxxxx"

// redactError hides secrets in the errors of net/http. These errors show the full URL with all tokens, and people log
// them. We change a copy, because a transport can return the same error again.
func redactError(err error) error {
	original, ok := err.(*url.Error)
	if !ok || original == nil {
		return err
	}
	clean := *original
	clean.URL = redactURL(clean.URL)
	clean.Err = redactError(clean.Err) // there can be another URL inside, for example from a token request
	if clean.Err == nil {
		return &clean
	}
	switch reason := clean.Err.Error(); {
	case clean.Op == "parse":
		// The text can show a part of the URL. For "http://user:pass/word@host", Go thinks that "pass" is the port.
		if first, last := strings.IndexByte(reason, '"'), strings.LastIndexByte(reason, '"'); first < last {
			clean.Err = errors.New(reason[:first+1] + hidden + reason[last:])
		}
	case clean.URL == hidden && strings.HasPrefix(reason, "unsupported protocol scheme"):
		clean.Err = errors.New("unsupported protocol scheme") // the rest can be a user name
	case strings.HasPrefix(reason, "failed to parse Location header"):
		clean.Err = errors.New("failed to parse Location header") // the rest shows the header
	}
	return &clean
}

// redactURL hides the user, the password and the query values. It also removes the part after #.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		// We don't know where the secrets are in a broken URL, so we hide all of it.
		return hidden
	}
	if u.Opaque != "" {
		return hidden // for example "user:password@host" without http://
	}
	if u.User != nil {
		u.User = url.User(hidden)
	}
	if u.RawQuery != "" {
		pairs := strings.Split(u.RawQuery, "&")
		for i, pair := range pairs {
			if key, _, ok := strings.Cut(pair, "="); ok {
				pairs[i] = key + "=" + hidden
			} else if pair != "" {
				pairs[i] = hidden
			}
		}
		u.RawQuery = strings.Join(pairs, "&")
	}
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}
