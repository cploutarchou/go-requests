package go_requests

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	defaultSessionTimeout = 30 * time.Second
	defaultConnectTimeout = 10 * time.Second
	// defaultSessionIdleConnections is enough for many requests at the same time.
	defaultSessionIdleConnections = 100
	// defaultMaxResponseSize protects us from responses that never end, and from small gzip files that unzip to gigabytes.
	defaultMaxResponseSize = 100 << 20
)

// Session keeps cookies and default options for many requests. It works like Session in Python's requests:
//
//	session := requests.NewSession(
//		requests.WithBearerToken(token),
//		requests.WithRetry(requests.RetryPolicy{MaxRetries: 3}),
//	)
//	res, err := session.Get(ctx, "https://api.example.com/items", requests.WithParam("page", "2"))
//
// You can use a Session from many goroutines. You can't change it after you create it. Sessions with the same connection
// settings share their connections, but not their cookies.
type Session struct {
	client   *http.Client
	defaults call
}

// sessionConfig holds the options of NewSession.
type sessionConfig struct {
	defaults       call
	client         *http.Client
	jar            http.CookieJar
	hasJar         bool
	maxIdlePerHost int
	allowPlain     bool // allow redirects from https to http
	tls            *tls.Config
}

// NewSession creates a session. Options like WithHeader are the default for all its requests. If an option is wrong, all
// requests of the session return the error.
func NewSession(options ...SessionOption) *Session {
	config := sessionConfig{defaults: call{header: make(http.Header), params: make(url.Values)}}
	for _, o := range options {
		if o != nil {
			o.applyToSession(&config)
		}
	}
	pool := poolConfig{connectTimeout: defaultConnectTimeout, maxIdlePerHost: config.maxIdlePerHost}
	if pool.maxIdlePerHost == 0 {
		pool.maxIdlePerHost = defaultSessionIdleConnections
	}
	var client http.Client
	if config.client != nil {
		client = *config.client
	} else if config.tls != nil {
		client.Transport = newTransport(pool, config.tls)
	} else {
		client.Transport = sharedTransport(pool)
	}
	client.CheckRedirect = keepCredentials(client.CheckRedirect, config.allowPlain)
	if config.hasJar {
		client.Jar = config.jar
	} else if client.Jar == nil {
		client.Jar = newHostJar()
	}
	return &Session{client: &client, defaults: config.defaults}
}

// Request sends a request. Get, Post and the others are shortcuts for it.
//
// A 4xx or 5xx status is not an error. Use Response.RaiseForStatus to check it.
func (s *Session) Request(ctx context.Context, method, url string, options ...RequestOption) (*Response, error) {
	if ctx == nil {
		return nil, errors.New("unable to create request: the context is nil")
	}
	c := s.defaults
	c.client, c.method, c.url = s.client, method, url
	c.header, c.params = s.defaults.header.Clone(), cloneValues(s.defaults.params)
	c.keepContentType = false // the type of the body wins over the session default
	for _, o := range options {
		if o != nil {
			o.applyToRequest(&c)
		}
	}
	if err := c.prepare(ctx); err != nil {
		return nil, err
	}
	return c.do(ctx)
}

// prepare builds the query, the body and the limits from the options.
func (c *call) prepare(ctx context.Context) error {
	if c.hasBody && (c.form != nil || c.files != nil) {
		c.fail(errors.New("the request has more than one body"))
	}
	if c.err != nil {
		return c.err
	}
	c.query = c.params.Encode()
	if c.files != nil {
		var err error
		if c.body, c.contentType, err = multipartSource(c.form, c.files); err != nil {
			return err
		}
		c.keepContentType = false // this header needs the boundary of the form
	} else if c.form != nil {
		c.body, c.contentType = bytesSource([]byte(c.form.Encode())), "application/x-www-form-urlencoded"
	}
	if c.contentType != "" && !c.keepContentType {
		c.header.Set("Content-Type", c.contentType)
	}
	c.unzip = strings.Contains(strings.ToLower(strings.Join(c.header.Values("Accept-Encoding"), ",")), "gzip")
	if _, limited := ctx.Deadline(); c.timeout == 0 && !limited {
		c.timeout = defaultSessionTimeout
	}
	if c.limit == 0 {
		c.limit, c.defaultLimit = defaultMaxResponseSize, true
	}
	return nil
}

// Get sends a GET request.
func (s *Session) Get(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return s.Request(ctx, http.MethodGet, url, options...)
}

// Head sends a HEAD request.
func (s *Session) Head(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return s.Request(ctx, http.MethodHead, url, options...)
}

// Options sends an OPTIONS request.
func (s *Session) Options(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return s.Request(ctx, http.MethodOptions, url, options...)
}

// Post sends a POST request.
func (s *Session) Post(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return s.Request(ctx, http.MethodPost, url, options...)
}

// Put sends a PUT request.
func (s *Session) Put(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return s.Request(ctx, http.MethodPut, url, options...)
}

// Patch sends a PATCH request.
func (s *Session) Patch(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return s.Request(ctx, http.MethodPatch, url, options...)
}

// Delete sends a DELETE request.
func (s *Session) Delete(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return s.Request(ctx, http.MethodDelete, url, options...)
}

// CloseIdleConnections closes the connections that are not in use. Other sessions with the same settings use the same
// connections, so it closes them for those too. You can still use the sessions after this.
func (s *Session) CloseIdleConnections() {
	s.client.CloseIdleConnections()
}

var (
	sharedOnce sync.Once
	shared     *Session
)

// sharedSession is the session for Get, Post and the other functions. It has no cookies, because the whole program uses
// it.
func sharedSession() *Session {
	sharedOnce.Do(func() { shared = NewSession(WithCookieJar(nil)) })
	return shared
}

// Request sends one request without a session. All these requests share their connections, but no cookies.
func Request(ctx context.Context, method, url string, options ...RequestOption) (*Response, error) {
	return sharedSession().Request(ctx, method, url, options...)
}

// Get sends a GET request. See Request.
func Get(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return Request(ctx, http.MethodGet, url, options...)
}

// Head sends a HEAD request. See Request.
func Head(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return Request(ctx, http.MethodHead, url, options...)
}

// Options sends an OPTIONS request. See Request.
func Options(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return Request(ctx, http.MethodOptions, url, options...)
}

// Post sends a POST request. See Request.
func Post(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return Request(ctx, http.MethodPost, url, options...)
}

// Put sends a PUT request. See Request.
func Put(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return Request(ctx, http.MethodPut, url, options...)
}

// Patch sends a PATCH request. See Request.
func Patch(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return Request(ctx, http.MethodPatch, url, options...)
}

// Delete sends a DELETE request. See Request.
func Delete(ctx context.Context, url string, options ...RequestOption) (*Response, error) {
	return Request(ctx, http.MethodDelete, url, options...)
}
