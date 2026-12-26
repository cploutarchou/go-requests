package go_requests

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxPrealloc is the most memory we reserve before the body arrives. The server tells us the size, so we can't trust it.
const maxPrealloc = 8 << 20

// call holds everything we need to send one request. The options fill it in.
type call struct {
	client *http.Client
	method string
	url    string
	header http.Header
	// query is the encoded form of params. NewBuilder clients set it directly.
	query   string
	params  url.Values
	cookies []*http.Cookie

	body    source
	hasBody bool // set by WithBody and WithJSON
	form    url.Values
	files   []file
	// contentType is the type of the body. We don't use it if the caller set a Content-Type for this request.
	contentType     string
	keepContentType bool

	timeout      time.Duration // for one try, 0 or less means no timeout
	limit        int64         // max size of the response body, 0 or less means no limit
	defaultLimit bool          // this is our own limit, so it does not count for the output
	retry        RetryPolicy
	noRedirects  bool
	unzip        bool // the caller asked for gzip, so net/http does not unzip the body
	output       io.Writer

	err   error // first mistake in the options
	final bool  // don't try again
}

// do sends the request. It tries again if the policy allows it.
func (c *call) do(ctx context.Context) (*Response, error) {
	for retries := 0; ; retries++ {
		res, err := c.send(ctx)
		if retries >= c.retry.MaxRetries || !c.canRepeat() || !isTransient(ctx, res, err) {
			return res, err
		}
		wait, ok := c.retry.wait(retries, res)
		if deadline, limited := ctx.Deadline(); !ok || limited && time.Until(deadline) <= wait {
			// There is no time for another try, so return what we have.
			return res, err
		}
		if err := pause(ctx, wait); err != nil {
			return nil, fmt.Errorf("stopped waiting to retry: %w", err)
		}
	}
}

// send tries the request once and reads the whole response.
func (c *call) send(ctx context.Context) (*Response, error) {
	if c.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}
	req, err := c.newRequest(ctx)
	if err != nil {
		c.final = true
		return nil, fmt.Errorf("unable to create request: %w", redactError(err))
	}
	client := c.client
	if c.noRedirects {
		once := *client
		once.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		client = &once
	}
	start := time.Now()
	raw, err := client.Do(req)
	if err != nil {
		c.final = raw != nil // we get both only if CheckRedirect said no
		return nil, redactError(err)
	}
	defer func() { _ = raw.Body.Close() }()
	if req.Body != nil && req.GetBody == nil && raw.Header.Get("Location") != "" &&
		(raw.StatusCode == http.StatusTemporaryRedirect || raw.StatusCode == http.StatusPermanentRedirect) {
		if err := checkUnfollowed(client, req, raw); err != nil {
			return nil, err
		}
	}
	res := newResponse(req, raw, time.Since(start))
	res.limit = c.limit
	if err := c.readBody(raw, res); err != nil {
		return nil, fmt.Errorf("unable to read response body: %w", err)
	}
	return res, nil
}

// checkUnfollowed handles a 307 or 308 that net/http did not follow, because it can't read the body again. net/http just
// returns the redirect. That looks like a success, but the upload is lost, so we return an error. It is only fine if
// CheckRedirect wants the redirect itself. net/http does not ask it in this case, so we do.
func checkUnfollowed(client *http.Client, req *http.Request, redirect *http.Response) error {
	target, err := req.URL.Parse(redirect.Header.Get("Location"))
	if err != nil {
		return errors.New("failed to parse Location header")
	}
	next := req.Clone(req.Context())
	next.URL, next.Response = target, redirect
	if err := client.CheckRedirect(next, []*http.Request{req}); err == http.ErrUseLastResponse {
		return nil
	} else if err != nil {
		return err
	}
	return errBodyUsedUp
}

// readBody reads the body into the response, or writes it to the output.
func (c *call) readBody(raw *http.Response, res *Response) error {
	if c.method == http.MethodHead || raw.StatusCode == http.StatusNoContent || raw.StatusCode == http.StatusNotModified {
		// These never have a body. They can still have a Content-Length, and then net/http fails with HTTP/2.
		return nil
	}
	var (
		body io.Reader = raw.Body
		err  error
	)
	if c.unzip && raw.StatusCode != http.StatusPartialContent { // we can't unzip only a part
		if body, err = decompress(raw); err != nil {
			return err
		}
	}
	size := raw.ContentLength
	toOutput := c.output != nil && res.statusCode/100 == 2
	if c.limit > 0 && !(toOutput && c.defaultLimit) {
		if size > c.limit {
			return fmt.Errorf("%w of %d bytes", ErrResponseTooLarge, c.limit)
		}
		body = &limitedReader{reader: body, limit: c.limit, left: c.limit}
	}
	if toOutput {
		source := &sourceReader{Reader: body}
		written, err := io.Copy(c.output, source)
		c.final = written > 0 || !source.failed // if we can't write, a retry does not help
		return err
	}
	res.body, err = readAll(body, size)
	return err
}

