package go_requests

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGetHeaders(t *testing.T) {
	// Initialization
	builder := NewBuilder()
	builder.Headers().
		SetContentType("application/json").
		SetAcceptEncoding("gzip").
		SetAcceptCharset("utf-8").
		SetCustom("User-Agent", "the-best-http-goHttpClient").
		SetCustom("X-Request-ID", "ABC123")
	headers := builder.Headers()
	// Validation
	if headers.Len() != 5 {
		t.Errorf("expected 5 Headers. Provided only %d", headers.Len())
	}
	if headers.Get("X-Request-ID") != "ABC123" {
		t.Errorf("expected 'X-Request-ID' header. Provided %s", headers.Get("X-Request-ID"))
	}
	if headers.Get("Content-Type") != "application/json" {
		t.Errorf("expected 'Content-Type' header. Provided %s", headers.Get("Content-Type"))
	}
	if headers.Get("User-Agent") != "the-best-http-goHttpClient" {
		t.Errorf("expected 'User-Agent' header. Provided %s", headers.Get("User-Agent"))
	}
	if headers.Get("Accept-Encoding") != "gzip" {
		t.Errorf("expected 'Accept-Encoding' header. Provided %s", headers.Get("Accept-Encoding"))
	}

	if headers.Get("Accept-Charset") != "utf-8" {
		t.Errorf("expected 'Accept-Charset' header. Provided %s", headers.Get("Accept-Charset"))
	}
}

func Test_goHTTPClient_getHeaders(t *testing.T) {
	type fields struct {
		builder builderImpl
	}
	builder := builderImpl{
		header:  NewHeaders(),
		Timeout: newTimeouts(),
	}
	builderNoHeaders := builderImpl{
		header:  nil,
		Timeout: newTimeouts(),
	}
	builder.header = builder.Headers().SetContentType("application/json")
	tests := []struct {
		name   string
		fields fields
		want   http.Header
	}{
		{name: "empty", fields: fields{builder: builderNoHeaders}, want: http.Header{}},
		{name: "set", fields: fields{builder: builder}, want: http.Header{"Content-Type": []string{"application/json"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &goHTTPClient{
				builder: &tt.fields.builder,
			}
			if tt.name == "set" {
				//check if the headers content type is set to application/json
				if c.builder.header.Get("Content-Type") != "application/json" {
					t.Errorf("invalid content type. Provided %s", c.builder.header.Get("Content-Type"))
				}
				if c.builder.header.Len() != 1 {
					t.Errorf("invalid header length. Provided %d", c.builder.header.Len())
				}
			}
			if tt.name == "empty" {
				//check if the headers content type is set to application/json
				if c.builder.header != nil {
					t.Errorf("invalid content type. Provided %s", c.builder.header.Get("Content-Type"))
				}
			}
		})
	}
}

// An error page stays in memory, so it needs the limit too.
func TestOutput_ErrorPageHasLimit(t *testing.T) {
	status := http.StatusInternalServerError
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "104857601") // one byte more than 100 MiB
		w.WriteHeader(status)
		_, _ = io.WriteString(w, "start")
	})
	var out bytes.Buffer
	if _, err := Get(ctx, server.URL, WithOutput(&out)); !errors.Is(err, ErrResponseTooLarge) {
		t.Errorf("error page: %v, want ErrResponseTooLarge", err)
	}
	// The output has no limit. We only get an error here because the connection breaks.
	status = http.StatusOK
	if _, err := Get(ctx, server.URL, WithOutput(&out)); !errors.Is(err, io.ErrUnexpectedEOF) || out.String() != "start" {
		t.Errorf("output: %v with %q, want io.ErrUnexpectedEOF", err, out.String())
	}
}

func TestGzip_Range(t *testing.T) {
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	_, _ = writer.Write(bytes.Repeat([]byte("content "), 100))
	_ = writer.Close()
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(packed.Bytes()))
	})
	for _, options := range [][]RequestOption{nil, {WithHeader("Accept-Encoding", "gzip")}} {
		res, err := Get(ctx, server.URL, append(options, WithHeader("Range", "bytes=5-20"))...)
		if err != nil || !bytes.Equal(res.Bytes(), packed.Bytes()[5:21]) {
			t.Errorf("got %v, %v, want the 16 bytes as they are", res, err)
		}
	}
}

func TestGzip_Limit(t *testing.T) {
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	_, _ = io.WriteString(writer, `"`+strings.Repeat("a", 5000)+`"`)
	_ = writer.Close()
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(packed.Bytes())
	})
	session := NewSession(WithHTTPClient(&http.Client{Transport: &http.Transport{DisableCompression: true}}))
	for limit, tooLarge := range map[int64]bool{2000: true, 6000: false, 0: false} {
		res, err := session.Get(ctx, server.URL, WithMaxResponseSize(limit))
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if err := res.JSON(&got); errors.Is(err, ErrResponseTooLarge) != tooLarge || !tooLarge && len(got) != 5000 {
			t.Errorf("limit %d: %d bytes, %v", limit, len(got), err)
		}
	}
}

