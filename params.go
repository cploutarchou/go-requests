package go_requests

import (
	"net/url"
	"sync"
)

// QueryParams holds the query parameters for the next request. After that request they are gone.
//
// You can use it from many goroutines, but they all share the same parameters. If you send requests with different
// parameters at the same time, use a Session and WithParam.
type QueryParams interface {
	// Add adds the key, value pair to the query params.
	// If the key already exists, the value will be appended to the existing values.
	Add(key, value string) QueryParams
	// Set sets the key, value pair to the query params.
	// If the key already exists, the value will be replaced with the new value.
	Set(key, value string) QueryParams
	// Get gets the first value associated with the given key.
	// If there are no values associated with the key, Get returns "".
	Get(key string) string
	// Del deletes the values associated with key.
	Del(key string) QueryParams
	// Values returns a copy with the first value of every key.
	Values() map[string]string
	// Clone returns a copy of the QueryParams.
	Clone() QueryParams
	// Reset removes all query params.
	Reset() QueryParams
	// Len returns the number of keys.
	Len() int
}

// queryParams is the implementation of QueryParams.
type queryParams struct {
	mu     sync.Mutex
	values url.Values
}

// Add adds a value to the key. Old values stay.
func (q *queryParams) Add(key, value string) QueryParams {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.values.Add(key, value)
	return q
}

// Set sets the value of the key. Old values are gone.
func (q *queryParams) Set(key, value string) QueryParams {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.values.Set(key, value)
	return q
}

// Get returns the first value of the key, or "" if there is none.
func (q *queryParams) Get(key string) string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.values.Get(key)
}

// Del removes the key and all its values.
func (q *queryParams) Del(key string) QueryParams {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.values.Del(key)
	return q
}

// Values returns a copy with the first value of every key.
func (q *queryParams) Values() map[string]string {
	q.mu.Lock()
	defer q.mu.Unlock()
	first := make(map[string]string, len(q.values))
	for key := range q.values {
		first[key] = q.values.Get(key)
	}
	return first
}

// Clone returns a copy.
func (q *queryParams) Clone() QueryParams {
	q.mu.Lock()
	defer q.mu.Unlock()
	return &queryParams{values: cloneValues(q.values)}
}

// Reset removes all query params.
func (q *queryParams) Reset() QueryParams {
	q.take()
	return q
}

// Len returns the number of keys.
func (q *queryParams) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.values)
}

// take returns the encoded params and removes them. It does both in one step, so two requests can't send the same params.
func (q *queryParams) take() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.values) == 0 {
		return ""
	}
	encoded := q.values.Encode()
	q.values = make(url.Values)
	return encoded
}

// NewQueryParams returns a new QueryParams. It is used to add, set, get, delete and clone query params.
func NewQueryParams() QueryParams {
	return newQueryParams()
}

func newQueryParams() *queryParams {
	return &queryParams{values: make(url.Values)}
}

func cloneValues(values url.Values) url.Values {
	clone := make(url.Values, len(values))
	for key, all := range values {
		clone[key] = append([]string(nil), all...)
	}
	return clone
}
