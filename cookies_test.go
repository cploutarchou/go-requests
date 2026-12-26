package go_requests

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCookies_Nil(t *testing.T) {
	server := newServer(t, echo)
	if _, err := Get(ctx, server.URL, WithCookie(nil)); err != nil {
		t.Error(err)
	}
}

func TestCookies_SameNameOtherDomain(t *testing.T) {
	secure, _ := url.Parse("https://www.example.com/")
	plain, _ := url.Parse("http://www.example.com/")
	past := time.Now().Add(-time.Hour)
	deleted := func(domain, path string) *http.Cookie {
		return &http.Cookie{Name: "id", Domain: domain, Path: path, MaxAge: -1}
	}
	login := func(domain, path string) *http.Cookie {
		return &http.Cookie{Name: "id", Value: "new", Domain: domain, Path: path}
	}
	// There is already a cookie id=old without a Domain.
	tests := map[string]struct {
		responses [][]*http.Cookie
		want      string
	}{
		"moved to the domain":          {[][]*http.Cookie{{login("example.com", "/"), deleted("", "/")}}, "new"},
		"deleted first":                {[][]*http.Cookie{{deleted("", "/"), login("example.com", "/")}}, "new"},
		"deleted with a date":          {[][]*http.Cookie{{login("example.com", ""), {Name: "id", Expires: past}}}, "new"},
		"only one has a path":          {[][]*http.Cookie{{login("example.com", ""), deleted("", "/")}}, "new"},
		"from the host to the domain":  {[][]*http.Cookie{{login(".example.com", "/"), deleted("www.example.com", "/"), deleted("", "/")}}, "new"},
		"deleted by a later response":  {[][]*http.Cookie{{login("example.com", "/")}, {deleted("", "/")}}, "new"},
		"moved to the host":            {[][]*http.Cookie{{deleted("example.com", "/"), login("", "/")}}, "new"},
		"log-out in the same response": {[][]*http.Cookie{{login("", "/"), deleted("", "/")}}, ""},
		"log-out in a later response":  {[][]*http.Cookie{{login("example.com", "/"), deleted("", "/")}, {deleted("example.com", "/")}}, ""},
		"two cookies, as in a browser": {[][]*http.Cookie{{login("example.com", "/")}}, "old new"},
		// This is fine. It only goes back to the same host.
		"for a domain of somebody else": {[][]*http.Cookie{{login("example.org", "/")}}, "old new"},
	}
	for name, tt := range tests {
		jar := newHostJar()
		jar.SetCookies(secure, []*http.Cookie{{Name: "id", Value: "old"}})
		for _, response := range tt.responses {
			jar.SetCookies(secure, response)
		}
		var got []string
		for _, cookie := range jar.Cookies(secure) {
			got = append(got, cookie.Value)
		}
		if strings.Join(got, " ") != tt.want {
			t.Errorf("%s: id = %q, want %q", name, got, tt.want)
		}
		if got := jar.Cookies(plain); len(got) != 0 {
			t.Errorf("%s: a cookie from https is sent over http: %v", name, got)
		}
	}
}

func TestCookies_SpecialHosts(t *testing.T) {
	for host, domain := range map[string]string{
		"[::1]:8080": "[::1]", "127.0.0.1:8080": "127.0.0.1", "localhost": "localhost", "www.example.com.": "example.com",
		"www.bücher.example": "xn--bcher-kva.example", "WWW.Example.com:443": ".EXAMPLE.com",
	} {
		jar := newHostJar()
		u := &url.URL{Scheme: "https", Host: host, Path: "/"}
		jar.SetCookies(u, []*http.Cookie{{Name: "id", Value: "1", Domain: domain}})
		if got := jar.Cookies(u); len(got) != 1 {
			t.Errorf("%s forgets its cookie for %s", host, domain)
		}
	}
}

// A response can replace the login cookie with another one. Other requests must always have one of the two.
func TestCookies_ChangeInOneStep(t *testing.T) {
	u, _ := url.Parse("https://www.example.com/")
	jar := newHostJar()
	plain, domain := &http.Cookie{Name: "id", Value: "1"}, &http.Cookie{Name: "id", Value: "1", Domain: "example.com"}
	noPlain, noDomain := &http.Cookie{Name: "id", MaxAge: -1}, &http.Cookie{Name: "id", Domain: "example.com", MaxAge: -1}
	jar.SetCookies(u, []*http.Cookie{plain})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 2000; i++ {
			jar.SetCookies(u, []*http.Cookie{noPlain, domain})
			jar.SetCookies(u, []*http.Cookie{noDomain, plain})
		}
	}()
	missing, reads := 0, 0
	for {
		select {
		case <-done:
			if missing > 0 {
				t.Errorf("%d of %d requests had no login cookie", missing, reads)
			}
			return
		default:
			if reads++; len(jar.Cookies(u)) == 0 {
				missing++
			}
		}
	}
}

func TestCookies_ManyAtOnce(t *testing.T) {
	u, _ := url.Parse("https://example.com/")
	cookies := make([]*http.Cookie, 40000)
	for i := range cookies {
		cookies[i] = &http.Cookie{Name: "x", MaxAge: -1}
	}
	start := time.Now()
	newHostJar().SetCookies(u, cookies)
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("40,000 cookies take %v", elapsed)
	}
}

func TestCookies(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "id", Value: "1", Path: "/", Domain: r.URL.Query().Get("domain")})
			return
		}
		_, _ = io.WriteString(w, r.Header.Get("Cookie"))
	})
	cookies := func(s *Session, options ...RequestOption) string {
		t.Helper()
		login, err := s.Get(ctx, server.URL+"/login")
		if err != nil {
			t.Fatal(err)
		}
		if set := login.Cookies(); len(set) != 1 || set[0].Name != "id" {
			t.Errorf("Cookies() = %v, want the id cookie", set)
		}
		res, err := s.Get(ctx, server.URL, options...)
		if err != nil {
			t.Fatal(err)
		}
		return res.String()
	}
	session := NewSession()
	if got := cookies(session, WithCookie(&http.Cookie{Name: "extra", Value: "2"})); got != "extra=2; id=1" {
		t.Errorf("cookies = %q, want the cookies of the request and the session", got)
	}
	if got := cookies(session); got != "id=1" {
		t.Errorf("cookies = %q, want only the cookie of the session", got)
	}
	if got := cookies(NewSession(WithCookieJar(nil))); got != "" {
		t.Errorf("a session without a jar sent %q", got)
	}
	if got := cookies(sharedSession()); got != "" {
		t.Errorf("Get without a session sent %q", got)
	}
	jar, _ := cookiejar.New(nil)
	if got := cookies(NewSession(WithCookieJar(jar))); got != "id=1" {
		t.Errorf("cookies = %q, want the cookie from our own jar", got)
	}
}

func TestCookies_OnlyForOneHost(t *testing.T) {
	jar := newHostJar()
	evil, _ := url.Parse("https://evil.co.uk/")
	bank, _ := url.Parse("https://bank.co.uk/")
	set := []*http.Cookie{{Name: "session", Value: "attacker", Domain: "co.uk"}}
	jar.SetCookies(evil, set)

	if got := jar.Cookies(bank); len(got) != 0 {
		t.Errorf("evil.co.uk set a cookie for bank.co.uk: %v", got)
	}
	if got := jar.Cookies(evil); len(got) != 1 {
		t.Errorf("the host does not get its own cookie back: %v", got)
	}
	if set[0].Domain != "co.uk" {
		t.Error("the jar changed the cookies of the caller")
	}
}
