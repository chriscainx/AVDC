package httpclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/chriscainx/AVDC/internal/config"
	"golang.org/x/net/proxy"
)

const defaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// ErrTimeout indicates a network timeout after all retries.
var ErrTimeout = errors.New("network timeout")

// DomainRateLimiter enforces a minimum interval between requests per site/host.
type DomainRateLimiter struct {
	mu      sync.Mutex
	lastReq map[string]time.Time
	cfg     config.RateLimitConfig
}

func NewDomainRateLimiter(cfg config.RateLimitConfig) *DomainRateLimiter {
	return &DomainRateLimiter{
		lastReq: make(map[string]time.Time),
		cfg:     cfg,
	}
}

func (l *DomainRateLimiter) Wait(siteKey string) {
	intervalSec := l.cfg.ForSite(siteKey)
	if intervalSec <= 0 {
		return
	}
	interval := time.Duration(intervalSec * float64(time.Second))

	l.mu.Lock()
	last, ok := l.lastReq[siteKey]
	now := time.Now()
	var sleep time.Duration
	if ok {
		elapsed := now.Sub(last)
		if elapsed < interval {
			sleep = interval - elapsed
		}
	}
	l.lastReq[siteKey] = now.Add(sleep)
	l.mu.Unlock()

	if sleep > 0 {
		time.Sleep(sleep)
	}
}

// Client is a concurrency-safe HTTP client with proxy, retry, rate-limiting, and per-site cookies.
type Client struct {
	httpClient *http.Client
	cfg        *config.AppConfig
	limiter    *DomainRateLimiter
	hostToSite map[string]string
}

// NewFromConfig builds a Client from AppConfig.
func NewFromConfig(cfg *config.AppConfig) (*Client, error) {
	timeout := time.Duration(cfg.Proxy.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	transport := &http.Transport{
		MaxIdleConns:        64,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}

	proxyType := strings.ToLower(strings.TrimSpace(cfg.Proxy.Type))
	proxyAddr := strings.TrimSpace(cfg.Proxy.Proxy)
	switch proxyType {
	case "direct", "none", "off":
		// Explicitly bypass system and environment proxies.
		transport.Proxy = nil
	case "http", "https":
		if proxyAddr != "" {
			u, err := url.Parse(normalizeProxyURL(proxyAddr, "http"))
			if err != nil {
				return nil, fmt.Errorf("invalid http proxy %q: %w", proxyAddr, err)
			}
			transport.Proxy = http.ProxyURL(u)
		} else {
			transport.Proxy = systemProxyFunc
		}
	case "socks5", "socks5h":
		if proxyAddr != "" {
			addr := strings.TrimPrefix(strings.TrimPrefix(proxyAddr, "socks5://"), "socks5h://")
			dialer, err := proxy.SOCKS5("tcp", addr, nil, proxy.Direct)
			if err != nil {
				return nil, fmt.Errorf("invalid socks5 proxy %q: %w", proxyAddr, err)
			}
			transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
				return dialer.Dial(network, address)
			}
		} else {
			transport.Proxy = systemProxyFunc
		}
	default:
		// "system", "", or legacy "no": automatically obey environment & OS system proxy settings.
		transport.Proxy = systemProxyFunc
	}

	hostMap := make(map[string]string)
	registerHost := func(site, rawURL string) {
		if u, err := url.Parse(rawURL); err == nil && u.Hostname() != "" {
			hostMap[strings.ToLower(u.Hostname())] = site
		}
	}
	registerHost("javbus", cfg.Domains.JavBus)
	registerHost("javbus", cfg.Domains.JavBusUS)
	registerHost("javdb", cfg.Domains.JavDB)
	registerHost("jav321", cfg.Domains.Jav321)
	registerHost("avsox", cfg.Domains.AVSOX)
	registerHost("mgstage", cfg.Domains.MGStage)
	registerHost("dmm", cfg.Domains.DMM)
	registerHost("xcity", cfg.Domains.XCity)

	return &Client{
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
		cfg:        cfg,
		limiter:    NewDomainRateLimiter(cfg.RateLimit),
		hostToSite: hostMap,
	}, nil
}

// SetTransport overrides the underlying RoundTripper (used in unit tests).
func (c *Client) SetTransport(rt http.RoundTripper) {
	c.httpClient.Transport = rt
}

func (c *Client) resolveSite(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if site, ok := c.hostToSite[host]; ok {
		return site
	}
	for _, known := range []string{"javbus", "javdb", "jav321", "dmm", "mgstage", "avsox", "xcity"} {
		if strings.Contains(host, known) {
			return known
		}
	}
	return host
}

func mergeCookies(configCookie string, extra map[string]string) string {
	kv := make(map[string]string)
	var order []string
	addPair := func(k, v string) {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" {
			return
		}
		if _, exists := kv[k]; !exists {
			order = append(order, k)
		}
		kv[k] = v
	}

	for _, part := range strings.Split(configCookie, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq > 0 {
			addPair(part[:eq], part[eq+1:])
		}
	}
	for k, v := range extra {
		addPair(k, v)
	}

	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, k+"="+kv[k])
	}
	return strings.Join(out, "; ")
}

// Do executes an HTTP request with rate limiting, per-site cookies, and retry logic.
func (c *Client) Do(method, rawURL string, body io.Reader, headers map[string]string, cookies map[string]string) (*http.Response, error) {
	site := c.resolveSite(rawURL)
	retries := c.cfg.Proxy.Retry
	if retries < 1 {
		retries = 1
	}

	var bodyBytes []byte
	if body != nil {
		var err error
		bodyBytes, err = io.ReadAll(body)
		if err != nil {
			return nil, err
		}
	}

	var lastErr error
	for attempt := 0; attempt < retries; attempt++ {
		if site != "" {
			c.limiter.Wait(site)
		}
		var reqBody io.Reader
		if bodyBytes != nil {
			reqBody = strings.NewReader(string(bodyBytes))
		}
		req, err := http.NewRequest(method, rawURL, reqBody)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", defaultUserAgent)
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,ja;q=0.8,en;q=0.7")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		cookieHeader := mergeCookies(c.cfg.Cookies.ForSite(site), cookies)
		if cookieHeader != "" {
			req.Header.Set("Cookie", cookieHeader)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			if attempt+1 < retries {
				time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
			}
			continue
		}
		if resp.StatusCode >= 500 && attempt+1 < retries {
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
			time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
			continue
		}
		return resp, nil
	}

	if netErr, ok := lastErr.(net.Error); ok && netErr.Timeout() {
		return nil, fmt.Errorf("%w: %v", ErrTimeout, lastErr)
	}
	return nil, lastErr
}

// GetText performs a GET request and returns the UTF-8 response body.
func (c *Client) GetText(rawURL string, cookies map[string]string) (string, error) {
	resp, err := c.Do(http.MethodGet, rawURL, nil, nil, cookies)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d for %s", resp.StatusCode, rawURL)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// PostFormText sends an application/x-www-form-urlencoded POST and returns the body text.
func (c *Client) PostFormText(rawURL string, form url.Values, cookies map[string]string) (string, error) {
	headers := map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
	}
	resp, err := c.Do(http.MethodPost, rawURL, strings.NewReader(form.Encode()), headers, cookies)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("HTTP %d for %s", resp.StatusCode, rawURL)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// DownloadFile downloads a remote resource to dest atomically.
func (c *Client) DownloadFile(rawURL, dest string) error {
	resp, err := c.Do(http.MethodGet, rawURL, nil, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d downloading %s", resp.StatusCode, rawURL)
	}
	if dir := filepath.Dir(dest); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := dest + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dest)
}
