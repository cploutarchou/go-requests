package go_requests

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"sort"
	"strings"
)

// source is the content of a request body. An empty source means no body.
type source struct {
	open   func() io.Reader
	size   int64 // -1 if we don't know it
	reopen bool  // we can call open again, for a retry or a redirect
}

func bytesSource(b []byte) source {
	return source{open: func() io.Reader { return bytes.NewReader(b) }, size: int64(len(b)), reopen: true}
}

// readerSource finds the size of the content and checks if we can read it again. This works for files and for data in
// memory.
//
// It only trusts the types below. Another type can wrap one of them and change the data in its own Read method.
func readerSource(r io.Reader) source {
	var random interface {
		io.ReaderAt
		io.Seeker
	}
	stream := source{open: func() io.Reader { return r }, size: -1}
	switch r := r.(type) {
	case nil:
		return bytesSource(nil)
	case *bytes.Buffer:
		return bytesSource(r.Bytes())
	case *bytes.Reader:
		random = r
	case *strings.Reader:
		random = r
	case *io.SectionReader:
		random = r
	case *os.File:
		random = r
	default:
		return stream
	}
	start, err := random.Seek(0, io.SeekCurrent)
	if err != nil {
		return stream // for example a pipe
	}
	end, err := random.Seek(0, io.SeekEnd)
	if _, back := random.Seek(start, io.SeekStart); err != nil || back != nil {
		return stream
	}
	if end <= start {
		// Files in /proc say that their size is 0, but they are not empty.
		if n, err := random.ReadAt(make([]byte, 1), start); n > 0 || err != io.EOF {
			return stream
		}
		return bytesSource(nil)
	}
	// Each section has its own position. We can't just go back to the start of r, because net/http may still be reading it.
	open := func() io.Reader { return io.NewSectionReader(random, start, end-start) }
	return source{open: open, size: end - start, reopen: true}
}

// attach sets the body of the request.
func (s source) attach(req *http.Request) {
	if s.open == nil || s.size == 0 {
		return
	}
	req.Body, req.ContentLength = io.NopCloser(s.open()), s.size
	if s.reopen {
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(s.open()), nil }
	}
}

// join puts all parts into one source.
func join(parts []source) source {
	whole := source{reopen: true}
	for _, part := range parts {
		whole.reopen = whole.reopen && part.reopen
		if part.size < 0 || whole.size < 0 {
			whole.size = -1
		} else {
			whole.size += part.size
		}
	}
	whole.open = func() io.Reader {
		readers := make([]io.Reader, len(parts))
		for i, part := range parts {
			readers[i] = part.open()
		}
		return io.MultiReader(readers...)
	}
	return whole
}

// file is one file of an upload.
type file struct {
	field, name string
	content     source
}

// multipartSource builds a form with files. It also returns the content type. Files are read while we send them, so big
// files don't have to fit into memory.
func multipartSource(form url.Values, files []file) (source, string, error) {
	var (
		parts   []source
		pending bytes.Buffer
		writer  = multipart.NewWriter(&pending)
	)
	flush := func() {
		parts = append(parts, bytesSource(append([]byte(nil), pending.Bytes()...)))
		pending.Reset()
	}
	fields := make([]string, 0, len(form))
	for field := range form {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	for _, field := range fields {
		for _, value := range form[field] {
			part, err := writer.CreatePart(partHeader(field, "", ""))
			if err != nil {
				return source{}, "", err
			}
			if _, err := io.WriteString(part, value); err != nil {
				return source{}, "", err
			}
		}
	}
	for _, f := range files {
		if _, err := writer.CreatePart(partHeader(f.field, f.name, "application/octet-stream")); err != nil {
			return source{}, "", err
		}
		flush()
		parts = append(parts, f.content)
	}
	if err := writer.Close(); err != nil {
		return source{}, "", err
	}
	flush()
	return join(parts), writer.FormDataContentType(), nil
}

// quoteEscaper does the same as mime/multipart in Go 1.26. Older versions don't escape line breaks. A bad file name could
// then add its own headers to the form.
var quoteEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "%0D", "\n", "%0A")

func partHeader(field, name, contentType string) textproto.MIMEHeader {
	disposition := `form-data; name="` + quoteEscaper.Replace(field) + `"`
	if name != "" {
		disposition += `; filename="` + quoteEscaper.Replace(name) + `"`
	}
	header := textproto.MIMEHeader{"Content-Disposition": {disposition}}
	if contentType != "" {
		header.Set("Content-Type", contentType)
	}
	return header
}
