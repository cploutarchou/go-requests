package go_requests_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"

	requests "github.com/cploutarchou/go-requests"
)

func ExampleGet() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"name": "doggie", "page": %q}`, r.URL.Query().Get("page"))
	}))
	defer server.Close()

	res, err := requests.Get(context.Background(), server.URL,
		requests.WithParam("page", "2"),
		requests.WithTimeout(5*time.Second),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	var pet struct{ Name, Page string }
	if err := res.JSON(&pet); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(res.StatusCode(), pet.Name, pet.Page)
	// Output: 200 doggie 2
}

func ExampleResponse_RaiseForStatus() {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()

	res, err := requests.Get(context.Background(), server.URL)
	if err != nil {
		fmt.Println(err)
		return
	}
	var httpErr *requests.HTTPError
	if err := res.RaiseForStatus(); errors.As(err, &httpErr) {
		fmt.Println(httpErr.Response.StatusCode(), httpErr.Response.String())
	}
	// Output: 404 404 page not found
}

func ExampleNewSession() {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts++; attempts < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprint(w, r.Header.Get("Authorization"))
	}))
	defer server.Close()

	// Create the session once. You can use it from many goroutines.
	session := requests.NewSession(
		requests.WithBearerToken("my-token"),
		requests.WithRetry(requests.RetryPolicy{MaxRetries: 3, MinWait: time.Millisecond}),
	)
	res, err := session.Get(context.Background(), server.URL)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%s after %d attempts\n", res, attempts)
	// Output: Bearer my-token after 3 attempts
}

func ExampleWithFile() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		file, header, err := r.FormFile("report")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		content, _ := io.ReadAll(file)
		_, _ = fmt.Fprintf(w, "%s from %s: %s", header.Filename, r.FormValue("author"), content)
	}))
	defer server.Close()

	res, err := requests.Post(context.Background(), server.URL,
		requests.WithForm(map[string][]string{"author": {"Ada"}}),
		requests.WithFile("report", "report.csv", strings.NewReader("a,b,c")),
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(res)
	// Output: report.csv from Ada: a,b,c
}

func ExampleWithOutput() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintln(w, "a very large file")
	}))
	defer server.Close()

	// You can use any io.Writer, for example a file.
	res, err := requests.Get(context.Background(), server.URL, requests.WithOutput(os.Stdout))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(res.OK())
	// Output:
	// a very large file
	// true
}
