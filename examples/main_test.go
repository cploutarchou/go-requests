package examples

import (
	"net/http/httptest"
	"os"
	"testing"

	"github.com/cploutarchou/go-requests/internal/petstore"
)

func TestMain(m *testing.M) {
	server := httptest.NewServer(petstore.Handler())
	baseURL = server.URL
	code := m.Run()
	server.Close()
	os.Exit(code)
}
