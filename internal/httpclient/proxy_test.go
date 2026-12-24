package httpclient

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/chriscainx/AVDC/internal/config"
)

func TestResolveWindowsProxy(t *testing.T) {
	mustURL := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", raw, err)
		}
		return u
	}

	cases := []struct {
		name     string
		target   string
		enabled  bool
		server   string
		override string
		want     string
	}{
		{
			name:    "disabled",
			target:  "https://javdb.com/v/abc",
			enabled: false,
			server:  "127.0.0.1:7890",
			want:    "",
		},
		{
			name:     "single host:port",
			target:   "https://javdb.com/v/abc",
			enabled:  true,
			server:   "127.0.0.1:7890",
			override: "localhost;127.*;<local>",
			want:     "http://127.0.0.1:7890",
		},
		{
			name:     "per-protocol https",
			target:   "https://javbus.com/ABP-123",
			enabled:  true,
			server:   "http=127.0.0.1:7890;https=127.0.0.1:7891;socks=127.0.0.1:7892",
			override: "<local>",
			want:     "http://127.0.0.1:7891",
		},
		{
			name:     "socks only normalized to socks5",
			target:   "https://javbus.com/ABP-123",
			enabled:  true,
			server:   "socks=127.0.0.1:1080",
			override: "<local>",
			want:     "socks5://127.0.0.1:1080",
		},
		{
			name:     "override localhost via <local>",
			target:   "http://localhost:8096/emby/Persons",
			enabled:  true,
			server:   "127.0.0.1:7890",
			override: "<local>",
			want:     "",
		},
		{
			name:     "override intranet hostname via <local>",
			target:   "http://nas-server:8096/emby/Persons",
			enabled:  true,
			server:   "127.0.0.1:7890",
			override: "<local>",
			want:     "",
		},
		{
			name:     "override wildcard IP",
			target:   "http://192.168.1.50:8096/emby",
			enabled:  true,
			server:   "127.0.0.1:7890",
			override: "localhost;127.*;192.168.*",
			want:     "",
		},
		{
			name:     "override wildcard domain",
			target:   "https://emby.home.local/api",
			enabled:  true,
			server:   "127.0.0.1:7890",
			override: "*.home.local",
			want:     "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveWindowsProxy(mustURL(tc.target), tc.enabled, tc.server, tc.override)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			gotStr := ""
			if got != nil {
				gotStr = got.String()
			}
			if gotStr != tc.want {
				t.Fatalf("got %q, want %q", gotStr, tc.want)
			}
		})
	}
}

func TestSystemProxyEnvAndClientModes(t *testing.T) {
	// Start a mock HTTP proxy server that answers directly with "via-proxy".
	var proxiedURL string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxiedURL = r.URL.String()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("via-proxy"))
	}))
	defer proxySrv.Close()

	t.Setenv("HTTP_PROXY", proxySrv.URL)
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("ALL_PROXY", "")
	t.Setenv("NO_PROXY", "")

	// 1. DefaultConfig ("system") should route through HTTP_PROXY.
	cfg := config.DefaultConfig()
	cfg.Proxy.Retry = 1
	cfg.RateLimit.Default = 0
	client, err := NewFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewFromConfig(default): %v", err)
	}
	body, err := client.GetText("http://example.invalid/test-system", nil)
	if err != nil {
		t.Fatalf("GetText via system proxy failed: %v", err)
	}
	if body != "via-proxy" || proxiedURL != "http://example.invalid/test-system" {
		t.Fatalf("unexpected proxy response: body=%q proxiedURL=%q", body, proxiedURL)
	}

	// 2. Legacy type="no" should also obey system proxy.
	proxiedURL = ""
	cfgLegacy := config.DefaultConfig()
	cfgLegacy.Proxy.Type = "no"
	cfgLegacy.Proxy.Retry = 1
	cfgLegacy.RateLimit.Default = 0
	clientLegacy, err := NewFromConfig(cfgLegacy)
	if err != nil {
		t.Fatalf("NewFromConfig(legacy no): %v", err)
	}
	body, err = clientLegacy.GetText("http://example.invalid/test-legacy", nil)
	if err != nil {
		t.Fatalf("GetText via legacy no failed: %v", err)
	}
	if body != "via-proxy" || proxiedURL != "http://example.invalid/test-legacy" {
		t.Fatalf("legacy no did not route through system proxy: body=%q proxiedURL=%q", body, proxiedURL)
	}

	// 3. Explicit type="direct" must disable transport.Proxy.
	cfgDirect := config.DefaultConfig()
	cfgDirect.Proxy.Type = "direct"
	clientDirect, err := NewFromConfig(cfgDirect)
	if err != nil {
		t.Fatalf("NewFromConfig(direct): %v", err)
	}
	tr, ok := clientDirect.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("expected *http.Transport")
	}
	if tr.Proxy != nil {
		t.Fatalf("expected transport.Proxy == nil for direct mode")
	}

	// 4. ALL_PROXY fallback when HTTP_PROXY is empty.
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("ALL_PROXY", "socks://127.0.0.1:7891")
	req, _ := http.NewRequest(http.MethodGet, "https://javdb.com/v/xyz", nil)
	u, err := systemProxyFunc(req)
	if err != nil {
		t.Fatalf("systemProxyFunc(ALL_PROXY): %v", err)
	}
	if u == nil || u.String() != "socks5://127.0.0.1:7891" {
		t.Fatalf("expected socks5://127.0.0.1:7891, got %v", u)
	}
}

