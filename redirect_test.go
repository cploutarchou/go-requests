package go_requests

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSameOrigin(t *testing.T) {
	tests := []struct {
		from, to string
		want     bool
	}{
		{"https://a.com/x", "https://a.com/y", true},
		{"https://a.com", "https://A.com:443", true},
		{"http://a.com", "https://a.com", true},
		{"https://a.com", "http://a.com", false},
		{"https://a.com", "https://a.com:8443", false},
		{"http://a.com:8080", "https://a.com:8443", false},
		{"https://a.com", "https://b.com", false},
		{"https://a.com", "https://www.a.com", false},
		{"https://a.com", "https://a.com.evil.com", false},
	}
	for _, tt := range tests {
		from, _ := url.Parse(tt.from)
		to, _ := url.Parse(tt.to)
		if got := sameOrigin(from, to); got != tt.want {
			t.Errorf("sameOrigin(%s, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestIsCredential(t *testing.T) {
	tests := map[string]bool{
		"Authorization": true, "Proxy-Authorization": true, "Cookie": true, "X-Api-Key": true, "Apikey": true,
		"Private-Token": true, "X-Auth-Token": true, "X-Amz-Security-Token": true, "Ocp-Apim-Subscription-Key": true,
		"Accept": false, "Content-Type": false, "User-Agent": false, "X-Request-Id": false, "Idempotency-Key": false,
		"X-Monkey": false, "Traceparent": false, "Keep-Alive": false,
	}
	for name, want := range tests {
		if got := isCredential(name); got != want {
			t.Errorf("isCredential(%s) = %v, want %v", name, got, want)
		}
	}
}

// This has to work for all clients, also with your own http.Client.
func TestRedirect_SecretsAreRemoved(t *testing.T) {
	other := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/back" {
			http.Redirect(w, r, r.URL.Query().Get("to"), http.StatusFound)
			return
		}
		echo(w, r)
	})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/same":
			http.Redirect(w, r, "/echo", http.StatusFound)
		case "/away":
			http.Redirect(w, r, other.URL+"/echo", http.StatusFound)
		case "/away-and-back":
			back := "http://" + r.Host + "/echo"
			http.Redirect(w, r, other.URL+"/back?to="+url.QueryEscape(back), http.StatusFound)
		default:
			echo(w, r)
		}
	})
	plain := newServer(t, handler)
	secure := httptest.NewTLSServer(handler)
	defer secure.Close()

	header := http.Header{
		"Authorization": {"Bearer secret"}, "X-Api-Key": {"secret"}, "Cookie": {"id=secret"}, "X-Request-Id": {"7"},
	}
	senders := map[string]func(url string) (*Response, error){
		"client": func(url string) (*Response, error) {
			builder := NewBuilder()
			if strings.HasPrefix(url, "https") {
				builder.SetHTTPClient(&http.Client{Transport: newTransport(poolConfig{}, trust(secure))})
			}
			return builder.Build().Get(url, header)
		},
		"client with own http.Client": func(url string) (*Response, error) {
			builder := NewBuilder()
			builder.SetHTTPClient(secure.Client())
			return builder.Build().Get(url, header)
		},
		"session": func(url string) (*Response, error) {
			return NewSession(WithHTTPClient(secure.Client()), WithInsecureRedirects()).Get(ctx, url, WithHeaders(header))
		},
	}
	tests := []struct {
		name, url string
		kept      bool
	}{
		{"same origin", plain.URL + "/same", true},
		{"other port", plain.URL + "/away", false},
		{"https to http", secure.URL + "/away", false},
		{"away and back", plain.URL + "/away-and-back", false},
	}
	for sender, send := range senders {
		for _, tt := range tests {
			t.Run(sender+"/"+tt.name, func(t *testing.T) {
				res, err := send(tt.url + "?token=secret")
				got := decodeEcho(t, res, err)
				for _, name := range []string{"Authorization", "X-Api-Key", "Cookie"} {
					if sent := got.Headers.Get(name) != ""; sent != tt.kept {
						t.Errorf("%s sent = %v, want %v", name, sent, tt.kept)
					}
				}
				if strings.Contains(got.Headers.Get("Referer"), "secret") && !tt.kept {
					t.Errorf("the Referer header has the token: %q", got.Headers.Get("Referer"))
				}
				if got.Headers.Get("X-Request-Id") != "7" {
					t.Error("X-Request-Id is not a secret, but it was removed")
				}
			})
		}
	}
}

func TestRedirect_OwnCheckRedirect(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/next", http.StatusFound) })
	asked := 0
	builder := NewBuilder()
	builder.SetHTTPClient(&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		asked++
		return http.ErrUseLastResponse
	}})
	res, err := builder.Build().Get(server.URL)
	if err != nil || res.StatusCode() != http.StatusFound || asked != 1 {
		t.Errorf("got %v, %v, CheckRedirect calls: %d, want the redirect and 1 call", res, err, asked)
	}
}

