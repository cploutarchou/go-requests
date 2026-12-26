package go_requests

import (
	"sync"
	"time"
)

const (
	// defaultMaxIdleConnectionsPerHost is the default value for MaxIdleConnectionsPerHost
	defaultMaxIdleConnectionsPerHost = 10
	// defaultResponseTimeout is the default value for ResponseTimeout
	defaultResponseTimeout = 5 * time.Second
	// defaultRequestTimeout is the default value for RequestTimeout
	defaultRequestTimeout = 5 * time.Second
)

// timeoutImpl is a struct that holds the configuration for the http client
//
//	RequestTimeout: the Timeout for the request
//	ResponseTimeout: the Timeout for the response
//	MaxIdleConnections: the maximum number of idle connections
type timeoutImpl struct {
	mu sync.Mutex
	// ResponseTimeout is the Timeout for the response
	ResponseTimeout time.Duration
	// RequestTimeout is the Timeout for the request
	RequestTimeout time.Duration
	// MaxIdleConnections is the maximum number of idle connections
	MaxIdleConnections int
	// DisableTimeouts disables the timeouts for the client
	DisableTimeouts bool
}

// newTimeouts returns a new instance of timeoutImpl
// with the default values
//
//	Example:
//		client := newTimeouts()
func newTimeouts() *timeoutImpl {
	return &timeoutImpl{
		ResponseTimeout:    defaultResponseTimeout,
		RequestTimeout:     defaultRequestTimeout,
		MaxIdleConnections: defaultMaxIdleConnectionsPerHost,
		DisableTimeouts:    false,
	}
}

// Timeout is an interface that holds the configuration for the http client.
//
// You can chain the setters. A change works from the next request on. You can use it from many goroutines.
type Timeout interface {
	// SetRequestTimeout sets the timeout for the whole request, with redirects and reading the body.
	// If the value is 0 or negative, the request has no timeout. The response timeout still works.
	// default value is 5 seconds
	//	Example:
	//		client.SetRequestTimeout(10 * time.Second)
	//		client.SetRequestTimeout(0)
	SetRequestTimeout(time.Duration) Timeout
	// SetResponseTimeout sets how long we wait for the response headers.
	// If the value is 0 or negative, there is no limit for this wait.
	// default value is 5 seconds
	//	Example:
	//		client.SetResponseTimeout(10 * time.Second)
	//		client.SetResponseTimeout(0)
	SetResponseTimeout(time.Duration) Timeout
	// SetMaxIdleConnections sets how many open connections we keep for each host.
	// If the value is 0, we use the default. If it is negative, there is no limit.
	// If you send many requests to one host at the same time, use a bigger number. Then we don't have to open new
	// connections all the time.
	// default value is 10
	//	Example:
	//		client.SetMaxIdleConnections(100)
	SetMaxIdleConnections(int) Timeout
	// GetMaxIdleConnections returns the maximum number of idle connections per host.
	//	Example:
	//		client.GetMaxIdleConnections()
	GetMaxIdleConnections() int
	// GetRequestTimeout returns the request Timeout. It is 0 if the timeouts are disabled.
	//	Example:
	//		client.GetRequestTimeout()
	GetRequestTimeout() time.Duration
	// GetResponseTimeout returns the response Timeout. It is 0 if the timeouts are disabled.
	//	Example:
	//		client.GetResponseTimeout()
	GetResponseTimeout() time.Duration
	// Disable turns both timeouts off. Your values are not lost.
	//	Example:
	//		client.Disable()
	Disable() Timeout
	// Enable turns both timeouts on again.
	//	Example:
	//		client.Enable()
	Enable() Timeout
}

// GetRequestTimeout returns the request Timeout. It is 0 if the timeouts are disabled.
func (c *timeoutImpl) GetRequestTimeout() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.DisableTimeouts {
		return 0
	}
	return c.RequestTimeout
}

// GetResponseTimeout returns the response Timeout. It is 0 if the timeouts are disabled.
func (c *timeoutImpl) GetResponseTimeout() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.DisableTimeouts {
		return 0
	}
	return c.ResponseTimeout
}

// GetMaxIdleConnections returns the maximum number of idle connections per host.
func (c *timeoutImpl) GetMaxIdleConnections() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.MaxIdleConnections == 0 {
		return defaultMaxIdleConnectionsPerHost
	}
	return c.MaxIdleConnections
}

// Disable turns both timeouts off.
func (c *timeoutImpl) Disable() Timeout {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.DisableTimeouts = true
	return c
}

// Enable turns both timeouts on again.
func (c *timeoutImpl) Enable() Timeout {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.DisableTimeouts = false
	return c
}

// SetRequestTimeout sets the timeout for the whole request. 0 or a negative value means no timeout.
func (c *timeoutImpl) SetRequestTimeout(timeout time.Duration) Timeout {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.RequestTimeout = timeout
	return c
}

// SetResponseTimeout sets how long we wait for the response headers. 0 or a negative value means no limit.
func (c *timeoutImpl) SetResponseTimeout(timeout time.Duration) Timeout {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ResponseTimeout = timeout
	return c
}

// SetMaxIdleConnections sets how many open connections we keep for each host. 0 means the default, a negative value
// means no limit.
func (c *timeoutImpl) SetMaxIdleConnections(maxConnections int) Timeout {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.MaxIdleConnections = maxConnections
	return c
}
