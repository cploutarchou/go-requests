package go_requests

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// upperCase wraps a file and changes the data in Read. A program can encrypt an upload like this.
type upperCase struct{ multipart.File }

func newUpperCase(content string) io.Reader {
	return upperCase{struct {
		*io.SectionReader
		io.Closer
	}{SectionReader: io.NewSectionReader(strings.NewReader(content), 0, int64(len(content)))}}
}

func (r upperCase) Read(p []byte) (int, error) {
	n, err := r.File.Read(p)
	copy(p, bytes.ToUpper(p[:n]))
	return n, err
}

func TestBody_CustomReader(t *testing.T) {
	server := newServer(t, echo)
	res, err := Post(ctx, server.URL, WithBody(newUpperCase("secret"), ""))
	if got := decodeEcho(t, res, err).Body; got != "SECRET" {
		t.Errorf("sent %q, want what Read returns", got)
	}
	res, err = Post(ctx, server.URL, WithFile("f", "n", newUpperCase("secret")))
	if got := decodeEcho(t, res, err).Body; !strings.Contains(got, "SECRET") || strings.Contains(got, "secret") {
		t.Errorf("uploaded %q, want what Read returns", got)
	}
}

func TestBody_Empty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	for name, reader := range map[string]io.Reader{
		"strings": strings.NewReader(""), "bytes": bytes.NewReader(nil), "buffer": &bytes.Buffer{}, "file": file,
	} {
		if content := readerSource(reader); content.size != 0 || !content.reopen {
			t.Errorf("%s: size %d, reopen %v, want an empty body that can be sent again", name, content.size, content.reopen)
		}
	}
	// Files in /proc say that their size is 0, but they are not empty.
	if proc, err := os.Open("/proc/self/status"); err == nil {
		defer func() { _ = proc.Close() }()
		server := newServer(t, echo)
		res, err := Post(ctx, server.URL, WithBody(proc, ""))
		if got := decodeEcho(t, res, err).Body; !strings.Contains(got, "Name:") {
			t.Errorf("sent %q, want the content of the file", got)
		}
	}
}

func TestBody_SharedOption(t *testing.T) {
	server := newServer(t, echo)
	reader := strings.NewReader("content")
	option := WithBody(reader, "")
	_, _ = io.Copy(io.Discard, reader) // another request can read it at the same time
	res, err := Post(ctx, server.URL, option)
	if got := decodeEcho(t, res, err).Body; got != "content" {
		t.Errorf("sent %q, want content", got)
	}

	shared := []RequestOption{WithBody(strings.NewReader("the same for all"), "text/plain")}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := Post(ctx, server.URL, shared...)
			if err != nil {
				t.Error(err)
				return
			}
			var got echoed
			if _ = res.JSON(&got); got.Body != "the same for all" {
				t.Errorf("sent %q", got.Body)
			}
		}()
	}
	wg.Wait()
}

