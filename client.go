package go_requests

import (
	"context"
	"net/http"
)

type Method string

// goHTTPClient is the default implementation of the Client interface
// it is used to make http requests
type goHTTPClient struct {
	builder     *builderImpl
	queryParams *queryParams
}

// Client is an interface for http client
//
// You can use a Client from many goroutines. Clients with the same settings share their connections.
type Client interface {
	// QueryParams returns the query parameters for the next request.
	QueryParams() QueryParams
	// DisableTimeouts turns the timeouts off. They stay off until you call EnableTimeouts.
	DisableTimeouts()
	// EnableTimeouts turns the timeouts on again.
	EnableTimeouts()
	// Headers returns the headers for all requests.
	Headers() Headers

	// The headers you pass here are only for this request. They replace client headers with the same name.

	Get(url string, headers ...http.Header) (*Response, error)
	Post(url string, body []byte, headers ...http.Header) (*Response, error)
	Put(url string, body []byte, headers ...http.Header) (*Response, error)
	Patch(url string, body []byte, headers ...http.Header) (*Response, error)
	Delete(url string, body []byte, headers ...http.Header) (*Response, error)
	Head(url string, body []byte, headers ...http.Header) (*Response, error)
}

// QueryParams returns the query parameters for the next request.
func (c *goHTTPClient) QueryParams() QueryParams {
	return c.queryParams
}

func (c *goHTTPClient) Get(url string, headers ...http.Header) (*Response, error) {
	return c.do(http.MethodGet, url, nil, headers)
}

func (c *goHTTPClient) Post(url string, body []byte, headers ...http.Header) (*Response, error) {
	return c.do(http.MethodPost, url, body, headers)
}

func (c *goHTTPClient) Put(url string, body []byte, headers ...http.Header) (*Response, error) {
	return c.do(http.MethodPut, url, body, headers)
}

func (c *goHTTPClient) Delete(url string, body []byte, headers ...http.Header) (*Response, error) {
	return c.do(http.MethodDelete, url, body, headers)
}

func (c *goHTTPClient) Patch(url string, body []byte, headers ...http.Header) (*Response, error) {
	return c.do(http.MethodPatch, url, body, headers)
}

func (c *goHTTPClient) Head(url string, body []byte, headers ...http.Header) (*Response, error) {
	return c.do(http.MethodHead, url, body, headers)
}

// DisableTimeouts disables the timeouts for the client requests. They stay off until you call EnableTimeouts.
// Example:
//
//	client.DisableTimeouts()
//	response, err := client.Get("https://www.google.com")
//	if err != nil {
//		log.Fatal(err)
//	}
func (c *goHTTPClient) DisableTimeouts() {
	c.builder.Timeout.Disable()
}

// EnableTimeouts turns the timeouts on again.
func (c *goHTTPClient) EnableTimeouts() {
	c.builder.Timeout.Enable()
}

// getClient returns the http.Client for the next request.
func (c *goHTTPClient) getClient() *http.Client {
	if custom := c.builder.cstClient; custom != nil {
		client := *custom // this is not our client, so we change a copy
		client.CheckRedirect = keepCredentials(custom.CheckRedirect, true)
		return &client
	}
	timeout := c.builder.Timeout.GetRequestTimeout()
	return &http.Client{
		Timeout:       nonNegative(timeout),
		CheckRedirect: keepCredentials(nil, true),
		Transport: sharedTransport(poolConfig{
			connectTimeout:  timeout,
			responseTimeout: c.builder.Timeout.GetResponseTimeout(),
			maxIdlePerHost:  c.builder.Timeout.GetMaxIdleConnections(),
		}),
	}
}

// Headers returns the headers for all requests.
func (c *goHTTPClient) Headers() Headers {
	return c.builder.Headers()
}

// do is the main method to make the request
// It returns the response and an error if something goes wrong
// It is private because it is only used by the public methods
func (c *goHTTPClient) do(method Method, url string, body []byte, headers []http.Header) (*Response, error) {
	request := call{
		client: c.getClient(),
		method: string(method),
		url:    url,
		query:  c.queryParams.take(),
		header: c.getHeaders(headers),
	}
	if body != nil {
		request.body = bytesSource(body)
	}
	return request.do(context.Background())
}

// getHeaders returns the Headers of the client and the Headers of this request. If a header is in both, we use the value
// from the request.
func (c *goHTTPClient) getHeaders(headers []http.Header) http.Header {
	res := c.builder.header.GetAllHttpHeaders()
	for _, header := range headers {
		for key, values := range header {
			if len(values) > 0 {
				res[http.CanonicalHeaderKey(key)] = append([]string(nil), values...)
			}
		}
	}
	return res
}
