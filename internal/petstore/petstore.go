// Package petstore is a small test server for the examples. With it, the tests don't need the internet.
package petstore

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const jsonPet = `{"photoUrls":["p1","p2"],"name":"doggie","id":2120587645724039353,` +
	`"category":{"name":"dogs","id":539671675299848755},"tags":[{"name":"small","id":4941848864028593224}],"status":"sold"}`

const xmlPet = `<row><photoUrls>p1</photoUrls><name>doggie</name><id>354804486012789700</id>` +
	`<category><name>dogs</name><id>8246948085462909000</id></category><status>available</status></row>`

// Handler returns the test server. It does not accept query parameters that should not be there. So a test fails if a
// parameter goes from one request into the next one.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != http.MethodHead {
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/pet/findByTags", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.Method != http.MethodGet || query.Get("tags") == "" || len(query) != 1 {
			http.Error(w, "want GET with only a tags parameter, got "+r.Method+" "+r.URL.String(), http.StatusBadRequest)
			return
		}
		if r.Header.Get("Accept") == "application/xml" {
			w.Header().Set("Content-Type", "application/xml")
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8" ?><root>%s</root>`, strings.Repeat(xmlPet, 2))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, "[%s]", strings.TrimSuffix(strings.Repeat(jsonPet+",", 5), ","))
	})
	mux.HandleFunc("/store/order", func(w http.ResponseWriter, r *http.Request) {
		if body, ok := jsonBody(w, r, http.MethodPost); ok {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
		}
	})
	mux.HandleFunc("/pet", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := jsonBody(w, r, http.MethodPut); ok {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"code":200,"status":"ok"}`)
		}
	})
	return mux
}

// jsonBody returns the body of the request. If the request is wrong, it sends an error to the client.
func jsonBody(w http.ResponseWriter, r *http.Request, method string) ([]byte, bool) {
	body, err := io.ReadAll(r.Body)
	if err != nil || r.Method != method || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || !json.Valid(body) {
		http.Error(w, fmt.Sprintf("want %s with a json body and no query, got %s %s %q", method, r.Method, r.URL, body), http.StatusBadRequest)
		return nil, false
	}
	return body, true
}
