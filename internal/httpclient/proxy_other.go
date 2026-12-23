//go:build !windows

package httpclient

import (
	"net/http"
	"net/url"
)

// On Linux/macOS, standard environment variables (HTTP_PROXY, HTTPS_PROXY,
// ALL_PROXY, NO_PROXY) are already evaluated in systemProxyFunc.
func platformSystemProxy(_ *http.Request) (*url.URL, error) {
	return nil, nil
}