func TestResolveSynologyProxy(t *testing.T) {
	mustURL := func(raw string) *url.URL {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", raw, err)
		}
		return u
	}

	cases := []struct {
		name   string
		target string
		conf   string
		want   string
	}{
		{
			name:   "disabled",
			target: "https://www.javbus.com",
			conf: `
proxy_enabled="no"
http_host="192.168.1.10"
http_port="7890"
`,
			want: "",
		},
		{
			name:   "enabled shared http/https proxy",
			target: "https://www.javbus.com",
			conf: `
proxy_enabled="yes"
http_host="192.168.1.10"
http_port="7890"
adv_enabled="no"
`,
			want: "http://192.168.1.10:7890",
		},
		{
			name:   "enabled different https proxy",
			target: "https://javdb.com",
			conf: `
proxy_enabled="yes"
http_host="192.168.1.10"
http_port="7890"
adv_enabled="yes"
https_host="192.168.1.20"
https_port="8443"
`,
			want: "http://192.168.1.20:8443",
		},
		{
			name:   "enabled with auth",
			target: "https://www.jav321.com",
			conf: `
proxy_enabled="yes"
http_host="127.0.0.1"
http_port="7890"
auth_enabled="yes"
proxy_user="nasuser"
proxy_pwd="s3cr3t!"
`,
			want: "http://nasuser:s3cr3t%21@127.0.0.1:7890",
		},
		{
			name:   "bypass local and wildcard lan",
			target: "http://192.168.1.50:8096/emby",
			conf: `
proxy_enabled="yes"
http_host="127.0.0.1"
http_port="7890"
bypass_enabled="yes"
bypass_list="192.168.*,*.local"
`,
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveSynologyProxy(mustURL(tc.target), tc.conf)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			gotStr := ""
			if got != nil {
				gotStr = got.String()
			}
			if gotStr != tc.want {
				t.Fatalf("got %q, want %q", gotStr, tc.want)
			}
		})
	}
}

func TestResolveEffectiveProxy(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Proxy.Type = "http"
	cfg.Proxy.Proxy = "http://user:secret@192.168.1.10:7890"
	got, err := ResolveEffectiveProxy(cfg, "https://www.javbus.com")
	if err != nil {
		t.Fatalf("ResolveEffectiveProxy: %v", err)
	}
	if got != "http://user:xxxxx@192.168.1.10:7890" {
		t.Fatalf("expected redacted proxy, got %q", got)
	}

	cfg.Proxy.Type = "direct"
	got, err = ResolveEffectiveProxy(cfg, "https://www.javbus.com")
	if err != nil || got != "direct" {
		t.Fatalf("expected direct, got %q err=%v", got, err)
	}
}
