package go_requests

import (
	"bytes"
	"compress/gzip"
	"encoding"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"go.yaml.in/yaml/v2"
)

// ContentType of the response to determine the unmarshal method.
type ContentType string

const (
	// jsonContentType is the content type for json.
	jsonContentType ContentType = "application/json"
	// xmlContentType is the content type for xml.
	xmlContentType ContentType = "application/xml"
	// yamlContentType is the content type for yaml.
	yamlContentType ContentType = "application/yaml"
	// textContentType is the content type for text.
	textContentType ContentType = "text/plain"
	// noneContentType is the content type for none.
	noneContentType ContentType = ""
)

// Response is the struct that holds the response of the HTTP request.
//
//   - It contains the HTTP status code, HTTP header, HTTP status, and response body.
//   - The response body can be read into a struct using the JSON, Unmarshal or UnmarshalYAML methods.
//   - The response body can be converted into a string using the String method.
//   - The response body can be read as a []byte using the Bytes method.
//   - The HTTP status code can be retrieved using the StatusCode method.
//   - The HTTP header can be retrieved using the Header method.
//   - The HTTP status can be retrieved using the Status method.
type Response struct {
	statusCode  int
	status      string
	header      http.Header
	body        []byte
	contentType string

	method  string
	url     *url.URL
	history []*Response
	elapsed time.Duration
	limit   int64 // for a body that is still zipped, 0 means default, negative means no limit
}

// newResponse creates the response without the body. req is the first request we sent.
func newResponse(req *http.Request, raw *http.Response, elapsed time.Duration) *Response {
	last := raw.Request
	if last == nil { // some test transports don't set it
		last = req
	}
	res := describe(last, raw)
	res.elapsed = elapsed
	// After a redirect, the request has a link to the response before it.
	for redirect := last.Response; redirect != nil && redirect.Request != nil; redirect = redirect.Request.Response {
		res.history = append([]*Response{describe(redirect.Request, redirect)}, res.history...)
	}
	return res
}

func describe(req *http.Request, raw *http.Response) *Response {
	return &Response{
		statusCode:  raw.StatusCode,
		status:      raw.Status,
		header:      raw.Header,
		contentType: raw.Header.Get("Content-Type"),
		method:      req.Method,
		url:         req.URL,
	}
}

// StatusCode returns the HTTP status code of the response.
func (r *Response) StatusCode() int {
	return r.statusCode
}

// Header returns the HTTP header of the response.
func (r *Response) Header() http.Header {
	return r.header
}

// Bytes returns the response body in []byte format.
//
// If you use NewBuilder and set the Accept-Encoding header yourself, the body can still be zipped. Unmarshal and JSON
// unzip it for you.
func (r *Response) Bytes() []byte {
	return r.body
}

// Status returns the HTTP status of the response.
func (r *Response) Status() string {
	return r.status
}

// String returns a response body in string format.
func (r *Response) String() string {
	return string(r.body)
}

// OK returns true if the status is below 400.
func (r *Response) OK() bool {
	return r.statusCode < http.StatusBadRequest
}

// RaiseForStatus returns an *HTTPError for a 4xx or 5xx status. For all others it returns nil.
func (r *Response) RaiseForStatus() error {
	if r.OK() {
		return nil
	}
	return &HTTPError{Response: r}
}

// JSON reads the body as JSON into v. v must be a pointer. It does not check the content type.
func (r *Response) JSON(v interface{}) error {
	body, err := r.content()
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// content returns the body. If it is still zipped, it unzips it first.
func (r *Response) content() ([]byte, error) {
	if !isGzip(r.header) {
		return r.body, nil
	}
	switch {
	case r.limit == 0:
		return unpack(r.body, defaultMaxResponseSize)
	case r.limit < 0:
		return unpack(r.body, math.MaxInt64)
	default:
		return unpack(r.body, r.limit)
	}
}

// unpack unzips a gzip body. It returns ErrResponseTooLarge if there is too much data.
func unpack(body []byte, limit int64) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("unable to decompress the response body: %w", err)
	}
	return io.ReadAll(&limitedReader{reader: reader, limit: limit, left: limit})
}

// URL returns the URL of the response. After a redirect this is the last URL.
func (r *Response) URL() string {
	if r.url == nil {
		return ""
	}
	return r.url.String()
}

// History returns the redirects before this response. The first one is the oldest. They have no body.
func (r *Response) History() []*Response {
	return r.history
}

