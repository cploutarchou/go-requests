package go_requests

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSession_Methods(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) { w.Header().Set("X-Method", r.Method) })
	type send func(context.Context, string, ...RequestOption) (*Response, error)
	session := NewSession()
	tests := map[string][]send{
		http.MethodGet:     {session.Get, Get},
		http.MethodHead:    {session.Head, Head},
		http.MethodOptions: {session.Options, Options},
		http.MethodPost:    {session.Post, Post},
		http.MethodPut:     {session.Put, Put},
		http.MethodPatch:   {session.Patch, Patch},
		http.MethodDelete:  {session.Delete, Delete},
	}
	for method, sends := range tests {
		for i, send := range sends {
			res, err := send(ctx, server.URL)
			if err != nil {
				t.Fatalf("%s %d: %v", method, i, err)
			}
			if got := res.Header().Get("X-Method"); got != method {
				t.Errorf("%s %d arrived as %s", method, i, got)
			}
		}
	}
}

func TestSession_DefaultsAndOverrides(t *testing.T) {
	server := newServer(t, echo)
	session := NewSession(
		WithHeader("X-Keep", "session"), WithHeader("X-Replace", "session"), WithHeader("x-remove", "session"),
		WithParam("keep", "1"), WithParam("replace", "1", "2"), WithParam("remove", "1"),
	)

	res, err := session.Get(ctx, server.URL+"/?z=0",
		WithHeaders(http.Header{"x-replace": {"a", "b"}}), WithHeader("X-Remove"),
		WithParams(url.Values{"replace": {"3"}, "new": {"x y"}}), WithParam("remove"),
		nil,
	)
	got := decodeEcho(t, res, err)
	if want := "z=0&keep=1&new=x+y&replace=3"; got.Query != want {
		t.Errorf("query = %q, want %q", got.Query, want)
	}
	if got.Headers.Get("X-Keep") != "session" || !reflect.DeepEqual(got.Headers["X-Replace"], []string{"a", "b"}) {
		t.Errorf("headers = %v", got.Headers)
	}
	if _, ok := got.Headers["X-Remove"]; ok {
		t.Error("X-Remove was sent, but the request removed it")
	}

	res, err = session.Get(ctx, server.URL)
	got = decodeEcho(t, res, err)
	if want := "keep=1&remove=1&replace=1&replace=2"; got.Query != want {
		t.Errorf("the options of one request changed the session: query = %q, want %q", got.Query, want)
	}
	if got.Headers.Get("X-Replace") != "session" || got.Headers.Get("X-Remove") != "session" {
		t.Errorf("the options of one request changed the session: headers = %v", got.Headers)
	}
}

func TestSession_Auth(t *testing.T) {
	server := newServer(t, echo)
	session := NewSession(WithBasicAuth("user", "pä:ss"))

	res, err := session.Get(ctx, server.URL)
	if got, want := decodeEcho(t, res, err).Headers.Get("Authorization"), "Basic dXNlcjpww6Q6c3M="; got != want {
		t.Errorf("Authorization = %q, want %q", got, want)
	}
	res, err = session.Get(ctx, server.URL, WithBearerToken("abc"))
	if got := decodeEcho(t, res, err).Headers.Get("Authorization"); got != "Bearer abc" {
		t.Errorf("Authorization = %q, want the token of the request", got)
	}
}

func TestSession_WrongOptions(t *testing.T) {
	server := newServer(t, func(http.ResponseWriter, *http.Request) { t.Error("the request was sent") })
	tests := map[string][]RequestOption{
		"value that is not json": {WithJSON(math.Inf(1))},
		"json and form":          {WithJSON(1), WithForm(url.Values{"a": {"1"}})},
		"json and body":          {WithJSON(1), WithBody(strings.NewReader("x"), "")},
		"body and file":          {WithFile("f", "n", strings.NewReader("x")), WithBody(strings.NewReader("x"), "")},
		"empty token":            {WithBearerToken("")},
		"token with a line end":  {WithBearerToken("abc\n")},
		"user name with a colon": {WithBasicAuth("user:name", "x")},
		"host with a path":       {WithHeader("Host", "example.com/x")},
	}
	for name, options := range tests {
		if _, err := Post(ctx, server.URL, options...); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	//lint:ignore SA1012 we test this mistake
	if _, err := Get(nil, server.URL); err == nil { //nolint:staticcheck
		t.Error("nil context: no error")
	}
}

func TestSession_Timeouts(t *testing.T) {
	server := newStalledServer(t)
	short, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	tests := map[string]func() error{
		"session":        func() error { _, err := NewSession(WithTimeout(30*time.Millisecond)).Get(ctx, server.URL); return err },
		"request":        func() error { _, err := Get(ctx, server.URL, WithTimeout(30*time.Millisecond)); return err },
		"context":        func() error { _, err := Get(short, server.URL); return err },
		"context is all": func() error { _, err := Get(short, server.URL, WithTimeout(0)); return err },
	}
	for name, send := range tests {
		if err := send(); !isTimeout(err) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: error = %v, want a timeout", name, err)
		}
	}
}

func TestCall_Defaults(t *testing.T) {
	limited, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	tests := map[string]struct {
		ctx     context.Context
		options []Option
		timeout time.Duration
		limit   int64
	}{
		"nothing set":     {ctx, nil, 30 * time.Second, 100 << 20},
		"context limited": {limited, nil, 0, 100 << 20},
		"own values":      {limited, []Option{WithTimeout(time.Second), WithMaxResponseSize(5)}, time.Second, 5},
		"no limits":       {ctx, []Option{WithTimeout(0), WithMaxResponseSize(0)}, -1, -1},
	}
	for name, tt := range tests {
		c := call{header: http.Header{}, params: url.Values{}}
		for _, o := range tt.options {
			o.applyToRequest(&c)
		}
		if err := c.prepare(tt.ctx); err != nil {
			t.Fatal(err)
		}
		if c.timeout != tt.timeout || c.limit != tt.limit {
			t.Errorf("%s: timeout %v and limit %d, want %v and %d", name, c.timeout, c.limit, tt.timeout, tt.limit)
		}
	}
}

func TestSession_HTTPClient(t *testing.T) {
	server := newServer(t, echo)
	jar, _ := cookiejar.New(nil)
	own := &http.Client{Jar: jar, Timeout: time.Minute}
	session := NewSession(WithHTTPClient(own))

	if _, err := session.Get(ctx, server.URL); err != nil {
		t.Fatal(err)
	}
	if session.client.Jar != http.CookieJar(jar) || session.client.Timeout != time.Minute {
		t.Error("the settings of the client are not used")
	}
	if own.CheckRedirect != nil {
		t.Error("we changed the client of the caller")
	}
}

func TestSession_ConcurrentUse(t *testing.T) {
	server := newServer(t, echo)
	session := NewSession(WithHeader("X-Default", "1"), WithParam("default", "1"))
	shared := []RequestOption{WithJSON("same"), WithParam("shared", "1")}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		id := fmt.Sprint(i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := session.Post(ctx, server.URL, append([]RequestOption{WithHeader("X-Id", id), WithParam("id", id)}, shared...)...)
			if err != nil {
				t.Errorf("request %s failed: %v", id, err)
				return
			}
			var got echoed
			_ = res.JSON(&got)
			if got.Headers.Get("X-Id") != id || got.Query != "default=1&id="+id+"&shared=1" || got.Body != `"same"` {
				t.Errorf("request %s has data from another request: %+v", id, got)
			}
		}()
	}
	wg.Wait()
}