func TestGzip_ManyAcceptEncodingValues(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		writer := gzip.NewWriter(w)
		_, _ = io.WriteString(writer, "content")
		_ = writer.Close()
	})
	res, err := Get(ctx, server.URL, WithHeader("Accept-Encoding", "br", "GZIP"))
	if err != nil || res.String() != "content" {
		t.Errorf("got %q, %v", res, err)
	}
}

func TestMaxResponseSize(t *testing.T) {
	big := bytes.Repeat([]byte("x"), 1000)
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gzip":
			w.Header().Set("Content-Encoding", "gzip")
			zip := gzip.NewWriter(w)
			_, _ = zip.Write(big)
			_ = zip.Close()
		case "/chunked":
			_, _ = w.Write(big[:500])
			w.(http.Flusher).Flush()
			_, _ = w.Write(big[500:])
		default:
			w.Header().Set("Content-Length", "1000")
			_, _ = w.Write(big)
		}
	})
	for _, path := range []string{"/length", "/chunked", "/gzip"} {
		for _, gz := range []string{"", "gzip"} { // without this header net/http unzips the body, with it we do
			options := []RequestOption{WithMaxResponseSize(999)}
			if gz != "" {
				options = append(options, WithHeader("Accept-Encoding", gz))
			}
			if _, err := Get(ctx, server.URL+path, options...); !errors.Is(err, ErrResponseTooLarge) {
				t.Errorf("%s %s: error = %v, want ErrResponseTooLarge", path, gz, err)
			}
			res, err := Get(ctx, server.URL+path, append(options, WithMaxResponseSize(1000))...)
			if err != nil || !bytes.Equal(res.Bytes(), big) {
				t.Errorf("%s %s: a body of exactly the limit failed: %v", path, gz, err)
			}
		}
	}
	var out bytes.Buffer
	if _, err := Get(ctx, server.URL, WithOutput(&out), WithMaxResponseSize(10)); !errors.Is(err, ErrResponseTooLarge) {
		t.Errorf("WithOutput: error = %v, want ErrResponseTooLarge", err)
	}
	if res, err := Head(ctx, server.URL, WithMaxResponseSize(10)); err != nil || res.Header().Get("Content-Length") != "1000" {
		t.Errorf("HEAD failed: %v", err)
	}
}

func TestMaxResponseSize_BigNumber(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "content") })
	res, err := Get(ctx, server.URL, WithMaxResponseSize(math.MaxInt64))
	if err != nil || res.String() != "content" {
		t.Errorf("got %v, %v", res, err)
	}
}

// A HEAD response has a Content-Length, but no body.
func TestHead_UsesNoMemory(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Length", "5000000000") })
	res, err := Head(ctx, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if got := cap(res.Bytes()); got > 4096 {
		t.Errorf("reserved %d bytes for a response without a body", got)
	}
}

func TestGzip(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip")
		if r.Method == http.MethodHead {
			return
		}
		zip := gzip.NewWriter(w)
		_, _ = io.WriteString(zip, `{"name":"doggie"}`)
		_ = zip.Close()
	})
	decoded := func(res *Response) {
		t.Helper()
		var a, b named
		if err := res.Unmarshal(&a); err != nil || a.Name != "doggie" {
			t.Errorf("Unmarshal() = %+v, %v", a, err)
		}
		if err := res.JSON(&b); err != nil || b.Name != "doggie" {
			t.Errorf("JSON() = %+v, %v", b, err)
		}
	}
	res, err := Get(ctx, server.URL, WithHeader("Accept-Encoding", "gzip"))
	if err != nil {
		t.Fatal(err)
	}
	decoded(res)
	if res.String() != `{"name":"doggie"}` || res.Header().Get("Content-Encoding") != "" {
		t.Errorf("a session left the body compressed: %q, %v", res, res.Header())
	}
	if _, err := Head(ctx, server.URL, WithHeader("Accept-Encoding", "gzip")); err != nil {
		t.Errorf("HEAD: %v", err)
	}

	// Old programs may unzip Bytes themselves, so we must not do it for them.
	builder := NewBuilder()
	builder.Headers().SetAcceptEncoding("gzip")
	res, err = builder.Build().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	decoded(res)
	reader, err := gzip.NewReader(bytes.NewReader(res.Bytes()))
	if err != nil {
		t.Fatalf("Bytes() is not zipped any more: %v", err)
	}
	if body, _ := io.ReadAll(reader); string(body) != `{"name":"doggie"}` || res.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("Bytes() holds %q", body)
	}
}

func TestOutput(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.Error(w, "no such file", http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, "content")
	})
	var out bytes.Buffer
	res, err := Get(ctx, server.URL, WithOutput(&out))
	if err != nil || out.String() != "content" || len(res.Bytes()) != 0 {
		t.Errorf("output = %q, body = %q, %v", out.String(), res, err)
	}
	out.Reset()
	res, err = Get(ctx, server.URL+"/missing", WithOutput(&out))
	if err != nil || out.Len() != 0 || res.String() != "no such file\n" {
		t.Errorf("an error page went to the output: %q, body = %q, %v", out.String(), res, err)
	}
}
