package network

import (
	"net/http"
	"time"
)

// NewHTTPClient returns new HTTP client with a time limit for requests set to `timeout`.
// A zero `timeout` means no time limit; callers must then bound requests with contexts.
// The proxy is taken from the environment variables HTTP_PROXY, HTTPS_PROXY and NO_PROXY.
func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:           http.ProxyFromEnvironment,
			IdleConnTimeout: time.Second * 5,
		},
	}
}
