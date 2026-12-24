package httpclient

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/chriscainx/AVDC/internal/config"
	"golang.org/x/net/http/httpproxy"
)

// systemProxyFunc resolves the proxy URL for a request using:
//  1. Standard environment variables (HTTP_PROXY, HTTPS_PROXY, NO_PROXY)
//  2. ALL_PROXY / all_proxy (respecting NO_PROXY)
//  3. OS-level system proxy (Windows Internet Settings registry on Windows)
func systemProxyFunc(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}

	// 1. Standard HTTP_PROXY / HTTPS_PROXY / NO_PROXY
	if u, err := http.ProxyFromEnvironment(req); err != nil || u != nil {
		return u, err
	}

	// 2. Fallback to ALL_PROXY / all_proxy if configured
	if allProxy := firstNonEmptyEnv("ALL_PROXY", "all_proxy"); allProxy != "" {
		noProxy := firstNonEmptyEnv("NO_PROXY", "no_proxy")
		cfg := httpproxy.Config{
			HTTPProxy:  normalizeProxyURL(allProxy, "http"),
			HTTPSProxy: normalizeProxyURL(allProxy, "http"),
			NoProxy:    noProxy,
		}
		if u, err := cfg.ProxyFunc()(req.URL); err != nil || u != nil {
			return u, err
		}
	}

	// 3. Platform-native system proxy (Windows Registry WinINET settings)
	return platformSystemProxy(req)
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func normalizeProxyURL(raw, defaultScheme string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "socks://") {
		return "socks5://" + raw[len("socks://"):]
	}
	if !strings.Contains(raw, "://") {
		return defaultScheme + "://" + raw
	}
	return raw
}

// resolveWindowsProxy evaluates Windows Internet Settings registry values
// (ProxyEnable, ProxyServer, ProxyOverride) for a target request URL.
func resolveWindowsProxy(reqURL *url.URL, enabled bool, proxyServer, proxyOverride string) (*url.URL, error) {
	if !enabled || reqURL == nil {
		return nil, nil
	}
	proxyServer = strings.TrimSpace(proxyServer)
	if proxyServer == "" {
		return nil, nil
	}
	if matchesProxyOverride(reqURL, proxyOverride) {
		return nil, nil
	}
	return parseWindowsProxyServer(reqURL.Scheme, proxyServer)
}

// parseWindowsProxyServer parses Windows Registry ProxyServer values such as:
//   - "127.0.0.1:7890"
//   - "http://127.0.0.1:7890"
//   - "http=127.0.0.1:7890;https=127.0.0.1:7890;socks=127.0.0.1:7891"
func parseWindowsProxyServer(scheme, proxyServer string) (*url.URL, error) {
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	proxyServer = strings.TrimSpace(proxyServer)
	if proxyServer == "" {
		return nil, nil
	}

	// Simple single-proxy format (no "proto=addr" entries)
	if !strings.Contains(proxyServer, "=") {
		return url.Parse(normalizeProxyURL(proxyServer, "http"))
	}

	// Per-protocol mapping format: "http=host:port;https=host:port;socks=host:port"
	byProto := make(map[string]string)
	for _, entry := range strings.Split(proxyServer, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		eq := strings.IndexByte(entry, '=')
		if eq <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(entry[:eq]))
		v := strings.TrimSpace(entry[eq+1:])
		if v != "" {
			byProto[k] = v
		}
	}

	candidates := []string{scheme, "http", "socks5", "socks"}
	if scheme == "https" {
		candidates = []string{"https", "http", "socks5", "socks"}
	}
	for _, proto := range candidates {
		if addr, ok := byProto[proto]; ok {
			defaultScheme := "http"
			if proto == "socks" || proto == "socks5" {
				defaultScheme = "socks5"
			}
			return url.Parse(normalizeProxyURL(addr, defaultScheme))
		}
	}
	return nil, nil
}

// matchesProxyOverride checks if reqURL matches Windows Registry ProxyOverride rules
// (semicolon-separated patterns including "<local>" and "*" wildcards).
func matchesProxyOverride(reqURL *url.URL, override string) bool {
	if reqURL == nil {
		return false
	}
	override = strings.TrimSpace(override)
	if override == "" {
		return false
	}

	host := strings.ToLower(reqURL.Hostname())
	hostPort := strings.ToLower(reqURL.Host)
	if host == "" {
		return false
	}

	for _, rawRule := range strings.FieldsFunc(override, func(r rune) bool {
		return r == ';' || r == ',' || r == ' ' || r == '\t'
	}) {
		rule := strings.ToLower(strings.TrimSpace(rawRule))
		if rule == "" {
			continue
		}
		if rule == "<local>" {
			if !strings.Contains(host, ".") || host == "localhost" || isLoopbackIP(host) {
				return true
			}
			continue
		}
		// Strip optional scheme prefix in override rule (e.g. "http://*.local")
		if idx := strings.Index(rule, "://"); idx >= 0 {
			rule = rule[idx+3:]
		}
		target := host
		if strings.Contains(rule, ":") {
			target = hostPort
		}
		if wildcardMatch(rule, target) {
			return true
		}
	}
	return false
}

