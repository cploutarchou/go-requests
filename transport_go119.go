//go:build !go1.24

package go_requests

import "net/http"

// watchHTTP2 does nothing here. The setting for it is new in Go 1.24.
func watchHTTP2(*http.Transport) {}