func TestUpload_BackslashInFileName(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, header, err := r.FormFile("f")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, header.Filename)
	})
	res, err := Post(ctx, server.URL, WithFile("f", `odd\`, strings.NewReader("x")))
	if err != nil || !res.OK() {
		t.Errorf("the server lost the file: %v, %v", res, err)
	}
}

func TestBody_Types(t *testing.T) {
	server := newServer(t, echo)
	session := NewSession(WithHeader("Content-Type", "text/plain")) // the type of the body must win
	form := url.Values{"a": {"1", "2"}, "b": {"x y"}}
	tests := map[string]struct {
		options         []RequestOption
		body, mediaType string
	}{
		"json":                   {[]RequestOption{WithJSON(map[string]int{"a": 1})}, `{"a":1}`, "application/json"},
		"form":                   {[]RequestOption{WithForm(form)}, "a=1&a=2&b=x+y", "application/x-www-form-urlencoded"},
		"reader":                 {[]RequestOption{WithBody(strings.NewReader("<a/>"), "application/xml")}, "<a/>", "application/xml"},
		"own type before":        {[]RequestOption{WithHeader("content-type", "application/ld+json"), WithJSON(1)}, "1", "application/ld+json"},
		"own type after":         {[]RequestOption{WithJSON(1), WithHeader("content-type", "application/ld+json")}, "1", "application/ld+json"},
		"no body":                {nil, "", "text/plain"},
		"empty body, known type": {[]RequestOption{WithBody(strings.NewReader(""), "application/xml")}, "", "application/xml"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			res, err := session.Post(ctx, server.URL, tt.options...)
			got := decodeEcho(t, res, err)
			if got.Body != tt.body || got.Headers.Get("Content-Type") != tt.mediaType {
				t.Errorf("sent %q as %q, want %q as %q", got.Body, got.Headers.Get("Content-Type"), tt.body, tt.mediaType)
			}
		})
	}
}

func TestUpload(t *testing.T) {
	type upload struct {
		Fields url.Values
		Files  map[string]string
		Length int64
	}
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		got := upload{Files: map[string]string{}, Length: r.ContentLength}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		got.Fields = r.MultipartForm.Value
		for field, headers := range r.MultipartForm.File {
			for _, header := range headers {
				f, _ := header.Open()
				content, _ := io.ReadAll(f)
				got.Files[field+"/"+header.Filename] += string(content)
			}
		}
		_ = json.NewEncoder(w).Encode(got)
	})
	path := filepath.Join(t.TempDir(), "report.csv")
	if err := os.WriteFile(path, []byte("skipped,a,b,c"), 0o600); err != nil {
		t.Fatal(err)
	}
	disk, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = disk.Close() }()
	if _, err := disk.Seek(int64(len("skipped,")), io.SeekStart); err != nil {
		t.Fatal(err)
	}

	res, err := Post(ctx, server.URL,
		WithHeader("Content-Type", "multipart/form-data"), // this has no boundary, so we have to replace it
		WithForm(url.Values{"id": {"7"}, "tag": {"x", "y"}}),
		WithFile("report", "report.csv", disk),
		WithFile("note", `we"ird.txt`, strings.NewReader("hello")),
	)
	if err != nil {
		t.Fatal(err)
	}
	var got upload
	if err := res.JSON(&got); err != nil {
		t.Fatalf("%v: %s", err, res)
	}
	if want := (url.Values{"id": {"7"}, "tag": {"x", "y"}}); !reflect.DeepEqual(got.Fields, want) {
		t.Errorf("fields = %v, want %v", got.Fields, want)
	}
	if want := map[string]string{"report/report.csv": "a,b,c", `note/we"ird.txt`: "hello"}; !reflect.DeepEqual(got.Files, want) {
		t.Errorf("files = %v, want %v", got.Files, want)
	}
	if got.Length <= 0 {
		t.Error("the upload has no Content-Length")
	}

	// We don't know the length of a stream, but it has to work too.
	res, err = Post(ctx, server.URL, WithFile("s", "s", io.LimitReader(strings.NewReader("streamed"), 100)))
	if err != nil {
		t.Fatal(err)
	}
	got = upload{}
	if err := res.JSON(&got); err != nil || got.Files["s/s"] != "streamed" || got.Length != -1 {
		t.Errorf("stream: got %+v, %v", got, err)
	}
}

func TestUpload_LineBreakInFileName(t *testing.T) {
	evil := "a\"\r\nX-Evil: 1\r\n\r\nbody"
	body, contentType, err := multipartSource(url.Values{evil: {"v"}}, []file{{field: evil, name: evil, content: bytesSource([]byte("x"))}})
	if err != nil {
		t.Fatal(err)
	}
	_, params, _ := mime.ParseMediaType(contentType)
	reader := multipart.NewReader(body.open(), params["boundary"])
	for i := 0; i < 2; i++ {
		part, err := reader.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		if part.Header.Get("X-Evil") != "" {
			t.Errorf("part %d has an injected header: %v", i, part.Header)
		}
	}
	if _, err := reader.NextPart(); !errors.Is(err, io.EOF) {
		t.Errorf("the form has an injected part: %v", err)
	}
}

func TestBody_NilReader(t *testing.T) {
	server := newServer(t, echo)
	res, err := Post(ctx, server.URL, WithBody(nil, "text/plain"))
	if got := decodeEcho(t, res, err).Body; got != "" {
		t.Errorf("body = %q", got)
	}
	if _, err := Post(ctx, server.URL, WithFile("field", "name", nil)); err != nil {
		t.Error(err)
	}
}
