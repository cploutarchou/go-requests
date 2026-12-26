package go_requests

import (
	"io"
	"net/http"
	"net/url"
	"strings"
)

// maxRedirects is the same limit as in net/http.
const maxRedirects = 10

type redirectCheck func(req *http.Request, via []*http.Request) error

// keepCredentials returns a CheckRedirect function that keeps secrets safe. If a redirect goes to another scheme, host or
// port, it removes them. Then it asks next, the function of the caller. A redirect from https to http is an error,
// unless allowPlain is true and we don't have to send the body again.
//
// net/http does not do enough here. It only looks at the host name, so it sends the Authorization header again over plain
// http and to other ports. It sends headers like X-Api-Key to every host. And with the Referer header, the new host can
// see the full old URL with all its tokens.
func keepCredentials(next redirectCheck, allowPlain bool) redirectCheck {
	return func(req *http.Request, via []*http.Request) error {
		first, last := via[0], via[len(via)-1]
		if last.ContentLength == 0 {
			// The last redirect dropped the body, for example a 302. If a 307 comes next, old Go versions send the body
			// again. We don't want that.
			req.Body, req.GetBody, req.ContentLength = nil, nil, 0
		}
		if req.ContentLength == 0 && first.Body != nil && first.GetBody == nil {
			// The server has the body, so we don't need it again. But net/http does not know this. It would stop at a
			// 307, because it can't read the body again. So we give it an empty body.
			first.GetBody = func() (io.ReadCloser, error) { return http.NoBody, nil }
		}
		left := !sameOrigin(last.URL, req.URL)
		if own := first.Header.Get("Referer"); own != "" {
			req.Header.Set("Referer", own) // Go 1.19 overwrites the value of the caller
		} else if left {
			req.Header.Del("Referer")
		}
		// net/http copies the first headers again for every redirect. So we have to check all steps, not only the last
		// one.
		for i := 1; i < len(via) && !left; i++ {
			left = !sameOrigin(via[i-1].URL, via[i].URL)
		}
		if left {
			for name := range req.Header {
				if isCredential(name) {
					delete(req.Header, name)
				}
			}
		}
		if next != nil {
			if err := next(req, via); err != nil {
				return err
			}
		} else if len(via) >= maxRedirects {
			return ErrTooManyRedirects
		}
		if last.URL.Scheme == "https" && req.URL.Scheme == "http" && (!allowPlain || req.ContentLength != 0) {
			return ErrInsecureRedirect
		}
		return nil
	}
}

// sameOrigin checks if we can send the secrets of one URL to the other. Scheme, host and port must be the same. Only http
// to https on the default ports is also fine. Python's requests has the same rule.
func sameOrigin(from, to *url.URL) bool {
	if !strings.EqualFold(from.Hostname(), to.Hostname()) {
		return false
	}
	fromPort, toPort := port(from), port(to)
	if from.Scheme == "http" && to.Scheme == "https" && fromPort == "80" && toPort == "443" {
		return true
	}
	return from.Scheme == to.Scheme && fromPort == toPort
}

func port(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if u.Scheme == "https" {
		return "443"
	}
	return "80"
}

// isCredential checks if a header is a secret. It looks at the words in the name, for example X-Api-Key or Private-Token.
func isCredential(name string) bool {
	name = strings.ToLower(name)
	if name == "idempotency-key" || name == "x-idempotency-key" {
		return false
	}
	for _, word := range strings.Split(name, "-") {
		switch word {
		case "authorization", "authentication", "auth", "cookie", "cookie2", "token", "key", "apikey", "secret", "password",
			"credential", "credentials", "session", "signature":
			return true
		}
	}
	return false
}