func TestRedirect_FromHTTPSToHTTP(t *testing.T) {
	var arrived []string
	plain := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		arrived = append(arrived, string(body))
	})
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL, http.StatusTemporaryRedirect)
	}))
	defer secure.Close()

	strict := NewSession(WithHTTPClient(secure.Client()), WithRetry(RetryPolicy{MaxRetries: 3, MinWait: time.Minute, MaxWait: time.Minute}))
	if _, err := strict.Get(ctx, secure.URL); !errors.Is(err, ErrInsecureRedirect) {
		t.Errorf("error = %v, want ErrInsecureRedirect", err)
	}

	// Clients from NewBuilder follow this redirect, but they must not send the body over http.
	builder := NewBuilder()
	builder.SetHTTPClient(secure.Client())
	client := builder.Build()
	if _, err := client.Post(secure.URL, []byte("secret")); !errors.Is(err, ErrInsecureRedirect) || len(arrived) != 0 {
		t.Errorf("error = %v and the http server received %q, want ErrInsecureRedirect", err, arrived)
	}
	if res, err := client.Get(secure.URL); err != nil || res.StatusCode() != http.StatusOK {
		t.Errorf("a request without a body: got %v, %v", res, err)
	}
}

// Google sends a 308 without a Location for every part of a big upload. This is not a redirect.
func TestRedirect_308WithoutLocation(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Range", "bytes=0-3")
		w.WriteHeader(http.StatusPermanentRedirect)
	})
	res, err := Put(ctx, server.URL, WithBody(io.LimitReader(strings.NewReader("part"), 10), ""))
	if err != nil || res.StatusCode() != http.StatusPermanentRedirect || res.Header().Get("Range") != "bytes=0-3" {
		t.Errorf("got %v, %v, want the 308", res, err)
	}
}

func TestRedirect_OwnCheckRedirectComesFirst(t *testing.T) {
	plain := newServer(t, func(http.ResponseWriter, *http.Request) { t.Error("the redirect was followed") })
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL, http.StatusTemporaryRedirect)
	}))
	defer secure.Close()
	own := secure.Client()
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	builder := NewBuilder()
	builder.SetHTTPClient(own)
	client, session := builder.Build(), NewSession(WithHTTPClient(own))
	for name, send := range map[string]func() (*Response, error){
		"client":  func() (*Response, error) { return client.Post(secure.URL, []byte("x")) },
		"session": func() (*Response, error) { return session.Post(ctx, secure.URL, WithJSON(1)) },
		"session with a body that can be read once": func() (*Response, error) {
			return session.Post(ctx, secure.URL, WithBody(io.LimitReader(strings.NewReader("x"), 1), ""))
		},
	} {
		if res, err := send(); err != nil || res.StatusCode() != http.StatusTemporaryRedirect {
			t.Errorf("%s: got %v, %v, want the redirect", name, res, err)
		}
	}
}

// If we can't send an upload again, we have to return an error. It must not look like a success.
func TestRedirect_LostUpload(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Location", r.URL.Query().Get("to"))
		w.WriteHeader(http.StatusTemporaryRedirect)
	})
	refused := errors.New("not there")
	for name, tt := range map[string]struct {
		check redirectCheck
		to    string
		want  error
	}{
		"no function":        {nil, "/new", errBodyUsedUp},
		"follows":            {func(*http.Request, []*http.Request) error { return nil }, "/new", errBodyUsedUp},
		"refuses":            {func(*http.Request, []*http.Request) error { return refused }, "/new", refused},
		"wants the redirect": {func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, "/new", nil},
		"sees where it goes to": {func(r *http.Request, via []*http.Request) error {
			return fmt.Errorf("%d %s %s", r.Response.StatusCode, via[0].URL.Path, r.URL.Path)
		}, "/new", nil},
	} {
		session := NewSession(WithHTTPClient(&http.Client{CheckRedirect: tt.check}))
		_, err := session.Post(ctx, server.URL+"/?to="+tt.to, WithBody(io.LimitReader(strings.NewReader("upload"), 10), ""))
		if name == "sees where it goes to" {
			if err == nil || err.Error() != "307 / /new" {
				t.Errorf("%s: error = %v, want 307 / /new", name, err)
			}
		} else if !errors.Is(err, tt.want) || (err == nil) != (tt.want == nil) {
			t.Errorf("%s: error = %v, want %v", name, err, tt.want)
		}
	}
	_, err := Post(ctx, server.URL+"/?to="+url.QueryEscape("http://%zz"), WithBody(io.LimitReader(strings.NewReader("upload"), 10), ""))
	if err == nil {
		t.Error("no error for a broken Location")
	}
}

