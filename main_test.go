package go_requests

import (
	"net/http/httptest"
	"os"
	"testing"

	"github.com/cploutarchou/go-requests/internal/petstore"
)

// baseURL is the URL of the local test server.
var baseURL string

func TestMain(m *testing.M) {
	server := httptest.NewServer(petstore.Handler())
	baseURL = server.URL
	code := m.Run()
	server.Close()
	os.Exit(code)
}
