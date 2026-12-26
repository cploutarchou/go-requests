// Package go_requests is a simple HTTP client. It works like requests in Python.
//
//	import requests "github.com/cploutarchou/go-requests"
//
//	res, err := requests.Get(ctx, "https://api.example.com/items", requests.WithParam("page", "2"))
//	if err != nil {
//		return err
//	}
//	if err := res.RaiseForStatus(); err != nil {
//		return err
//	}
//	var items []Item
//	err = res.JSON(&items)
//
// Use Get, Post and the other functions for a single request. Use a Session if you send many requests. It keeps cookies
// and default options. NewBuilder is the old way to create a client. It still works.
//
// # Defaults
//
// These limits are not in net/http, so it is good to know them:
//
//   - A request stops after 30 seconds, if you don't set a timeout or a context deadline.
//   - A response can have up to 100 MiB in memory. For gzip we count the unzipped size.
//   - If a redirect goes to another scheme, host or port, we don't send secrets like the Authorization header.
//   - A Session does not follow redirects from https to http.
//   - Errors don't show passwords or query values.
//
// Clients from NewBuilder are different in two points. They have a timeout of 5 seconds and no size limit.
package go_requests
