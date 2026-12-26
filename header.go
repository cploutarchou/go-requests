package go_requests

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// HeaderType is the type of the header. It is used to set the header value to the header object using the Set method.
type HeaderType string

const (
	//HeaderTypeAccept is the Accept header
	HeaderTypeAccept HeaderType = "Accept"
	//HeaderTypeAcceptCharset is the Accept-Charset header
	HeaderTypeAcceptCharset HeaderType = "Accept-Charset"
	//HeaderTypeAcceptEncoding is the Accept-Encoding header
	HeaderTypeAcceptEncoding HeaderType = "Accept-Encoding"
	//HeaderTypeAcceptLanguage is the Accept-Language header
	HeaderTypeAcceptLanguage HeaderType = "Accept-Language"
	//HeaderTypeAcceptRanges is the Accept-Ranges header
	HeaderTypeAcceptRanges HeaderType = "Accept-Ranges"
	//HeaderTypeAge is the Age header
	HeaderTypeAge HeaderType = "Age"
	//HeaderTypeAllow is the Allow header
	HeaderTypeAllow HeaderType = "Allow"
	//HeaderTypeContentDisposition is the Content-Disposition header
	HeaderTypeContentDisposition HeaderType = "Content-Disposition"
	//HeaderTypeContentEncoding is the Content-Encoding header
	HeaderTypeContentEncoding HeaderType = "Content-Encoding"
	//HeaderTypeContentLanguage is the Content-Language header
	HeaderTypeContentLanguage HeaderType = "Content-Language"
	//HeaderTypeContentLength is the Content-Length header
	HeaderTypeContentLength HeaderType = "Content-Length"
	//HeaderTypeContentLocation is the Content-Location header
	HeaderTypeContentLocation HeaderType = "Content-Location"
	//HeaderTypeContentMD5 is the Content-MD5 header
	HeaderTypeContentMD5 HeaderType = "Content-MD5"
	//HeaderTypeContentRange is the Content-Range header
	HeaderTypeContentRange HeaderType = "Content-Range"
	//HeaderTypeContentType is the Content-Type header
	HeaderTypeContentType HeaderType = "Content-Type"
	//HeaderTypeCookie is the Cookie header
	HeaderTypeCookie HeaderType = "Cookie"
	//HeaderTypeDate is the Date header
	HeaderTypeDate HeaderType = "Date"
	//HeaderTypeETag is the ETag header
	HeaderTypeETag HeaderType = "ETag"
	//HeaderTypeExpires is the Expires header
	HeaderTypeExpires HeaderType = "Expires"
)

// Headers is the interface for the http headers object of the http package of the standard library of Go (golang)
//
// Upper and lower case don't matter in header names. Set("content-type", v) and SetContentType(v) set the same header.
// You can use it from many goroutines.
type Headers interface {
	// Set sets a header to the header
	Set(key, value string) Headers
	// SetContentType sets the content type to the header
	SetContentType(contentType string) Headers
	// SetContentLength sets the content length to the header
	SetContentLength(contentLength int) Headers
	// SetContentDisposition sets the content disposition to the header
	SetContentDisposition(contentDisposition string) Headers
	// SetContentEncoding sets the content encoding to the header
	SetContentEncoding(contentEncoding string) Headers
	// SetContentLanguage sets the content language to the header
	SetContentLanguage(contentLanguage string) Headers
	// SetContentLocation sets the content location to the header
	SetContentLocation(contentLocation string) Headers
	// SetContentMD5 sets the content md5 to the header
	SetContentMD5(contentMD5 string) Headers
	// SetContentRange sets the content range to the header
	SetContentRange(contentRange string) Headers
	// SetCookie sets the cookie to the header
	SetCookie(cookie string) Headers
	// SetDate sets the date to the header
	SetDate(date string) Headers
	// SetETag sets the etag to the header
	SetETag(etag string) Headers
	// SetExpires sets the expires to the header
	SetExpires(expires string) Headers
	// SetAccept sets to accept to the header
	SetAccept(accept string) Headers
	// SetAcceptCharset sets to accept charset to the header
	SetAcceptCharset(acceptCharset string) Headers
	// SetAcceptEncoding sets to accept encoding to the header
	SetAcceptEncoding(acceptEncoding string) Headers
	// SetAcceptLanguage sets to accept language to the header
	SetAcceptLanguage(acceptLanguage string) Headers
	// SetAcceptRanges sets to accept ranges to the header
	SetAcceptRanges(acceptRanges string) Headers
	// SetAge sets the age to the header
	SetAge(age string) Headers
	// SetAllow sets to allow to the header
	SetAllow(allow string) Headers
	// SetCustom sets a custom header to the header
	SetCustom(key, value string) Headers
	// Get returns the value of the header
	Get(key string) string
	// Del deletes a header from the header
	Del(key string) Headers
	// Clone returns a clone of the header
	Clone() Headers
	// IsEmpty returns true if the header is empty
	IsEmpty() bool
	// IsSet returns true if the header is set
	IsSet() bool
	// String returns the string representation of the header
	String() string
	// Values returns a copy of all headers
	Values() map[string]string
	// Keys returns the keys of the header in alphabetical order
	Keys() []string
	// Len returns the length of the header
	Len() int
	// GetAll returns all Headers with key and value
	GetAll() map[string][]string
	//GetAllHttpHeaders returns all http headers as http.Header object
	GetAllHttpHeaders() http.Header
	//SetUserAgent sets the user agent to the header. An empty user agent restores the default one.
	SetUserAgent(userAgent string)
}

