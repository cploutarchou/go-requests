package go_requests

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTransport_ReusesConnections(t *testing.T) {
	const parallel, rounds = 30, 5
	var accepted int64
	// All requests wait for each other, so we need one connection for each of them.
	var arrived sync.WaitGroup
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		arrived.Done()
		arrived.Wait()
	}))
	server.Listener = countingListener{server.Listener, &accepted}
	server.Start()
	defer server.Close()
	builder := NewBuilder()
	builder.SetMaxIdleConnections(parallel)
	client := builder.Build()

	for round := 0; round < rounds; round++ {
		arrived.Add(parallel)
		var done sync.WaitGroup
		for i := 0; i < parallel; i++ {
			done.Add(1)
			go func() {
				defer done.Done()
				if _, err := client.Get(server.URL); err != nil {
					t.Errorf("request failed: %v", err)
				}
			}()
		}
		done.Wait()
		// Give the connections a moment to go back to the pool.
		time.Sleep(20 * time.Millisecond)
	}
	if got := atomic.LoadInt64(&accepted); got > parallel+parallel/2 {
		t.Errorf("%d requests opened %d connections, want about %d", parallel*rounds, got, parallel)
	}
}

func TestTransport_HTTP2(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(echo))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	builder := NewBuilder()
	builder.SetHTTPClient(&http.Client{Transport: newTransport(poolConfig{}, trust(server))})

	res, err := builder.Build().Get(server.URL)
	if got := decodeEcho(t, res, err).Proto; got != "HTTP/2.0" {
		t.Errorf("protocol = %s, want HTTP/2.0", got)
	}
}

// Some programs create a new client for every request. They should still reuse their connections.
func TestTransport_IsShared(t *testing.T) {
	var accepted int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(echo))
	server.Listener = countingListener{server.Listener, &accepted}
	server.Start()
	defer server.Close()
	opened := func(send func() error) int64 {
		t.Helper()
		before := atomic.LoadInt64(&accepted)
		for i := 0; i < 5; i++ {
			if err := send(); err != nil {
				t.Fatal(err)
			}
		}
		return atomic.LoadInt64(&accepted) - before
	}
	client := func(timeout time.Duration) func() error {
		return func() error {
			builder := NewBuilder()
			builder.SetRequestTimeout(timeout)
			_, err := builder.Build().Get(server.URL)
			return err
		}
	}
	if got := opened(client(7 * time.Second)); got != 1 {
		t.Errorf("5 new clients with the same settings opened %d connections, want 1", got)
	}
	if got := opened(client(8 * time.Second)); got != 1 {
		t.Errorf("5 new clients with other settings opened %d connections, want 1", got)
	}
	if got := opened(func() error { _, err := NewSession().Get(ctx, server.URL); return err }); got != 1 {
		t.Errorf("5 new sessions opened %d connections, want 1", got)
	}

	toggled := NewBuilder().Build()
	if got := opened(func() error {
		toggled.DisableTimeouts()
		if _, err := toggled.Get(server.URL); err != nil {
			return err
		}
		toggled.EnableTimeouts()
		_, err := toggled.Get(server.URL)
		return err
	}); got != 2 {
		t.Errorf("timeouts off and on opened %d connections, want 2", got)
	}
}

func TestTransport_MaxPools(t *testing.T) {
	first := sharedTransport(poolConfig{connectTimeout: time.Hour})
	if again := sharedTransport(poolConfig{connectTimeout: time.Hour}); again != first {
		t.Error("the same settings gave two transports")
	}
	for i := 0; i < 3*maxPools; i++ {
		sharedTransport(poolConfig{connectTimeout: time.Hour, maxIdlePerHost: 1000 + i})
	}
	if got := len(pools.transports); got > maxPools {
		t.Errorf("%d pools are kept, want at most %d", got, maxPools)
	}
}

// The server closes the connection when we use it for the second time.
func TestTransport_ClosedIdleConnection(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			var connections int64
			keys := make(chan []string, 10)
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = listener.Close() }()
			go func() {
				for {
					conn, err := listener.Accept()
					if err != nil {
						return
					}
					first := atomic.AddInt64(&connections, 1) == 1
					go func() {
						defer func() { _ = conn.Close() }()
						reader := bufio.NewReader(conn)
						for request := 1; ; request++ {
							r, err := http.ReadRequest(reader)
							if err != nil {
								return
							}
							_, _ = io.Copy(io.Discard, r.Body)
							keys <- r.Header.Values("Idempotency-Key")
							if first && request == 2 {
								return
							}
							_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n")
						}
					}()
				}
			}()
			address := "http://" + listener.Addr().String()
			session := NewSession(WithMaxIdleConnections(3))
			for i := 0; i < 2; i++ {
				if _, err := session.Request(ctx, method, address, WithBody(strings.NewReader("x"), "")); err != nil {
					t.Fatalf("request %d: %v", i+1, err)
				}
			}
			if got := atomic.LoadInt64(&connections); got != 2 {
				t.Errorf("%d connections, want 2", got)
			}
			for len(keys) > 0 {
				if key := <-keys; len(key) != 0 {
					t.Errorf("the server got an Idempotency-Key header: %q", key)
				}
			}
		})
	}
}

