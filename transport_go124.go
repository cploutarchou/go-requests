//go:build go1.24

package go_requests

import (
	"net/http"
	"time"
)

// watchHTTP2 sends a ping if an HTTP/2 connection is quiet, and closes it if there is no answer. With HTTP/2, all requests
// to a host use one connection. If a firewall drops it, all of them fail, and it can take many minutes until the system
// notices it.
func watchHTTP2(transport *http.Transport) {
	transport.HTTP2 = &http.HTTP2Config{SendPingTimeout: 30 * time.Second, PingTimeout: 15 * time.Second}
}
