package go_requests

import (
	"crypto/tls"
	"math"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// maxIdleConnections is how many idle connections we keep for all hosts together.
	maxIdleConnections = 100
	// maxPools is how many connection pools we keep.
	maxPools = 16
)

// poolConfig holds the settings of a connection pool.
type poolConfig struct {
	connectTimeout  time.Duration
	responseTimeout time.Duration
	maxIdlePerHost  int // negative means no limit
}

// pools has one transport for each poolConfig. Clients with the same settings share it. So even if you create a new
// client for every request, the connections are reused.
var pools = struct {
	sync.Mutex
	transports map[poolConfig]*http.Transport
}{transports: make(map[poolConfig]*http.Transport)}

// sharedTransport returns the transport for these settings.
func sharedTransport(config poolConfig) *http.Transport {
	pools.Lock()
	defer pools.Unlock()
	if transport, ok := pools.transports[config]; ok {
		return transport
	}
	for other, transport := range pools.transports {
		if len(pools.transports) < maxPools {
			break
		}
		// Clients that already use this transport can still use it. We just don't give it to new ones.
		delete(pools.transports, other)
		transport.CloseIdleConnections()
	}
	transport := newTransport(config, nil)
	pools.transports[config] = transport
	return transport
}

// newTransport creates a transport with its own connections. tlsConfig can be nil.
//
// We don't copy http.DefaultTransport. Any other package can change it, for example to skip certificate checks in a test,
// and then our copy would do the same.
func newTransport(config poolConfig, tlsConfig *tls.Config) *http.Transport {
	perHost, total := config.maxIdlePerHost, maxIdleConnections
	if perHost < 0 {
		perHost, total = math.MaxInt32, 0
	} else if perHost > total {
		total = perHost
	}
	if tlsConfig == nil {
		tlsConfig = &tls.Config{}
	} else {
		tlsConfig = tlsConfig.Clone()
	}
	if tlsConfig.MinVersion == 0 {
		tlsConfig.MinVersion = tls.VersionTLS12
	}
	if tlsConfig.ClientSessionCache == nil {
		// With this, the next connection to the same host is much faster.
		tlsConfig.ClientSessionCache = tls.NewLRUClientSessionCache(0)
	}
	dialer := &net.Dialer{
		// A negative timeout would fail right away.
		Timeout:   nonNegative(config.connectTimeout),
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy:       http.ProxyFromEnvironment,
		DialContext: dialer.DialContext,
		// Go turns HTTP/2 off if you set DialContext or TLSClientConfig. This turns it on again.
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       tlsConfig,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: nonNegative(config.responseTimeout),
		ExpectContinueTimeout: time.Second,
		MaxIdleConns:          total,
		MaxIdleConnsPerHost:   perHost,
		IdleConnTimeout:       90 * time.Second,
	}
	watchHTTP2(transport)
	return transport
}

func nonNegative(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	return d
}