func TestTransport_IdleConnections(t *testing.T) {
	tests := []struct{ perHost, wantPerHost, wantTotal int }{
		{perHost: 10, wantPerHost: 10, wantTotal: 100},
		{perHost: 500, wantPerHost: 500, wantTotal: 500},
		{perHost: -1, wantPerHost: 1<<31 - 1, wantTotal: 0},
	}
	for _, tt := range tests {
		transport := newTransport(poolConfig{maxIdlePerHost: tt.perHost}, nil)
		if transport.MaxIdleConnsPerHost != tt.wantPerHost || transport.MaxIdleConns != tt.wantTotal {
			t.Errorf("limit %d gives %d per host and %d in total, want %d and %d", tt.perHost,
				transport.MaxIdleConnsPerHost, transport.MaxIdleConns, tt.wantPerHost, tt.wantTotal)
		}
	}
}

func TestTransport_ProxyFromEnvironment(t *testing.T) {
	// net/http reads HTTP_PROXY only once, so we can't change it here. We check the function instead.
	transport := newTransport(poolConfig{}, nil)
	if reflect.ValueOf(transport.Proxy).Pointer() != reflect.ValueOf(http.ProxyFromEnvironment).Pointer() {
		t.Error("HTTP_PROXY, HTTPS_PROXY and NO_PROXY are ignored")
	}
}

// For a PUT we set an empty Idempotency-Key header. The server must never see it.
func TestTransport_EmptyHeaderIsNotSent(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, sent := r.Header["Idempotency-Key"]; sent || r.ProtoMajor != 2 {
			http.Error(w, r.Proto, http.StatusTeapot)
		}
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	res, err := NewSession(WithTLSConfig(trust(server))).Put(ctx, server.URL, WithJSON(1), WithTimeout(5*time.Second))
	if err != nil || res.StatusCode() != http.StatusOK {
		t.Errorf("got %v, %v", res, err)
	}
}

func TestSession_TLSConfig(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(echo))
	server.EnableHTTP2 = true
	server.Config.ErrorLog = log.New(io.Discard, "", 0) // hide the certificate error
	server.StartTLS()
	defer server.Close()
	if _, err := Get(ctx, server.URL, WithRetry(RetryPolicy{MaxRetries: 5, MinWait: time.Minute, MaxWait: time.Minute})); err == nil {
		t.Fatal("an unknown certificate was accepted")
	}

	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	config := &tls.Config{RootCAs: roots}
	session := NewSession(WithTLSConfig(config))
	res, err := session.Get(ctx, server.URL)
	if got := decodeEcho(t, res, err).Proto; got != "HTTP/2.0" {
		t.Errorf("protocol = %s, want HTTP/2.0", got)
	}
	used := session.client.Transport.(*http.Transport).TLSClientConfig
	if used.MinVersion != tls.VersionTLS12 || used.ClientSessionCache == nil || config.MinVersion != 0 {
		t.Error("the default TLS settings are missing, or we changed the config of the caller")
	}
}

func TestSession_ConnectionPool(t *testing.T) {
	var opened int64
	server := httptest.NewUnstartedServer(http.HandlerFunc(echo))
	server.Listener = countingListener{server.Listener, &opened}
	server.Start()
	defer server.Close()
	session := NewSession(WithMaxIdleConnections(7))
	if got := session.client.Transport.(*http.Transport).MaxIdleConnsPerHost; got != 7 {
		t.Errorf("MaxIdleConnsPerHost = %d, want 7", got)
	}
	for i := 0; i < 3; i++ {
		if _, err := session.Get(ctx, server.URL); err != nil {
			t.Fatal(err)
		}
	}
	if got := atomic.LoadInt64(&opened); got != 1 {
		t.Errorf("3 requests in a row opened %d connections, want 1", got)
	}
	session.CloseIdleConnections()
	if _, err := session.Get(ctx, server.URL); err != nil || atomic.LoadInt64(&opened) != 2 {
		t.Errorf("after CloseIdleConnections: %d connections, want 2 (%v)", atomic.LoadInt64(&opened), err)
	}
}
