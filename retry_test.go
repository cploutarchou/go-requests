package go_requests

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

var quick = RetryPolicy{MaxRetries: 3, MinWait: time.Millisecond, MaxWait: 5 * time.Millisecond}

// newFlakyServer returns the status for the first requests. After that it works. It also counts the requests.
func newFlakyServer(t *testing.T, failures int64, status int, header http.Header) (string, *int64) {
	t.Helper()
	var requests int64
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt64(&requests, 1) <= failures {
			for key, values := range header {
				w.Header()[key] = values
			}
			w.WriteHeader(status)
			return
		}
		_, _ = io.Copy(w, r.Body)
	})
	return server.URL, &requests
}

func TestRetry_Rules(t *testing.T) {
	put := func(s *Session, url string) (*Response, error) { return s.Put(ctx, url, WithJSON("again")) }
	get := func(s *Session, url string) (*Response, error) { return s.Get(ctx, url) }
	tests := map[string]struct {
		status   int
		send     func(*Session, string) (*Response, error)
		requests int64
	}{
		"503":                  {503, get, 3},
		"429":                  {429, get, 3},
		"put with a body":      {502, put, 3},
		"404 is final":         {404, get, 1},
		"501 is final":         {501, get, 1},
		"post is not repeated": {503, func(s *Session, url string) (*Response, error) { return s.Post(ctx, url) }, 1},
		"post with a key": {503, func(s *Session, url string) (*Response, error) {
			return s.Post(ctx, url, WithHeader("Idempotency-Key", "1"))
		}, 3},
		"post with an old key": {503, func(s *Session, url string) (*Response, error) {
			return s.Post(ctx, url, WithHeader("X-Idempotency-Key", "1"))
		}, 3},
		"body we can read only once": {503, func(s *Session, url string) (*Response, error) {
			return s.Put(ctx, url, WithBody(io.LimitReader(strings.NewReader("once"), 10), ""))
		}, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			url, requests := newFlakyServer(t, 2, tt.status, nil)
			res, err := tt.send(NewSession(WithRetry(quick)), url)
			if err != nil {
				t.Fatal(err)
			}
			if got := atomic.LoadInt64(requests); got != tt.requests {
				t.Errorf("sent %d requests, want %d", got, tt.requests)
			}
			if tt.requests == 1 && res.StatusCode() != tt.status {
				t.Errorf("status = %d, want the %d of the server", res.StatusCode(), tt.status)
			}
			if name == "put with a body" && res.String() != `"again"` {
				t.Errorf("body of the last try = %q", res)
			}
		})
	}
}

func TestRetry_ReturnsLastResponse(t *testing.T) {
	url, requests := newFlakyServer(t, 100, 503, nil)
	res, err := Get(ctx, url, WithRetry(quick))
	if err != nil || res.StatusCode() != 503 || atomic.LoadInt64(requests) != 4 {
		t.Errorf("got %v, %v after %d requests, want the 503 after 4", res, err, atomic.LoadInt64(requests))
	}
	url, requests = newFlakyServer(t, 100, 503, nil)
	if _, err := Get(ctx, url); err != nil || atomic.LoadInt64(requests) != 1 {
		t.Errorf("a request without a policy was sent %d times, %v", atomic.LoadInt64(requests), err)
	}
}

func TestRetry_ConnectionErrors(t *testing.T) {
	for name, fail := range map[string]func(http.ResponseWriter, *http.Request){
		"timeout": func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
		"broken connection": func(w http.ResponseWriter, _ *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		},
		"broken body": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "part")
		},
	} {
		t.Run(name, func(t *testing.T) {
			var requests int64
			server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
				if atomic.AddInt64(&requests, 1) == 1 {
					fail(w, r)
					return
				}
				_, _ = io.WriteString(w, "fine")
			})
			res, err := Get(ctx, server.URL, WithRetry(quick), WithTimeout(200*time.Millisecond))
			if err != nil || res.String() != "fine" {
				t.Errorf("got %v, %v", res, err)
			}
		})
	}
}

func TestRetry_NotForBadRequests(t *testing.T) {
	slow := RetryPolicy{MaxRetries: 5, MinWait: time.Hour, MaxWait: time.Hour}
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for name, options := range map[string][]RequestOption{
		"http://[::1":         nil,
		"example.com/no-http": nil,
		"http://127.0.0.1:1/": {WithHeader("Host", "a b")},
		"http://127.0.0.1:2/": {WithHeader("X-Bad", "line\nbreak")},
	} {
		start := time.Now()
		if _, err := Get(short, name, append(options, WithRetry(slow))...); err == nil || time.Since(start) > time.Second {
			t.Errorf("%s: error = %v after %v, want it at once", name, err, time.Since(start))
		}
	}
}

func TestRetry_NotForStoppedRedirect(t *testing.T) {
	refused := errors.New("not there")
	requests := 0
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Redirect(w, r, "/next", http.StatusFound)
	})
	own := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return refused }}
	_, err := NewSession(WithHTTPClient(own), WithRetry(quick)).Get(ctx, server.URL)
	if !errors.Is(err, refused) || requests != 1 {
		t.Errorf("error = %v after %d requests, want our own error after 1 request", err, requests)
	}
}

func TestRetry_OutputIsWrittenOnce(t *testing.T) {
	var requests int64
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt64(&requests, 1)
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "part")
	})
	var out strings.Builder
	_, err := Get(ctx, server.URL, WithRetry(quick), WithOutput(&out))
	if !errors.Is(err, io.ErrUnexpectedEOF) || out.String() != "part" || atomic.LoadInt64(&requests) != 1 {
		t.Errorf("output = %q after %d requests, %v", out.String(), atomic.LoadInt64(&requests), err)
	}
}

