package go_requests

import (
	"context"
	"crypto/x509"
	"errors"
	"math"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultMinWait = 100 * time.Millisecond
	defaultMaxWait = 10 * time.Second
)

// jitter gives us random wait times. In Go 1.19, math/rand returns the same numbers in every process, so we need our own.
var jitter = struct {
	sync.Mutex
	*rand.Rand
}{Rand: rand.New(rand.NewSource(time.Now().UnixNano()))}

// RetryPolicy says how often we try a failed request again. By default we never do.
//
// We retry after a connection error, a timeout, or one of these statuses: 408, 429, 500, 502, 503, 504. We only do it if
// it is safe to send the request twice. That means GET, HEAD, OPTIONS, PUT and DELETE, or any request with an
// Idempotency-Key header. If we can't read the body again, there is no retry.
//
// The wait time is random, so that many clients don't come back at the same time. If the server sends a Retry-After
// header, we wait that long. After the last try you get the last response or error.
type RetryPolicy struct {
	// MaxRetries is how many times we try again after the first try.
	MaxRetries int
	// MinWait is the longest wait before the first retry. It doubles for every next retry. The default is 100ms.
	MinWait time.Duration
	// MaxWait is the longest wait. If the server wants us to wait longer, we stop. The default is 10s.
	MaxWait time.Duration
}

// wait returns how long to wait before the next try. It returns false if the server wants us to wait too long.
func (p RetryPolicy) wait(retries int, res *Response) (time.Duration, bool) {
	minWait, maxWait := p.MinWait, p.MaxWait
	if minWait <= 0 {
		minWait = defaultMinWait
	}
	if maxWait <= 0 {
		maxWait = defaultMaxWait
	}
	if res != nil {
		if wait, ok := parseRetryAfter(res.header.Get("Retry-After"), time.Now()); ok {
			return wait, wait <= maxWait
		}
	}
	limit := minWait
	for i := 0; i < retries && limit > 0 && limit < maxWait; i++ {
		limit *= 2
	}
	if limit <= 0 || limit > maxWait { // it can be negative after an overflow
		limit = maxWait
	}
	jitter.Lock()
	defer jitter.Unlock()
	return time.Duration(jitter.Int63n(int64(limit))), true
}

// parseRetryAfter reads a Retry-After header. It can be a number of seconds or a date.
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	if value == "" {
		return 0, false
	}
	seconds, err := strconv.ParseInt(value, 10, 64)
	if err == nil || errors.Is(err, strconv.ErrRange) {
		if seconds > math.MaxInt32 {
			return math.MaxInt64, true // too long for a time.Duration
		}
		return time.Duration(seconds) * time.Second, seconds >= 0
	}
	date, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	return nonNegative(date.Sub(now)), true
}

// canRepeat checks if we can safely send the request again.
func (c *call) canRepeat() bool {
	if c.final || c.body.open != nil && !c.body.reopen {
		return false
	}
	switch c.method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPut, http.MethodDelete:
		return true
	default:
		return c.header.Get("Idempotency-Key") != "" || c.header.Get("X-Idempotency-Key") != ""
	}
}

// isTransient checks if it makes sense to try again.
func isTransient(ctx context.Context, res *Response, err error) bool {
	if err == nil {
		switch res.statusCode {
		case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
			http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		default:
			return false
		}
	}
	var (
		unknownAuthority x509.UnknownAuthorityError
		wrongHost        x509.HostnameError
		badCertificate   x509.CertificateInvalidError
	)
	switch {
	case ctx.Err() != nil,
		errors.Is(err, ErrResponseTooLarge),
		errors.As(err, &unknownAuthority), errors.As(err, &wrongHost), errors.As(err, &badCertificate),
		// net/http has no error type for these two.
		strings.Contains(err.Error(), "unsupported protocol scheme"),
		strings.Contains(err.Error(), "invalid header field"):
		return false
	default:
		return true
	}
}

// pause waits. It stops early with an error if the context ends.
func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