// newRequest builds the http.Request for one try.
func (c *call) newRequest(ctx context.Context) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, c.method, c.url, nil)
	if err != nil {
		return nil, err
	}
	// Add our params after the query of the URL. Don't encode the old query again, that would break signed URLs.
	req.URL.RawQuery = escapeQuery(req.URL.RawQuery)
	if c.query != "" && req.URL.RawQuery != "" {
		req.URL.RawQuery += "&" + c.query
	} else if c.query != "" {
		req.URL.RawQuery = c.query
	}
	req.Header = c.header
	if c.retry.MaxRetries > 0 {
		// http.Client adds the cookies from the jar here. Without a copy, a retry would send them twice.
		req.Header = c.header.Clone()
	}
	// net/http ignores the Host header. It uses req.Host.
	if host := req.Header.Get("Host"); !isHost(host) {
		return nil, errors.New("invalid Host header")
	} else if host != "" {
		req.Host = host
	}
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	c.body.attach(req)
	// Sometimes the server closes an idle connection just when we use it again. net/http then repeats a GET, but not a
	// PUT or DELETE. This header tells it that they are safe to repeat too. The header is empty, so it is never sent.
	// Other transports may not know this trick, so we only do it for http.Transport.
	if _, ok := c.client.Transport.(*http.Transport); ok && (c.method == http.MethodPut || c.method == http.MethodDelete) {
		if _, set := req.Header["Idempotency-Key"]; !set {
			req.Header["Idempotency-Key"] = nil
		}
	}
	return req, nil
}

// escapeQuery encodes characters that are not allowed in a query, like spaces. net/http does not do this, and servers
// reject such a query. Everything else stays the same.
func escapeQuery(query string) string {
	const hex = "0123456789ABCDEF"
	var escaped strings.Builder
	for i := 0; i < len(query); i++ {
		if b := query[i]; b <= ' ' || b >= 0x7f || strings.IndexByte("\"<>\\^`{|}", b) >= 0 {
			escaped.WriteByte('%')
			escaped.WriteByte(hex[b>>4])
			escaped.WriteByte(hex[b&15])
		} else {
			escaped.WriteByte(b)
		}
	}
	return escaped.String()
}

// isHost checks that a host has only allowed characters. If not, net/http sends an empty host and says nothing.
func isHost(host string) bool {
	for i := 0; i < len(host); i++ {
		b := host[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b >= 0x80 ||
			strings.IndexByte("!$%&'()*+,-.:;=[]_~", b) >= 0) {
			return false
		}
	}
	return true
}

// sourceReader remembers if a read failed.
type sourceReader struct {
	io.Reader
	failed bool
}

func (r *sourceReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.failed = r.failed || err != nil && err != io.EOF
	return n, err
}

// limitedReader returns ErrResponseTooLarge if there is more data than the limit. io.LimitReader just stops without an
// error.
type limitedReader struct {
	reader      io.Reader
	limit, left int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if int64(len(p))-1 > l.left {
		p = p[:l.left+1] // one extra byte tells us that there is more
	}
	n, err := l.reader.Read(p)
	if int64(n) > l.left {
		n, err = int(l.left), fmt.Errorf("%w of %d bytes", ErrResponseTooLarge, l.limit)
	}
	l.left -= int64(n)
	return n, err
}

// decompress unzips a gzip body. net/http does this for us, but not if the caller sets Accept-Encoding. We remove the
// headers of the zipped body, like net/http does.
func decompress(raw *http.Response) (io.Reader, error) {
	if raw.Uncompressed || !isGzip(raw.Header) {
		return raw.Body, nil
	}
	reader, err := gzip.NewReader(raw.Body)
	if errors.Is(err, io.EOF) {
		return http.NoBody, nil // empty body
	}
	if err != nil {
		return nil, err
	}
	raw.Header.Del("Content-Encoding")
	raw.Header.Del("Content-Length")
	raw.ContentLength, raw.Uncompressed = -1, true
	return reader, nil
}

func isGzip(header http.Header) bool {
	return strings.EqualFold(header.Get("Content-Encoding"), "gzip")
}

// readAll reads the whole body. If we know the size, we use one buffer of that size.
func readAll(body io.Reader, size int64) ([]byte, error) {
	if size <= 0 {
		return io.ReadAll(body)
	}
	if size > maxPrealloc {
		size = maxPrealloc
	}
	var buffer bytes.Buffer
	// Leave some space for the last read, so the buffer does not have to grow.
	buffer.Grow(int(size) + bytes.MinRead)
	_, err := buffer.ReadFrom(body)
	return buffer.Bytes(), err
}