func isLoopbackIP(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// wildcardMatch performs case-insensitive glob matching supporting '*' and '?'.
func wildcardMatch(pattern, s string) bool {
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		if pi < len(pattern) && (pattern[pi] == '?' || pattern[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(pattern) && pattern[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(pattern) && pattern[pi] == '*' {
		pi++
	}
	return pi == len(pattern)
}

// resolveSynologyProxy parses Synology DSM's /etc/proxy.conf content and returns
// the effective proxy URL for reqURL, or nil if disabled or bypassed.
func resolveSynologyProxy(reqURL *url.URL, confContent string) (*url.URL, error) {
	if reqURL == nil || strings.TrimSpace(confContent) == "" {
		return nil, nil
	}
	kv := parseSynologyProxyConf(confContent)

	enabled := parseTruthy(kv["proxy_enabled"]) || parseTruthy(kv["enable"])
	if !enabled {
		return nil, nil
	}

	bypassEnabled := parseTruthy(kv["bypass_enabled"]) || parseTruthy(kv["enable_bypass"])
	if bypassEnabled {
		bypassList := firstNonEmptyMap(kv, "bypass_list", "bypass")
		if matchesProxyOverride(reqURL, "<local>;"+bypassList) {
			return nil, nil
		}
	}

	scheme := strings.ToLower(strings.TrimSpace(reqURL.Scheme))
	useDiffHTTPS := parseTruthy(kv["adv_enabled"]) || parseTruthy(kv["enable_different_host"])

	host := kv["http_host"]
	port := kv["http_port"]
	if scheme == "https" && useDiffHTTPS && kv["https_host"] != "" {
		host = kv["https_host"]
		port = kv["https_port"]
	}
	host = strings.TrimSpace(host)
	port = strings.TrimSpace(port)
	if host == "" {
		return nil, nil
	}

	addr := host
	if !strings.Contains(addr, "://") {
		if port != "" && !strings.Contains(addr, ":") {
			addr = net.JoinHostPort(addr, port)
		}
		addr = "http://" + addr
	} else if port != "" {
		if parsed, err := url.Parse(addr); err == nil && parsed.Port() == "" {
			parsed.Host = net.JoinHostPort(parsed.Hostname(), port)
			addr = parsed.String()
		}
	}

	u, err := url.Parse(addr)
	if err != nil {
		return nil, err
	}

	authEnabled := parseTruthy(kv["auth_enabled"]) || parseTruthy(kv["enable_auth"])
	if authEnabled {
		user := firstNonEmptyMap(kv, "proxy_user", "username")
		pass := firstNonEmptyMap(kv, "proxy_pwd", "password")
		if user != "" {
			u.User = url.UserPassword(user, pass)
		}
	}
	return u, nil
}

func parseSynologyProxyConf(content string) map[string]string {
	out := make(map[string]string)
	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:eq]))
		v := strings.TrimSpace(line[eq+1:])
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		out[k] = v
	}
	return out
}

func parseTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "yes", "true", "1", "on":
		return true
	default:
		return false
	}
}

func firstNonEmptyMap(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	return ""
}

// ResolveEffectiveProxy returns a human-readable description of the proxy that
// would be used for targetURL under cfg (with credentials redacted).
func ResolveEffectiveProxy(cfg *config.AppConfig, targetURL string) (string, error) {
	if cfg == nil {
		return "direct", nil
	}
	proxyType := strings.ToLower(strings.TrimSpace(cfg.Proxy.Type))
	proxyAddr := strings.TrimSpace(cfg.Proxy.Proxy)

	switch proxyType {
	case "direct", "none", "off":
		return "direct", nil
	case "http", "https":
		if proxyAddr != "" {
			u, err := url.Parse(normalizeProxyURL(proxyAddr, "http"))
			if err != nil {
				return "", err
			}
			return u.Redacted(), nil
		}
	case "socks5", "socks5h":
		if proxyAddr != "" {
			u, err := url.Parse(normalizeProxyURL(proxyAddr, "socks5"))
			if err != nil {
				return "", err
			}
			return u.Redacted(), nil
		}
	}

	req, err := http.NewRequest(http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	u, err := systemProxyFunc(req)
	if err != nil {
		return "", err
	}
	if u == nil {
		return "direct (未检测到系统代理)", nil
	}
	return "system -> " + u.Redacted(), nil
}