// The upload is done, and then we get two redirects. Nobody needs the body again, so we have to follow both.
func TestRedirect_AfterUpload(t *testing.T) {
	var arrived []string
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		arrived = append(arrived, fmt.Sprintf("%s %s %q", r.Method, r.URL.Path, body))
		switch r.URL.Path {
		case "/upload":
			http.Redirect(w, r, "/files/1", http.StatusFound)
		case "/files/1":
			http.Redirect(w, r, "/files/1/", http.StatusPermanentRedirect)
		default:
			_, _ = io.WriteString(w, "stored")
		}
	})
	res, err := Post(ctx, server.URL+"/upload", WithBody(io.LimitReader(strings.NewReader("data"), 10), ""))
	if err != nil || res.String() != "stored" {
		t.Errorf("got %v, %v, want the last page", res, err)
	}
	if got, want := strings.Join(arrived, ", "), `POST /upload "data", GET /files/1 "", GET /files/1/ ""`; got != want {
		t.Errorf("the server received %s, want %s", got, want)
	}
}

// Old Go versions send the body again if a 307 comes after a 302.
func TestRedirect_BodyIsNotSentTwice(t *testing.T) {
	var bodies []string
	plain := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, r.Method+" "+string(body))
		if r.URL.Path == "/first" {
			http.Redirect(w, r, "/second", http.StatusTemporaryRedirect)
		}
	})
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/first", http.StatusFound)
	}))
	defer secure.Close()
	builder := NewBuilder()
	builder.SetHTTPClient(secure.Client())
	if _, err := builder.Build().Post(secure.URL, []byte("hunter2")); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(bodies, ","); got != "GET ,GET " {
		t.Errorf("the http server received %q, want no body", got)
	}
}

func TestRedirect_KeepsReferer(t *testing.T) {
	other := newServer(t, echo)
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) })
	res, err := Get(ctx, server.URL+"/?token=secret", WithHeader("Referer", "https://example.com/"))
	if got := decodeEcho(t, res, err).Headers.Get("Referer"); got != "https://example.com/" {
		t.Errorf("Referer = %q, want https://example.com/", got)
	}
}

func TestRedirect_History(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			http.Redirect(w, r, "/b?x=1", http.StatusFound)
		case "/b":
			http.Redirect(w, r, "/c", http.StatusMovedPermanently)
		default:
			_, _ = io.WriteString(w, "done")
		}
	})

	res, err := Get(ctx, server.URL+"/a")
	if err != nil {
		t.Fatal(err)
	}
	if res.String() != "done" || res.URL() != server.URL+"/c" {
		t.Errorf("got %q from %s", res, res.URL())
	}
	var way []string
	for _, h := range res.History() {
		way = append(way, fmt.Sprintf("%d %s", h.StatusCode(), strings.TrimPrefix(h.URL(), server.URL)))
	}
	if want := []string{"302 /a", "301 /b?x=1"}; !reflect.DeepEqual(way, want) {
		t.Errorf("history = %q, want %q", way, want)
	}
	if res.Elapsed() <= 0 {
		t.Error("Elapsed() is not set")
	}

	res, err = Get(ctx, server.URL+"/a", WithoutRedirects())
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode() != http.StatusFound || res.Header().Get("Location") != "/b?x=1" || len(res.History()) != 0 {
		t.Errorf("WithoutRedirects() returned %s with history %v", res.Status(), res.History())
	}
}

func TestRedirect_TooMany(t *testing.T) {
	requests := 0
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Redirect(w, r, "/", http.StatusFound)
	})
	_, err := Get(ctx, server.URL, WithRetry(RetryPolicy{MaxRetries: 3, MaxWait: time.Millisecond}))
	if !errors.Is(err, ErrTooManyRedirects) || requests != 10 {
		t.Errorf("error = %v after %d requests, want ErrTooManyRedirects after 10", err, requests)
	}
}

func TestRedirect_SendsBodyAgain(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, "/new", http.StatusTemporaryRedirect)
			return
		}
		echo(w, r)
	})
	res, err := Post(ctx, server.URL+"/old", WithJSON("payload"))
	if got := decodeEcho(t, res, err); got.Method != http.MethodPost || got.Body != `"payload"` {
		t.Errorf("%s arrived with body %q", got.Method, got.Body)
	}
	// We can read this body only once, so this has to be an error.
	once := func() RequestOption { return WithBody(io.LimitReader(strings.NewReader("once"), 10), "") }
	if _, err = Post(ctx, server.URL+"/old", once()); !errors.Is(err, errBodyUsedUp) {
		t.Errorf("error = %v, want errBodyUsedUp", err)
	}
	res, err = Post(ctx, server.URL+"/old", once(), WithoutRedirects())
	if err != nil || res.StatusCode() != http.StatusTemporaryRedirect {
		t.Errorf("WithoutRedirects: got %v, %v, want the redirect", res, err)
	}
}
