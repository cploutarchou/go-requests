package go_requests

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
)

// hostJar sends a cookie back only to the host that set it. A cookie from https is never sent over http.
//
// To share cookies between hosts, you need the public suffix list. Without it, evil.co.uk could set a cookie for all
// sites under co.uk. Go does not have this list in the standard library, so we don't share cookies. If you need this,
// use your own jar with WithCookieJar.
type hostJar struct {
	mu sync.Mutex // one response can change all three jars
	// A server can have two cookies with the same name but a different Domain. It can delete one and keep the other. So
	// we use three jars: no Domain, this host, and any other domain.
	plain, host, other *cookiejar.Jar
}

func newHostJar() http.CookieJar {
	j := &hostJar{}
	for _, jar := range []**cookiejar.Jar{&j.plain, &j.host, &j.other} {
		*jar, _ = cookiejar.New(nil) // this never fails
	}
	return j
}

// SetCookies implements http.CookieJar.
func (j *hostJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	var plain, host, other []*http.Cookie
	own := strings.ToLower(u.Hostname())
	for _, cookie := range cookies {
		kept := *cookie
		kept.Domain = ""
		kept.Secure = kept.Secure || u.Scheme == "https"
		switch domain := strings.ToLower(strings.TrimPrefix(cookie.Domain, ".")); {
		case domain == "":
			plain = append(plain, &kept)
		case domain == own:
			host = append(host, &kept)
		default:
			other = append(other, &kept)
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.plain.SetCookies(u, plain)
	j.host.SetCookies(u, host)
	j.other.SetCookies(u, other)
}

// Cookies implements http.CookieJar.
func (j *hostJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append(append(j.plain.Cookies(u), j.host.Cookies(u)...), j.other.Cookies(u)...)
}
