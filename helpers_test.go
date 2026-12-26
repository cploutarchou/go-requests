package go_requests

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// echoed is the request that the server got.
type echoed struct {
	Method  string
	Query   string
	Host    string
	Proto   string
	Body    string
	Headers http.Header
}

func echo(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(echoed{
		Method: r.Method, Query: r.URL.RawQuery, Host: r.Host, Proto: r.Proto, Body: string(body), Headers: r.Header,
	})
}

func newServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

// newStalledServer never answers. It waits until the test is done.
func newStalledServer(t *testing.T) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	server := newServer(t, func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	return server
}

func decodeEcho(t *testing.T, res *Response, err error) echoed {
	t.Helper()
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	var got echoed
	if err := res.Unmarshal(&got); err != nil {
		t.Fatalf("cannot decode %q: %v", res, err)
	}
	return got
}

func isTimeout(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err, &timeout) && timeout.Timeout()
}

func assertNoSecrets(t *testing.T, err error, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if err != nil && strings.Contains(err.Error(), secret) {
			t.Errorf("the error shows %q: %v", secret, err)
		}
	}
}

type countingListener struct {
	net.Listener
	accepted *int64
}

func (l countingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err == nil {
		atomic.AddInt64(l.accepted, 1)
	}
	return conn, err
}

// trust returns a TLS config that accepts the test certificate.
func trust(server *httptest.Server) *tls.Config {
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	return &tls.Config{RootCAs: roots}
}

var ctx = context.Background()