func TestRetry_CookiesAreSentOnce(t *testing.T) {
	var last string
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "id", Value: "1"})
			return
		}
		last = r.Header.Get("Cookie")
		w.WriteHeader(503)
	})
	session := NewSession(WithRetry(quick))
	for _, path := range []string{"/login", "/"} {
		if _, err := session.Get(ctx, server.URL+path); err != nil {
			t.Fatal(err)
		}
	}
	if last != "id=1" {
		t.Errorf("cookies of the last try = %q", last)
	}
}

func TestRetry_RetryAfter(t *testing.T) {
	patient := RetryPolicy{MaxRetries: 1, MinWait: time.Nanosecond, MaxWait: 2 * time.Second}
	url, _ := newFlakyServer(t, 1, 429, http.Header{"Retry-After": {"1"}})
	start := time.Now()
	if res, err := Get(ctx, url, WithRetry(patient)); err != nil || res.StatusCode() != 200 {
		t.Fatalf("got %v, %v", res, err)
	}
	if waited := time.Since(start); waited < time.Second {
		t.Errorf("waited only %v, want 1s", waited)
	}

	url, requests := newFlakyServer(t, 1, 429, http.Header{"Retry-After": {"3600"}})
	if res, err := Get(ctx, url, WithRetry(patient)); err != nil || res.StatusCode() != 429 || atomic.LoadInt64(requests) != 1 {
		t.Errorf("got %v, %v after %d requests, want the 429 at once", res, err, atomic.LoadInt64(requests))
	}
}

func TestRetry_Context(t *testing.T) {
	slow := RetryPolicy{MaxRetries: 5, MaxWait: time.Hour}
	url, requests := newFlakyServer(t, 100, 503, http.Header{"Retry-After": {"60"}})

	limited, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res, err := Get(limited, url, WithRetry(slow))
	if err != nil || res.StatusCode() != 503 || atomic.LoadInt64(requests) != 1 {
		t.Errorf("got %v, %v, want the 503 at once, there is no time to wait", res, err)
	}

	canceled, cancel := context.WithCancel(ctx)
	time.AfterFunc(50*time.Millisecond, cancel)
	if _, err := Get(canceled, url, WithRetry(slow)); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestRetryPolicy_Wait(t *testing.T) {
	policy := RetryPolicy{MinWait: 10 * time.Millisecond, MaxWait: 50 * time.Millisecond}
	for retries, most := range []time.Duration{10, 20, 40, 50, 50} {
		most *= time.Millisecond
		for i := 0; i < 200; i++ {
			if wait, ok := policy.wait(retries, nil); !ok || wait < 0 || wait > most {
				t.Fatalf("wait(%d) = %v, %v, want at most %v", retries, wait, ok, most)
			}
		}
	}
	if wait, ok := (RetryPolicy{}).wait(1000, nil); !ok || wait > defaultMaxWait {
		t.Errorf("wait(1000) = %v, %v", wait, ok)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		value string
		want  time.Duration
		ok    bool
	}{
		{"", 0, false},
		{"120", 2 * time.Minute, true},
		{"0", 0, true},
		{"-5", -5 * time.Second, false},
		{"4294967295", math.MaxInt64, true},
		{"99999999999999999999", math.MaxInt64, true},
		{"-99999999999999999999", 0, false},
		{"soon", 0, false},
		{"Fri, 02 Jan 2026 03:05:05 GMT", time.Minute, true},
		{"Fri, 02 Jan 2026 03:00:00 GMT", 0, true},
	}
	for _, tt := range tests {
		if got, ok := parseRetryAfter(tt.value, now); ok != tt.ok || ok && got != tt.want {
			t.Errorf("parseRetryAfter(%q) = %v, %v, want %v, %v", tt.value, got, ok, tt.want, tt.ok)
		}
	}
}

func TestRetryPolicy_BigNumbers(t *testing.T) {
	for _, policy := range []RetryPolicy{
		{MinWait: math.MaxInt64, MaxWait: math.MaxInt64},
		{MinWait: math.MaxInt64/2 + 1, MaxWait: math.MaxInt64},
		{MinWait: 1, MaxWait: 1},
	} {
		for _, retries := range []int{0, 1, 5, 100} {
			if wait, ok := policy.wait(retries, nil); !ok || wait < 0 || wait > policy.MaxWait {
				t.Errorf("%+v.wait(%d) = %v, %v", policy, retries, wait, ok)
			}
		}
	}
}

type fullDisk struct{ writes int }

func (d *fullDisk) Write([]byte) (int, error) {
	d.writes++
	return 0, errors.New("no space left")
}

func TestRetry_NotIfOutputFails(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "content") })
	disk := &fullDisk{}
	if _, err := Get(ctx, server.URL, WithOutput(disk), WithRetry(quick)); err == nil || disk.writes != 1 {
		t.Errorf("error = %v after %d writes, want an error after 1 write", err, disk.writes)
	}
}

func TestRetry_RetryAfterTooLong(t *testing.T) {
	url, requests := newFlakyServer(t, 1, 503, http.Header{"Retry-After": {"4294967295"}})
	short, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if res, err := Get(short, url, WithRetry(quick)); err != nil || res.StatusCode() != 503 || *requests != 1 {
		t.Errorf("got %v, %v after %d requests, want the 503 at once", res, err, *requests)
	}
}
