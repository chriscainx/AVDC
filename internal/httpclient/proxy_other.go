//go:build !windows

package httpclient

import (
	"net/http"
	"net/url"
	"os"
)

const synologyProxyConfPath = "/etc/proxy.conf"

// On Linux/macOS, standard environment variables (HTTP_PROXY, HTTPS_PROXY,
// ALL_PROXY, NO_PROXY) are already evaluated in systemProxyFunc.
// On Synology DSM, Control Panel proxy settings are stored in /etc/proxy.conf
// and are not automatically exported into third-party package environments.
func platformSystemProxy(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	data, err := os.ReadFile(synologyProxyConfPath)
	if err != nil {
		return nil, nil
	}
	return resolveSynologyProxy(req.URL, string(data))
}
