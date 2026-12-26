# go-requests an HTTP client for Go
_________

A simple HTTP client for Go. It works like [requests](https://requests.readthedocs.io) in Python. You need Go 1.19 or
newer.

## Installation
```bash
go get github.com/cploutarchou/go-requests
```

## Usage
```go
import requests "github.com/cploutarchou/go-requests"

res, err := requests.Get(ctx, "https://api.example.com/items",
	requests.WithParam("page", "2"),
	requests.WithBearerToken(token),
)
if err != nil {
	return err // no answer, for example a timeout
}
if err := res.RaiseForStatus(); err != nil {
	return err // the server sent a 4xx or 5xx status
}
var items []Item
err = res.JSON(&items)
```

There is also `Head`, `Options`, `Post`, `Put`, `Patch` and `Delete`. For all other methods use `Request`.

### Sessions
Use a session if you send more than one request. It keeps cookies and default settings. You can use the same session
from many goroutines.

```go
session := requests.NewSession(
	requests.WithBearerToken(token),
	requests.WithHeader("User-Agent", "my-app/1.0"),
	requests.WithRetry(requests.RetryPolicy{MaxRetries: 3}),
)

res, err := session.Post(ctx, "https://api.example.com/items", requests.WithJSON(item))
```

### If you know requests in Python
| Python | Go |
|---|---|
| `requests.get(url)` | `requests.Get(ctx, url)` |
| `requests.Session()` | `requests.NewSession()` |
| `params={"page": 2}` | `WithParam("page", "2")`, `WithParams(values)` |
| `headers={"Accept": "text/csv"}` | `WithHeader("Accept", "text/csv")`, `WithHeaders(headers)` |
| `json=item` | `WithJSON(item)` |
| `data={"name": "x"}` | `WithForm(url.Values{"name": {"x"}})` |
| `data=content` | `WithBody(reader, "text/csv")` |
| `files={"report": open("r.csv", "rb")}` | `WithFile("report", "r.csv", file)` |
| `auth=("user", "password")` | `WithBasicAuth("user", "password")` |
| `cookies={"id": "1"}` | `WithCookie(&http.Cookie{Name: "id", Value: "1"})` |
| `timeout=5` | `WithTimeout(5 * time.Second)` |
| `allow_redirects=False` | `WithoutRedirects()` |
| `stream=True` | `WithOutput(writer)` |
| `verify="ca.pem"`, `cert="client.pem"` | `WithTLSConfig(config)` |
| `HTTPAdapter(max_retries=3)` | `WithRetry(requests.RetryPolicy{MaxRetries: 3})` |
| `r.status_code`, `r.ok`, `r.headers` | `res.StatusCode()`, `res.OK()`, `res.Header()` |
| `r.json()`, `r.text`, `r.content` | `res.JSON(&v)`, `res.String()`, `res.Bytes()` |
| `r.raise_for_status()` | `res.RaiseForStatus()` |
| `r.url`, `r.history`, `r.cookies`, `r.elapsed` | `res.URL()`, `res.History()`, `res.Cookies()`, `res.Elapsed()` |

`res.Unmarshal(&v)` looks at the content type. It can read JSON, XML, YAML and plain text.

### Retries
`WithRetry` tries again after a connection error, a timeout, or one of these statuses: 408, 429, 500, 502, 503, 504.

It only does this if it is safe to send the request twice. That means `GET`, `HEAD`, `OPTIONS`, `PUT` and `DELETE`, or
any request with an `Idempotency-Key` header. It waits longer after every try. If the server sends a `Retry-After`
header, it waits that long.

### Big files
Files don't have to fit into memory.

```go
// upload
res, err := session.Post(ctx, url, requests.WithFile("video", "video.mp4", file), requests.WithTimeout(time.Hour))

// download
res, err := session.Get(ctx, url, requests.WithOutput(file), requests.WithTimeout(time.Hour))
```

## Security
Some things are not safe in `net/http` if you don't change the settings. Here they are safe by default.

| What happens | `net/http` | `go-requests` |
|---|---|---|
| The server never answers | waits forever | stops after 30 seconds, or after your own timeout |
| The response is very big | fills your memory | stops at 100 MiB, change it with `WithMaxResponseSize` |
| A redirect goes to another host | sends `X-Api-Key` and the old URL with its tokens | does not send them |
| A redirect goes to another port or subdomain | sends the `Authorization` header | does not send it |
| A redirect goes from `https` to `http` | follows it, and can send the `Authorization` header as plain text | a session returns `ErrInsecureRedirect` |
| There is a token in the URL | errors show it | errors show `xxxxx` |
| `evil.co.uk` sets a cookie for `co.uk` | the cookie jar takes it, if you don't add a public suffix list | a cookie only goes back to its own host |

Clients from `NewBuilder` are a bit different. Their timeout is 5 seconds and they have no size limit. They follow
redirects from `https` to `http`, but they don't send secrets or a body there.

Please keep Go up to date. This package uses the HTTP and TLS code of your Go version.

## Speed
This is how it compares with v1.0.3:

| | v1.0.3 | now |
|---|---|---|
| Requests per second, 128 goroutines, HTTP/1.1 | 12,400 to 22,700 | 62,100 to 63,600 |
| Requests per second, 128 goroutines, HTTP/2 | 14,900 to 22,700 | 35,600 to 47,200 |
| New connections for 1,000 of these requests | about 200 | about 14 with HTTP/1.1, less than 1 with HTTP/2 |
| Reading a 1 MiB response | 0.8 to 1.1 ms, 2.1 MiB of memory | 0.3 to 0.5 ms, 1.0 MiB of memory |
| New client for every request | 3.1 ms, the connection stays open | 0.1 ms |

If you send one small request at a time, there is no difference. We tested this on one computer (Intel i7-12700, Go 1.27)
with a local server and `SetMaxIdleConnections(256)`. Your numbers will be different. You can run the tests with
`make bench`.

Good to know:
- `net/http` keeps 2 open connections for each host. A session keeps 100 and a builder client keeps 10. You can change
  this.
- Clients and sessions with the same settings share their connections. So you can create them where you need them.
- If you use `WithTLSConfig` or `WithHTTPClient`, the session does not share its connections. Create it once and use it
  everywhere.
- With HTTP/2, `net/http` is just as fast. But with `io.ReadAll`, a 1 MiB response needs two times more memory.

## The builder
This is the old way to create a client. It still works. If you need a context, retries, cookies or options for one
request, use a session.

```go
builder := requests.NewBuilder()
builder.Headers().
	SetContentType("application/json").
	SetAccept("application/json").
	SetUserAgent("go-requests")
builder.SetRequestTimeout(10 * time.Second).
	SetResponseTimeout(10 * time.Second).
	SetMaxIdleConnections(10)
client := builder.Build()

client.QueryParams().Set("tags", "dogs,cats") // only for the next request
res, err := client.Get("https://api.example.com/pets")
if err != nil {
	return err
}
var pets []Pet
err = res.Unmarshal(&pets)
```

You can use your own `http.Client` with `builder.SetHTTPClient(client)`. The timeouts and connection settings of the
builder don't work with it.

## Upgrading from v1.0.3
You don't have to change your code. But we fixed many bugs, so some things work differently now:

- Query parameters are sent only once. Before, they stayed in the client and every later request sent them again. If you
  need a parameter in all requests, use a session: `requests.NewSession(requests.WithParam("key", "value"))`.
- The builder settings work now. Before, `SetRequestTimeout`, `SetResponseTimeout` and `SetMaxIdleConnections` did
  nothing, and the timeout was always 5 seconds. Please check your values.
- `DisableTimeouts` works at any time. The timeouts stay off until you call `EnableTimeouts`.
- `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY` and HTTP/2 work now.
- Clients with the same settings share their connections. Unused connections are closed after 90 seconds. Before, they
  stayed open forever.
- If a redirect goes to another scheme, host or port, we don't send your secrets. If it goes from `https` to `http` and
  needs the request body again, you get an error.
- The `Host` header works now. Before, we ignored it. If the value is wrong, you get an error.
- `Authorization.String()` is now correct for basic auth. Before, the base64 encoding was missing.
- `Unmarshal` works with YAML, with types like `application/problem+json` and `text/xml`, and with a `*string`. If you set
  `Accept-Encoding: gzip` yourself, it unzips the body. If it can't fill your variable, you get an error. Before, it did
  nothing.
- `ContentType()` works for all types, for example `text/html`. Before, it was often empty.
- `Values()` returns a copy of the headers or query parameters. Use `Set` to change them.

## For more examples, see the [examples](https://github.com/cploutarchou/go-requests/tree/master/examples) directory.

## Contributing
Pull requests are welcome. For major changes, please open an issue first to discuss what you would like to change.
Please make sure to update tests as appropriate.
## License
[MIT](https://github.com/cploutarchou/go-requests/blob/master/LICENSE)

### 💰 You can help me by Donating
[![BuyMeACoffee](https://img.shields.io/badge/Buy%20Me%20a%20Coffee-ffdd00?style=for-the-badge&logo=buy-me-a-coffee&logoColor=black)](https://www.buymeacoffee.com/cploutarchou) [![PayPal](https://img.shields.io/badge/PayPal-00457C?style=for-the-badge&logo=paypal&logoColor=white)](https://paypal.me/cploutarchou) [![Ko-Fi](https://img.shields.io/badge/Ko--fi-F16061?style=for-the-badge&logo=ko-fi&logoColor=white)](https://ko-fi.com/cploutarchou) 

### Thanks for your support! 🙏
