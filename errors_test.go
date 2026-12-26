package go_requests

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestErrors_HideURL(t *testing.T) {
	server := newServer(t, echo)
	address := strings.TrimPrefix(server.URL, "http://")
	server.Close()

	_, err := NewBuilder().Build().Get("http://apikey:hunter2@" + address + "/items?page=2&token=secret#frag")
	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		t.Fatalf("error = %v, want a *url.Error", err)
	}
	if want := "http://xxxxx@" + address + "/items?page=xxxxx&token=xxxxx"; urlErr.URL != want {
		t.Errorf("URL = %q, want %q", urlErr.URL, want)
	}
	assertNoSecrets(t, err, "apikey", "hunter2", "secret")
}

type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, f.err }

func TestErrors_HideSecrets(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://idp.example.com/%zz?code=hunter2")
		w.WriteHeader(http.StatusFound)
	})
	_, err := Get(ctx, server.URL)
	if err == nil || !strings.Contains(err.Error(), "failed to parse Location header") {
		t.Errorf("error = %v, want the reason", err)
	}
	assertNoSecrets(t, err, "hunter2")

	_, err = Get(ctx, "admin:hunter2@example.com/x")
	if err == nil {
		t.Error("no error for a URL without a scheme")
	}
	assertNoSecrets(t, err, "hunter2")

	_, err = Get(ctx, "hunter2:x@example.com/", WithRetry(RetryPolicy{MaxRetries: 3, MinWait: time.Hour, MaxWait: time.Hour}))
	if err == nil || !strings.Contains(err.Error(), "unsupported protocol scheme") {
		t.Errorf("error = %v, want the reason", err)
	}
	assertNoSecrets(t, err, "hunter2")

	inner := &url.Error{Op: "Post", URL: "https://idp.example.com/token?client_secret=hunter2", Err: io.ErrUnexpectedEOF}
	_, err = NewSession(WithHTTPClient(&http.Client{Transport: failingTransport{inner}})).Get(ctx, server.URL)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("error = %v, want io.ErrUnexpectedEOF", err)
	}
	assertNoSecrets(t, err, "hunter2")
	if !strings.Contains(inner.URL, "hunter2") {
		t.Error("we changed the error of the transport")
	}
}

func TestResponse_RaiseForStatus(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.Error(w, "details", http.StatusNotFound)
		}
	})
	res, err := Get(ctx, server.URL)
	if err != nil || !res.OK() || res.RaiseForStatus() != nil {
		t.Errorf("200: OK() = %v, RaiseForStatus() = %v, %v", res.OK(), res.RaiseForStatus(), err)
	}
	res, err = Get(ctx, strings.Replace(server.URL, "://", "://apikey:hunter2@", 1)+"/missing", WithParam("token", "secret"))
	if err != nil {
		t.Fatal(err)
	}
	err = res.RaiseForStatus()
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) || httpErr.Response.String() != "details\n" || res.OK() {
		t.Fatalf("404: RaiseForStatus() = %v", err)
	}
	want := "GET " + strings.Replace(server.URL, "://", "://xxxxx@", 1) + "/missing?token=xxxxx: 404 Not Found"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}