// headerImpl is the implementation of the Headers interface
type headerImpl struct {
	mu sync.RWMutex
	// values has the names like the caller wrote them. A name is only in here once, even with other upper or lower case.
	values map[string]string
}

// Set sets a header to the header object
// key is the key of the header
// value is the value of the header
// returns the header object
//
// Example:
//
//	header := NewHeaders()
//	header.Set("Content-Type", "application/json")
//	header.Set("Content-Length", "100")
func (h *headerImpl) Set(key, value string) Headers {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.values, h.find(key))
	h.values[key] = value
	return h
}

// find returns the name like it is stored in values. If it is not there, it returns the key. Lock h.mu before you call it.
func (h *headerImpl) find(key string) string {
	if _, ok := h.values[key]; ok {
		return key
	}
	for stored := range h.values {
		if strings.EqualFold(stored, key) {
			return stored
		}
	}
	return key
}

// SetContentType sets the content type to the header object
func (h *headerImpl) SetContentType(contentType string) Headers {
	return h.Set(string(HeaderTypeContentType), contentType)
}

// SetContentLength sets the content length to the header object
func (h *headerImpl) SetContentLength(contentLength int) Headers {
	return h.Set(string(HeaderTypeContentLength), strconv.Itoa(contentLength))
}

// SetContentDisposition sets the content disposition to the header object
func (h *headerImpl) SetContentDisposition(contentDisposition string) Headers {
	return h.Set(string(HeaderTypeContentDisposition), contentDisposition)
}

// SetContentEncoding sets the content encoding to the header object
func (h *headerImpl) SetContentEncoding(contentEncoding string) Headers {
	return h.Set(string(HeaderTypeContentEncoding), contentEncoding)
}

// SetContentLanguage sets the content language to the header object
func (h *headerImpl) SetContentLanguage(contentLanguage string) Headers {
	return h.Set(string(HeaderTypeContentLanguage), contentLanguage)
}

// SetContentLocation sets the content location to the header object
func (h *headerImpl) SetContentLocation(contentLocation string) Headers {
	return h.Set(string(HeaderTypeContentLocation), contentLocation)
}

// SetContentMD5 sets the content md5 to the header object
func (h *headerImpl) SetContentMD5(contentMD5 string) Headers {
	return h.Set(string(HeaderTypeContentMD5), contentMD5)
}

// SetContentRange sets the content range to the header object. The content range is a string in the format "bytes 0-100/1000"
func (h *headerImpl) SetContentRange(contentRange string) Headers {
	return h.Set(string(HeaderTypeContentRange), contentRange)
}

// SetCookie sets the cookie to the header object
func (h *headerImpl) SetCookie(cookie string) Headers {
	return h.Set(string(HeaderTypeCookie), cookie)
}

// SetDate sets the date to the header object
func (h *headerImpl) SetDate(date string) Headers {
	return h.Set(string(HeaderTypeDate), date)
}