// Cookies returns the cookies from this response.
func (r *Response) Cookies() []*http.Cookie {
	return (&http.Response{Header: r.header}).Cookies()
}

// Elapsed returns the time from sending the request until we got the response headers. It includes redirects, but not
// reading the body or earlier tries.
func (r *Response) Elapsed() time.Duration {
	return r.elapsed
}

// ContentType returns the content type in lower case and without the charset, for example "application/json" or
// "text/html". It is empty if the response has no Content-Type header.
func (r *Response) ContentType() ContentType {
	media := r.contentType
	if i := strings.IndexAny(media, ";,"); i >= 0 {
		media = media[:i]
	}
	return ContentType(strings.ToLower(strings.TrimSpace(media)))
}

// format returns which decoder to use. It is empty if we don't have one.
func (r *Response) format() ContentType {
	// Some servers send more than one type, so look at the full header for the common ones.
	header, media := strings.ToLower(r.contentType), string(r.ContentType())
	switch {
	case strings.Contains(header, "application/json"), media == "text/json", strings.HasSuffix(media, "+json"):
		return jsonContentType
	case strings.Contains(header, "application/xml"), media == "text/xml", strings.HasSuffix(media, "+xml"):
		return xmlContentType
	case strings.Contains(header, "application/yaml"), media == "application/x-yaml", media == "text/yaml",
		media == "text/x-yaml", strings.HasSuffix(media, "+yaml"):
		return yamlContentType
	case media == "text/plain":
		return textContentType
	default:
		return noneContentType
	}
}

// Unmarshal reads the body into v. v must be a pointer. It looks at the content type to find the right format:
//   - JSON: application/json, text/json and everything with +json at the end, like application/problem+json
//   - XML: application/xml, text/xml and everything with +xml at the end
//   - YAML: application/yaml, application/x-yaml, text/yaml and everything with +yaml at the end
//   - Text: text/plain. Here v can be a *string, a *[]byte or an encoding.TextUnmarshaler
//
// It returns ErrNoContentType if there is no content type, and ErrUnsupportedContentType for all other types.
func (r *Response) Unmarshal(v interface{}) ErrorContentType {
	switch r.format() {
	case jsonContentType:
		return r.JSON(v)
	case xmlContentType:
		return r.unmarshalXML(v)
	case yamlContentType:
		return r.UnmarshalYAML(v)
	case textContentType:
		return r.unmarshalText(v)
	default:
		if r.ContentType() == noneContentType {
			return ErrNoContentType
		}
		return fmt.Errorf("%w: %s", ErrUnsupportedContentType, r.ContentType())
	}
}

// unmarshalXML unmarshal the response body into the given interface.
func (r *Response) unmarshalXML(v interface{}) error {
	if err := checkTarget(v, reflect.Ptr); err != nil {
		return err
	}
	body, err := r.content()
	if err != nil {
		return err
	}
	return xml.Unmarshal(body, v)
}

// UnmarshalYAML reads the body as YAML into v. v must be a pointer or a map. It does not check the content type.
func (r *Response) UnmarshalYAML(v interface{}) error {
	// Without this check, the yaml package can panic.
	if err := checkTarget(v, reflect.Ptr, reflect.Map); err != nil {
		return err
	}
	body, err := r.content()
	if err != nil {
		return err
	}
	return yaml.Unmarshal(body, v)
}

// unmarshalText puts the text of the body into the given interface.
func (r *Response) unmarshalText(v interface{}) error {
	// Only check for nil here. A TextUnmarshaler does not have to be a pointer, it can also be a map.
	if value := reflect.ValueOf(v); value.Kind() == reflect.Ptr && value.IsNil() {
		return checkTarget(v, reflect.Ptr)
	}
	body, err := r.content()
	if err != nil {
		return err
	}
	switch target := v.(type) {
	case encoding.TextUnmarshaler:
		return target.UnmarshalText(body)
	case *string:
		*target = string(body)
	case *[]byte:
		*target = append([]byte(nil), body...)
	default:
		return fmt.Errorf("%w: cannot store %s in %T", ErrUnsupportedContentType, textContentType, v)
	}
	return nil
}

// checkTarget returns an error if v is nil or not one of these kinds.
func checkTarget(v interface{}, kinds ...reflect.Kind) error {
	value := reflect.ValueOf(v)
	for _, kind := range kinds {
		if value.Kind() == kind && !value.IsNil() {
			return nil
		}
	}
	return fmt.Errorf("cannot unmarshal into %T: a non-nil pointer is required", v)
}
