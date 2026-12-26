package go_requests

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// RequestOption is an option for one request.
type RequestOption interface{ applyToRequest(*call) }

// SessionOption is an option for a session.
type SessionOption interface{ applyToSession(*sessionConfig) }

// Option works for one request and for a session. In a session it is the default for all requests. The options of a
// request come after the options of the session, and the last one wins.
type Option interface {
	RequestOption
	SessionOption
}

type requestOption func(*call)

func (o requestOption) applyToRequest(c *call) { o(c) }

type sessionOption func(*sessionConfig)

func (o sessionOption) applyToSession(s *sessionConfig) { o(s) }

type option func(*call)

func (o option) applyToRequest(c *call)          { o(c) }
func (o option) applyToSession(s *sessionConfig) { o(&s.defaults) }

// WithHeader sets a header. It replaces the old values. Without a value it removes the header.
//
// If a redirect goes to another scheme, host or port, we don't send secret headers. These are Authorization, Cookie and
// all headers with a word like key, token, secret or auth in the name, for example X-Api-Key.
func WithHeader(key string, values ...string) Option {
	return option(func(c *call) { c.setHeader(key, values) })
}

// WithHeaders sets many headers at once. See WithHeader.
func WithHeaders(headers http.Header) Option {
	return option(func(c *call) {
		for key, values := range headers {
			c.setHeader(key, values)
		}
	})
}

func (c *call) setHeader(key string, values []string) {
	key = http.CanonicalHeaderKey(key)
	if key == "Content-Type" {
		c.keepContentType = len(values) > 0
	}
	if len(values) == 0 {
		delete(c.header, key)
		return
	}
	c.header[key] = append([]string(nil), values...)
}

// WithParam sets a query parameter. It replaces the old values. Without a value it removes the parameter. If the URL
// already has a query, the parameters are added to it.
func WithParam(key string, values ...string) Option {
	return option(func(c *call) { c.setParam(key, values) })
}

// WithParams sets many query parameters at once. See WithParam.
func WithParams(params url.Values) Option {
	return option(func(c *call) {
		for key, values := range params {
			c.setParam(key, values)
		}
	})
}

func (c *call) setParam(key string, values []string) {
	if len(values) == 0 {
		delete(c.params, key)
		return
	}
	c.params[key] = append([]string(nil), values...)
}

// WithBasicAuth sends a user name and a password. The user name can't have a colon in it.
func WithBasicAuth(username, password string) Option {
	if strings.Contains(username, ":") {
		return invalidOption("the user name for basic auth contains a colon")
	}
	return WithHeader("Authorization", NewAuthorization().Basic(username, password).String())
}

// WithBearerToken sends a token. An empty token is an error, so you notice if you forgot to set it.
func WithBearerToken(token string) Option {
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return invalidOption("the bearer token is empty or contains white space")
	}
	return WithHeader("Authorization", NewAuthorization().Bearer(token).String())
}

// invalidOption returns an option that stops the request with an error.
func invalidOption(reason string) Option {
	return option(func(c *call) { c.fail(errors.New(reason)) })
}

// WithTimeout sets the timeout for one try. It includes reading the body. A retry gets the same timeout again. To limit
// everything together, use the context. The default is 30 seconds if the context has no deadline. Use 0 for no timeout.
func WithTimeout(timeout time.Duration) Option {
	if timeout <= 0 {
		timeout = -1
	}
	return option(func(c *call) { c.timeout = timeout })
}

// WithRetry tries the request again if it fails. See RetryPolicy for the rules.
func WithRetry(policy RetryPolicy) Option {
	return option(func(c *call) { c.retry = policy })
}

// WithMaxResponseSize sets the max size of the response body. For gzip we count the unzipped size. A bigger body fails
// with ErrResponseTooLarge. The default is 100 MiB. WithOutput has no default limit, because it does not keep the body in
// memory. Use 0 for no limit.
func WithMaxResponseSize(size int64) Option {
	if size <= 0 {
		size = -1
	}
	return option(func(c *call) { c.limit = size })
}

// WithoutRedirects does not follow redirects. You get the redirect as the response.
func WithoutRedirects() Option {
	return option(func(c *call) { c.noRedirects = true })
}

