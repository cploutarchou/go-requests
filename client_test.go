package go_requests

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func Test_goHTTPClient_Get(t *testing.T) {
	type args struct {
		tag string
	}
	type PetTag struct {
		PhotoUrls []string `json:"photoUrls"`
		Name      string   `json:"name"`
		ID        int64    `json:"id"`
		Category  struct {
			Name string `json:"name"`
			ID   int64  `json:"id"`
		} `json:"category"`
		Tags []struct {
			Name string `json:"name"`
			ID   int64  `json:"id"`
		} `json:"tags"`
		Status string `json:"status"`
	}
	type PetsTags []PetTag
	tests := []struct {
		name    string
		args    args
		want    int
		wantErr bool
	}{
		{
			name: "Test Get",
			args: args{
				tag: "cm8rvd96sgb7ev7dmli6pqz8vlpfx86egsiw6cejq1q1npe9yu45q27260b5td9ee90eiie7" +
					"q49rb2xtmo26qq4shqfh6farkm8fz5ddpn7jq64dtdd16e1j8z99cesaxz65bj252y930hbsbfchir4l030z2rhuaf",
			},
			want:    5,
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			builder := NewBuilder()
			builder.Headers().
				SetContentType("application/json").
				SetAccept("application/json")

			builder.SetRequestTimeout(10 * time.Second).
				SetResponseTimeout(10 * time.Second).
				SetMaxIdleConnections(10)
			client := builder.Build()
			client.QueryParams().Set("tags", tt.args.tag)
			resp, err := client.Get(baseURL+"/pet/findByTags", nil)
			if err != nil {
				t.Errorf("Test_goHTTPClient_Get() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			var got PetsTags
			err = resp.Unmarshal(&got)
			if (err != nil) != tt.wantErr {
				t.Errorf("Test_goHTTPClient_Get() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if len(got) != tt.want {
				t.Errorf("Test_goHTTPClient_Get() = %v, want %v", len(got), tt.want)
				return
			}
		})
	}
}

func Test_goHTTPClient_Post(t *testing.T) {
	type Order struct {
		Id          int64     `json:"id"`
		PetId       int64     `json:"petId"`
		Quantity    int64     `json:"quantity"`
		ShipDate    time.Time `json:"shipDate"`
		Status      string    `json:"status"`
		Complete    bool      `json:"complete"`
		OrderStatus string    `json:"orderStatus"`
	}
	type args struct {
		item Order
	}
	t1, _ := time.Parse("2006-01-02 15:04:05", "2022-12-12 00:00:00")
	tests := []struct {
		name    string
		args    args
		want    Order
		wantErr bool
	}{
		{
			name: "Test Post",
			args: args{
				item: Order{
					PetId:    670792158758028421,
					Quantity: 2,
					Id:       6075746898333402660,
					ShipDate: t1,
					Complete: true,
					Status:   "approved",
				},
			},
			want: Order{
				PetId:    670792158758028421,
				Quantity: 2,
				Id:       6075746898333402660,
				ShipDate: t1,
				Complete: true,
				Status:   "approved",
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.args.item)
			if err != nil {
				t.Errorf("placeOrder() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			builder := NewBuilder()
			builder.Headers().
				SetContentType("application/json").
				SetAccept("application/json")

			builder.SetRequestTimeout(10 * time.Second).
				SetResponseTimeout(10 * time.Second).
				SetMaxIdleConnections(10)
			client := builder.Build()
			res, err := client.Post(baseURL+"/store/order", data)
			if err != nil {
				t.Errorf("Test_goHTTPClient_Post() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			var got Order
			err = res.Unmarshal(&got)
			if (err != nil) != tt.wantErr {
				t.Errorf("placePetOrder() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got.Id != tt.want.Id {
				t.Errorf("Test_goHTTPClient_Post() = %v, want %v", got.Id, tt.want.Id)
				return
			}

			// check if got is deep equal to want
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Test_goHTTPClient_Post() = \n%v \n, want \n%v \n", got, tt.want)
				return
			}
		})
	}
}

func Test_goHTTPClient_Put(t *testing.T) {
	type Pet struct {
		Category struct {
			Name string `json:"name"`
			ID   int64  `json:"id"`
		} `json:"category"`
		Name      string   `json:"name"`
		PhotoUrls []string `json:"photoUrls"`
		Tags      []struct {
			Name string `json:"name"`
			ID   int64  `json:"id"`
		} `json:"tags"`
		Status string `json:"status"`
		ID     int64  `json:"id"`
	}

	type updateRes struct {
		Code   int    `json:"code"`
		Status string `json:"status"`
	}

	type args struct {
		item *Pet
	}
	tests := []struct {
		name    string
		args    args
		want    *updateRes
		wantErr bool
	}{
		{
			name: "Test_updatePet",
			args: args{
				item: &Pet{
					Category: struct {
						Name string "json:\"name\""
						ID   int64  "json:\"id\""
					}{Name: "string", ID: 0},
					Name:      "doggie",
					PhotoUrls: []string{"string"},
					Tags: []struct {
						Name string "json:\"name\""
						ID   int64  "json:\"id\""
					}{{Name: "string", ID: 0}},
					Status: "available",
					ID:     0,
				},
			},
			want: &updateRes{
				Code:   200,
				Status: "ok",
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.args.item)
			if err != nil {
				t.Errorf("Test_goHTTPClient_Put() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			builder := NewBuilder()
			builder.Headers().
				SetContentType("application/json").
				SetAccept("application/json")

			builder.SetRequestTimeout(10 * time.Second).
				SetResponseTimeout(10 * time.Second).
				SetMaxIdleConnections(10)
			client := builder.Build()
			res, err := client.Put(baseURL+"/pet", data)
			if err != nil {
				t.Errorf("Test_goHTTPClient_Put() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			var got updateRes
			err = res.Unmarshal(&got)
			if (err != nil) != tt.wantErr {
				t.Errorf("Test_goHTTPClient_Put() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got.Code != tt.want.Code {
				t.Errorf("Test_goHTTPClient_Put() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_goHTTPClient_Head(t *testing.T) {
	type fields struct {
		Headers Headers
		Timeout Timeout
	}
	type args struct {
		url     string
		headers http.Header
		body    []byte
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		want    *Response
		wantErr bool
	}{
		{
			name: "Test goHTTPClient Head",
			fields: fields{
				Headers: NewHeaders(),
				Timeout: newTimeouts(),
			},
			args: args{
				url:     baseURL,
				headers: nil,
				body:    nil,
			},
			want: &Response{
				statusCode: 200,
				status:     "200 OK",
			},
			wantErr: false,
		},
	}
	for _, tt := range tests {
		t.Run(
			tt.name, func(t *testing.T) {
				builder := NewBuilder()
				client := builder.Build()
				res, err := client.Head(tt.args.url, tt.args.body, tt.fields.Headers.GetAll())
				if (err != nil) != tt.wantErr {
					t.Errorf("goHTTPClient.Head() error = %v, wantErr %v", err, tt.wantErr)
					return
				}
				got := &Response{
					statusCode: res.StatusCode(),
					status:     res.Status(),
				}
				if !reflect.DeepEqual(got, tt.want) {
					t.Errorf("goHTTPClient.Head() = %q, want %q", got.Status(), tt.want.Status())
				}
			},
		)
	}
}

func TestClient_BuilderTimeouts(t *testing.T) {
	server := newStalledServer(t)
	tests := map[string]func(Builder){
		"request timeout":  func(b Builder) { b.SetRequestTimeout(30 * time.Millisecond) },
		"response timeout": func(b Builder) { b.SetResponseTimeout(30 * time.Millisecond) },
		"chained": func(b Builder) {
			b.SetMaxIdleConnections(1).SetRequestTimeout(0).SetResponseTimeout(30 * time.Millisecond)
		},
		"set after Build": func(b Builder) {
			b.Build()
			b.SetRequestTimeout(30 * time.Millisecond)
		},
	}
	for name, configure := range tests {
		t.Run(name, func(t *testing.T) {
			builder := NewBuilder()
			configure(builder)
			start := time.Now()
			_, err := builder.Build().Get(server.URL)
			if !isTimeout(err) {
				t.Errorf("error = %v, want a timeout", err)
			}
			if elapsed := time.Since(start); elapsed > 3*time.Second {
				t.Errorf("gave up after %v, want about 30ms", elapsed)
			}
		})
	}
}

func TestClient_DisableTimeouts(t *testing.T) {
	server := newServer(t, func(http.ResponseWriter, *http.Request) { time.Sleep(150 * time.Millisecond) })
	builder := NewBuilder()
	builder.SetRequestTimeout(30 * time.Millisecond)
	client := builder.Build()

	if _, err := client.Get(server.URL); !isTimeout(err) {
		t.Fatalf("error = %v, want a timeout", err)
	}
	client.DisableTimeouts()
	for i := 0; i < 2; i++ {
		if _, err := client.Get(server.URL); err != nil {
			t.Errorf("request %d without timeouts failed: %v", i+1, err)
		}
	}
	client.EnableTimeouts()
	if _, err := client.Get(server.URL); !isTimeout(err) {
		t.Errorf("error = %v, want a timeout again", err)
	}
}

func TestClient_NegativeTimeout(t *testing.T) {
	server := newServer(t, echo)
	builder := NewBuilder()
	builder.SetRequestTimeout(-1).SetResponseTimeout(-1)

	if _, err := builder.Build().Get(server.URL); err != nil {
		t.Errorf("a negative timeout failed the request: %v", err)
	}
}

func TestClient_QueryParamsAreSentOnce(t *testing.T) {
	server := newServer(t, echo)
	client := NewBuilder().Build()
	client.QueryParams().Set("token", "secret").Add("tag", "a").Add("tag", "b")

	res, err := client.Get(server.URL)
	if got, want := decodeEcho(t, res, err).Query, "tag=a&tag=b&token=secret"; got != want {
		t.Errorf("query = %q, want %q", got, want)
	}
	res, err = client.Post(server.URL, nil)
	if got := decodeEcho(t, res, err).Query; got != "" {
		t.Errorf("the next request still has %q", got)
	}
}

func TestClient_KeepsQueryFromURL(t *testing.T) {
	server := newServer(t, echo)
	client := NewBuilder().Build()
	client.QueryParams().Set("a", "1")

	res, err := client.Get(server.URL + "/?z=%2F&sig=a+b;c")
	if got, want := decodeEcho(t, res, err).Query, "z=%2F&sig=a+b;c&a=1"; got != want {
		t.Errorf("query = %q, want %q", got, want)
	}
}

func TestClient_Headers(t *testing.T) {
	server := newServer(t, echo)
	builder := NewBuilder()
	builder.Headers().SetAccept("application/json").Set("X-Default", "1").Set("Host", "api.example.com")
	client := builder.Build()

	res, err := client.Get(server.URL,
		http.Header{"X-Many": {"a", "b"}, "accept": {"text/plain"}},
		http.Header{"X-Second": {"2"}},
	)
	got := decodeEcho(t, res, err)
	if many := got.Headers["X-Many"]; !reflect.DeepEqual(many, []string{"a", "b"}) {
		t.Errorf("X-Many = %q, want both values", many)
	}
	if accept := got.Headers["Accept"]; !reflect.DeepEqual(accept, []string{"text/plain"}) {
		t.Errorf("Accept = %q, want the header of this request", accept)
	}
	if got.Headers.Get("X-Second") != "2" {
		t.Error("the second header argument was not sent")
	}
	if got.Headers.Get("X-Default") != "1" {
		t.Error("the default header was not sent")
	}
	if got.Host != "api.example.com" {
		t.Errorf("Host = %q, want the Host header to be used", got.Host)
	}
	if client.Headers().Get("Accept") != "application/json" {
		t.Error("the headers of one call changed the defaults of the client")
	}
}

func TestClient_Body(t *testing.T) {
	server := newServer(t, echo)
	client := NewBuilder().Build()
	calls := map[string]func(string, []byte, ...http.Header) (*Response, error){
		http.MethodPost: client.Post, http.MethodPut: client.Put, http.MethodPatch: client.Patch, http.MethodDelete: client.Delete,
	}
	for method, call := range calls {
		res, err := call(server.URL, []byte("payload"))
		if got := decodeEcho(t, res, err); got.Method != method || got.Body != "payload" {
			t.Errorf("%s arrived as %s with body %q", method, got.Method, got.Body)
		}
	}
}

func TestClient_InvalidURL(t *testing.T) {
	client := NewBuilder().Build()
	client.QueryParams().Set("a", "1") // this was a panic before

	_, err := client.Get("http://user:hunter2@[::1/?token=secret")
	if err == nil || !strings.Contains(err.Error(), "missing ']' in host") {
		t.Errorf("error = %v, want the reason", err)
	}
	assertNoSecrets(t, err, "hunter2", "secret")

	_, err = client.Get("http://user:hunter2/x@example.com/")
	if err == nil || !strings.Contains(err.Error(), "invalid port") {
		t.Errorf("error = %v, want the reason", err)
	}
	assertNoSecrets(t, err, "hunter2")
}

func TestClient_ConcurrentUse(t *testing.T) {
	server := newServer(t, echo)
	builder := NewBuilder()
	client := builder.Build()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client.Headers().Set("X-Id", "1")
			client.QueryParams().Set("a", "1")
			if _, err := client.Get(server.URL, http.Header{"X-Call": {"1"}}); err != nil {
				t.Errorf("request failed: %v", err)
			}
		}()
	}
	wg.Wait()
}

// The server says that the body has 1 TiB. We must not reserve so much memory.
func TestClient_WrongContentLength(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		_, _ = http.ReadRequest(bufio.NewReader(conn))
		_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 1099511627776\r\n\r\nshort")
		_ = conn.Close()
	}()

	_, err = NewBuilder().Build().Get("http://" + listener.Addr().String())
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("error = %v, want io.ErrUnexpectedEOF", err)
	}
}

func TestClient_NotModified(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "5000")
		w.Header().Set("ETag", `"1"`)
		w.WriteHeader(http.StatusNotModified)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	builder := NewBuilder()
	builder.SetHTTPClient(&http.Client{Transport: newTransport(poolConfig{}, trust(server))})
	client := builder.Build()
	session := NewSession(WithTLSConfig(trust(server)))
	for name, send := range map[string]func() (*Response, error){
		"client":  func() (*Response, error) { return client.Get(server.URL) },
		"session": func() (*Response, error) { return session.Get(ctx, server.URL) },
	} {
		res, err := send()
		if err != nil || res.StatusCode() != http.StatusNotModified || res.Header().Get("ETag") != `"1"` {
			t.Errorf("%s: got %v, %v, want the 304", name, res, err)
		}
	}
}

func TestClient_EscapesQuery(t *testing.T) {
	server := newServer(t, echo)
	client := NewBuilder().Build()
	client.QueryParams().Set("page", "2")
	res, err := client.Get(server.URL + "/search?q=hello world&n=café&keep=%2F+a;b[1]|")
	want := "q=hello%20world&n=caf%C3%A9&keep=%2F+a;b[1]%7C&page=2"
	if got := decodeEcho(t, res, err).Query; got != want {
		t.Errorf("query = %q, want %q", got, want)
	}
	res, err = Get(ctx, server.URL+"/search?q=hello world")
	if got := decodeEcho(t, res, err).Query; got != "q=hello%20world" {
		t.Errorf("query = %q", got)
	}
}

func TestHostHeader(t *testing.T) {
	server := newServer(t, echo)
	for host, valid := range map[string]bool{
		"api.example.com:8080": true, "[::1]:80": true, "https://api.example.com": false, "a|b": false, `a"b`: false, "a b": false,
	} {
		res, err := Get(ctx, server.URL, WithHeader("Host", host))
		if valid {
			if got := decodeEcho(t, res, err).Host; got != host {
				t.Errorf("sent the host %q, want %q", got, host)
			}
		} else if err == nil {
			t.Errorf("%q was accepted", host)
		}
	}
}