// SetETag sets the etag to the header object
func (h *headerImpl) SetETag(etag string) Headers {
	return h.Set(string(HeaderTypeETag), etag)
}

// SetExpires sets the expires to the header object
func (h *headerImpl) SetExpires(expires string) Headers {
	return h.Set(string(HeaderTypeExpires), expires)
}

// SetAccept sets to accept to the header object
func (h *headerImpl) SetAccept(accept string) Headers {
	return h.Set(string(HeaderTypeAccept), accept)
}

// SetAcceptCharset sets to accept charset to the header object
func (h *headerImpl) SetAcceptCharset(acceptCharset string) Headers {
	return h.Set(string(HeaderTypeAcceptCharset), acceptCharset)
}

// SetAcceptEncoding sets to accept encoding to the header object
func (h *headerImpl) SetAcceptEncoding(acceptEncoding string) Headers {
	return h.Set(string(HeaderTypeAcceptEncoding), acceptEncoding)
}

// SetAcceptLanguage sets to accept language to the header object
func (h *headerImpl) SetAcceptLanguage(acceptLanguage string) Headers {
	return h.Set(string(HeaderTypeAcceptLanguage), acceptLanguage)
}

// SetAcceptRanges sets to accept ranges to the header object
func (h *headerImpl) SetAcceptRanges(acceptRanges string) Headers {
	return h.Set(string(HeaderTypeAcceptRanges), acceptRanges)
}

// SetAge sets the age to the header object
func (h *headerImpl) SetAge(age string) Headers {
	return h.Set(string(HeaderTypeAge), age)
}

// SetAllow sets to allow to the header object
func (h *headerImpl) SetAllow(allow string) Headers {
	return h.Set(string(HeaderTypeAllow), allow)
}

// SetCustom sets a custom header to the header object
func (h *headerImpl) SetCustom(key, value string) Headers {
	return h.Set(key, value)
}

// Get returns the value of the header
func (h *headerImpl) Get(key string) string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.values[h.find(key)]
}

// SetUserAgent sets the user agent to the header. If the user agent is empty, it will be set to the default user agent.
func (h *headerImpl) SetUserAgent(s string) {
	if s == "" {
		h.Del("User-Agent")
		return
	}
	h.Set("User-Agent", s)
}

// GetAllHttpHeaders returns all http headers as http.Header object
func (h *headerImpl) GetAllHttpHeaders() http.Header {
	h.mu.RLock()
	defer h.mu.RUnlock()
	headers := make(http.Header, len(h.values))
	for k, v := range h.values {
		headers.Set(k, v)
	}
	return headers
}

// Del deletes a header from the header object
func (h *headerImpl) Del(key string) Headers {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.values, h.find(key))
	return h
}

// Clone clones the header object
func (h *headerImpl) Clone() Headers {
	return &headerImpl{values: h.Values()}
}

// IsEmpty checks if the header object is empty
// returns true if the header object is empty, otherwise false
func (h *headerImpl) IsEmpty() bool {
	return h.Len() == 0
}

// IsSet checks if the header object has any header
func (h *headerImpl) IsSet() bool {
	return !h.IsEmpty()
}

// String returns all headers, one per line, in alphabetical order
func (h *headerImpl) String() string {
	values := h.Values()
	lines := make([]string, 0, len(values))
	for k, v := range values {
		lines = append(lines, k+": "+v)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// Values returns a copy of all headers
func (h *headerImpl) Values() map[string]string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	values := make(map[string]string, len(h.values))
	for k, v := range h.values {
		values[k] = v
	}
	return values
}

// Keys returns the keys of the header object in alphabetical order
func (h *headerImpl) Keys() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	keys := make([]string, 0, len(h.values))
	for k := range h.values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Len returns the length of the header object
func (h *headerImpl) Len() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.values)
}

// GetAll returns all headers as map of string and string array object (key, value) pairs of the header object as map
func (h *headerImpl) GetAll() map[string][]string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	all := make(map[string][]string, len(h.values))
	for k, v := range h.values {
		all[k] = []string{v}
	}
	return all
}

// NewHeaders returns a new header object
func NewHeaders() Headers {
	return &headerImpl{values: make(map[string]string)}
}