// WithJSON sends v as JSON.
func WithJSON(v interface{}) RequestOption {
	body, err := json.Marshal(v)
	return requestOption(func(c *call) {
		if err != nil {
			c.fail(fmt.Errorf("unable to encode the request body: %w", err))
			return
		}
		c.setBody(bytesSource(body), "application/json")
	})
}

// WithBody sends the data from a reader. You have to close the reader yourself. If contentType is empty, we don't send a
// Content-Type header. Don't change the data right after the call. If the server answers early, net/http may still be
// sending it.
//
// For a retry we have to read the body again. This works with *bytes.Reader, *bytes.Buffer, *strings.Reader,
// *io.SectionReader and *os.File. With other readers there are no retries, and you can use the option only once. A
// redirect that needs the body again is then an error.
func WithBody(body io.Reader, contentType string) RequestOption {
	content := readerSource(body) // do it now, because many requests can share this option
	return requestOption(func(c *call) { c.setBody(content, contentType) })
}

// WithForm sends a form. With WithFile, the values are sent together with the files.
func WithForm(values url.Values) RequestOption {
	return requestOption(func(c *call) { c.form = values })
}

// WithFile uploads a file. You can use it more than once. We read the file while we send it, so big files are fine. You
// have to close the reader yourself. See WithBody for retries.
func WithFile(field, name string, content io.Reader) RequestOption {
	upload := file{field: field, name: name, content: readerSource(content)}
	return requestOption(func(c *call) { c.files = append(c.files, upload) })
}

// WithCookie sends a cookie with this request only.
func WithCookie(cookie *http.Cookie) RequestOption {
	return requestOption(func(c *call) {
		if cookie != nil {
			c.cookies = append(c.cookies, cookie)
		}
	})
}

// WithOutput writes the body to w and does not keep it in memory. Use it for big downloads. It only writes the body if
// the status is 2xx. Other bodies stay in the Response, so you don't save an error page by mistake. If the download
// stops in the middle, w has only a part of the data.
//
// The default timeout of 30 seconds is also for downloads. Use WithTimeout if you need more time.
func WithOutput(w io.Writer) RequestOption {
	return requestOption(func(c *call) { c.output = w })
}

func (c *call) setBody(body source, contentType string) {
	if c.hasBody {
		c.fail(errors.New("the request has more than one body"))
		return
	}
	c.body, c.contentType, c.hasBody = body, contentType, true
}

func (c *call) fail(err error) {
	if c.err == nil {
		c.err = err
	}
}

// WithHTTPClient uses your own http.Client. The session works with a copy of it. WithMaxIdleConnections and
// WithTLSConfig don't work with it. If your client has no cookie jar, the session adds one.
func WithHTTPClient(client *http.Client) SessionOption {
	return sessionOption(func(s *sessionConfig) { s.client = client })
}

// WithCookieJar uses your own cookie jar. Use nil to turn cookies off.
//
// The default jar sends a cookie only to the host that set it. To share cookies between subdomains, use a cookiejar.Jar
// with the list from golang.org/x/net/publicsuffix.
func WithCookieJar(jar http.CookieJar) SessionOption {
	return sessionOption(func(s *sessionConfig) { s.jar, s.hasJar = jar, true })
}

// WithMaxIdleConnections sets how many open connections we keep for each host. The default is 100. If you send more
// requests than this to one host at the same time, use a bigger number. If it is too small, we have to open new
// connections all the time, and that is slow. With HTTP/2, one connection is enough. A negative number means no limit.
func WithMaxIdleConnections(perHost int) SessionOption {
	return sessionOption(func(s *sessionConfig) { s.maxIdlePerHost = perHost })
}

// WithInsecureRedirects allows redirects from https to http. Without it you get ErrInsecureRedirect. We still don't send
// secrets to the http address. If the redirect needs the request body again, it is still an error.
func WithInsecureRedirects() SessionOption {
	return sessionOption(func(s *sessionConfig) { s.allowPlain = true })
}

// WithTLSConfig sets the TLS config. Use it for your own CA or for a client certificate.
func WithTLSConfig(config *tls.Config) SessionOption {
	return sessionOption(func(s *sessionConfig) { s.tls = config })
}
