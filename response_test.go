package go_requests

import (
	"bytes"
	"compress/gzip"
	"errors"
	"net/http"
	"net/url"
	"testing"
)

type named struct {
	Name string `json:"name" xml:"name" yaml:"name"`
}

func TestResponse_UnmarshalByContentType(t *testing.T) {
	const (
		jsonBody = `{"name":"doggie"}`
		xmlBody  = `<pet><name>doggie</name></pet>`
		yamlBody = "name: doggie\n"
	)
	tests := []struct {
		contentType string
		body        string
	}{
		{"application/json", jsonBody},
		{"application/json; charset=utf-8", jsonBody},
		{"Application/JSON;charset=UTF-8", jsonBody},
		{"application/json; charset", jsonBody},
		{"application/json, application/json", jsonBody},
		{"text/json", jsonBody},
		{"application/problem+json", jsonBody},
		{"application/vnd.api+json; ext=x", jsonBody},
		{"application/xml", xmlBody},
		{"text/xml; charset=utf-8", xmlBody},
		{"application/atom+xml", xmlBody},
		{"application/yaml", yamlBody},
		{"application/x-yaml", yamlBody},
		{"text/yaml", yamlBody},
		{"application/openapi+yaml", yamlBody},
	}
	for _, tt := range tests {
		t.Run(tt.contentType, func(t *testing.T) {
			res := &Response{contentType: tt.contentType, body: []byte(tt.body)}
			var got named
			if err := res.Unmarshal(&got); err != nil {
				t.Fatalf("Unmarshal() error = %v", err)
			}
			if got.Name != "doggie" {
				t.Errorf("Unmarshal() left the target as %+v", got)
			}
		})
	}
}

func TestResponse_UnmarshalWrongTarget(t *testing.T) {
	bodies := map[string]string{
		"application/json": `{"name":"doggie"}`,
		"application/xml":  `<pet><name>doggie</name></pet>`,
		"application/yaml": "name: doggie\n",
		"text/plain":       "doggie",
	}
	targets := map[string]interface{}{
		"struct value": named{},
		"nil":          nil,
		"nil pointer":  (*named)(nil),
	}
	for contentType, body := range bodies {
		for name, target := range targets {
			t.Run(contentType+" into "+name, func(t *testing.T) {
				res := &Response{contentType: contentType, body: []byte(body)}
				if err := res.Unmarshal(target); err == nil {
					t.Error("Unmarshal() error = nil, want an error")
				}
			})
		}
	}
}

func TestResponse_UnmarshalYAMLIntoMap(t *testing.T) {
	got := map[string]string{}
	if err := (&Response{body: []byte("name: doggie\n")}).UnmarshalYAML(got); err != nil {
		t.Fatal(err)
	}
	if got["name"] != "doggie" {
		t.Errorf("got %v", got)
	}
}

func TestResponse_UnmarshalText(t *testing.T) {
	res := &Response{contentType: "text/plain; charset=utf-8", body: []byte("http://example.com/a")}

	var s string
	if err := res.Unmarshal(&s); err != nil || s != "http://example.com/a" {
		t.Errorf("into *string: %q, %v", s, err)
	}
	var b []byte
	if err := res.Unmarshal(&b); err != nil || string(b) != "http://example.com/a" {
		t.Errorf("into *[]byte: %q, %v", b, err)
	}
	b[0] = 'X'
	if res.String() != "http://example.com/a" {
		t.Error("changing the []byte also changed the response")
	}
	var id textID
	if err := res.Unmarshal(&id); err != nil || id != "id:http://example.com/a" {
		t.Errorf("into a TextUnmarshaler: %q, %v", id, err)
	}
	var u url.URL
	if err := res.Unmarshal(&u); !errors.Is(err, ErrUnsupportedContentType) {
		t.Errorf("into an unrelated struct: %v, want ErrUnsupportedContentType", err)
	}
}

type textID string

func (t *textID) UnmarshalText(b []byte) error {
	*t = textID("id:" + string(b))
	return nil
}

func TestResponse_UnmarshalContentTypeErrors(t *testing.T) {
	var got named
	err := (&Response{contentType: "text/html; charset=utf-8", body: []byte("<p>")}).Unmarshal(&got)
	if !errors.Is(err, ErrUnsupportedContentType) || !errors.Is(err, UnsupportedContentType()) {
		t.Errorf("text/html: %v, want ErrUnsupportedContentType", err)
	}
	err = (&Response{body: []byte("x")}).Unmarshal(&got)
	if !errors.Is(err, ErrNoContentType) || !errors.Is(err, NoContentType()) {
		t.Errorf("no content type: %v, want ErrNoContentType", err)
	}
}

func TestResponse_ContentType(t *testing.T) {
	tests := map[string]ContentType{
		"":                                "",
		"application/json":                "application/json",
		"application/json; charset=utf-8": "application/json",
		"Text/HTML; charset=utf-8":        "text/html",
		"application/problem+json":        "application/problem+json",
		" image/png ":                     "image/png",
	}
	for header, want := range tests {
		if got := (&Response{contentType: header}).ContentType(); got != want {
			t.Errorf("ContentType() of %q = %q, want %q", header, got, want)
		}
	}
}

// A small gzip file can unzip to gigabytes.
func TestUnpack_Limit(t *testing.T) {
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	_, _ = writer.Write(make([]byte, 1000))
	_ = writer.Close()

	if got, err := unpack(packed.Bytes(), 1000); err != nil || len(got) != 1000 {
		t.Errorf("at the limit: %d bytes, %v", len(got), err)
	}
	if _, err := unpack(packed.Bytes(), 999); !errors.Is(err, ErrResponseTooLarge) {
		t.Errorf("above the limit: %v, want ErrResponseTooLarge", err)
	}
}

type tags map[string]bool

func (t tags) UnmarshalText(text []byte) error {
	t[string(text)] = true
	return nil
}

func TestResponse_UnmarshalLikeV103(t *testing.T) {
	var got named
	res := &Response{contentType: "text/plain, application/json", body: []byte(`{"name":"doggie"}`)}
	if err := res.Unmarshal(&got); err != nil || got.Name != "doggie" {
		t.Errorf("JSON as the second type: %+v, %v", got, err)
	}
	set := tags{}
	if err := (&Response{contentType: "text/plain", body: []byte("dog")}).Unmarshal(set); err != nil || !set["dog"] {
		t.Errorf("map with UnmarshalText: %v, %v", set, err)
	}
}

func TestResponse_BrokenGzip(t *testing.T) {
	res := &Response{header: http.Header{"Content-Encoding": {"gzip"}}, body: []byte("this is certainly not gzip")}
	var v interface{}
	for _, contentType := range []string{"application/json", "application/xml", "application/yaml", "text/plain"} {
		res.contentType = contentType
		if err := res.Unmarshal(&v); !errors.Is(err, gzip.ErrHeader) {
			t.Errorf("%s: error = %v, want gzip.ErrHeader", contentType, err)
		}
	}
}
