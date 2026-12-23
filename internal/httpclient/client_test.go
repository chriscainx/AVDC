package httpclient

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chriscainx/AVDC/internal/config"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPerSiteCookieAndRateLimit(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Cookies.JavDB = "_jdb_session=secret123; locale=zh"
	cfg.RateLimit.JavDB = 0.08
	cfg.Proxy.Retry = 1

	client, err := NewFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewFromConfig failed: %v", err)
	}

	var gotCookie string
	var timestamps []time.Time
	client.SetTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotCookie = r.Header.Get("Cookie")
		timestamps = append(timestamps, time.Now())
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader("ok")),
			Header:     make(http.Header),
		}, nil
	}))

	if _, err := client.GetText("https://javdb.com/v/abc", map[string]string{"over18": "1"}); err != nil {
		t.Fatalf("first GetText failed: %v", err)
	}
	if _, err := client.GetText("https://javdb.com/v/def", nil); err != nil {
		t.Fatalf("second GetText failed: %v", err)
	}

	if !strings.Contains(gotCookie, "_jdb_session=secret123") {
		t.Fatalf("expected configured javdb cookie, got %q", gotCookie)
	}
	if len(timestamps) != 2 || timestamps[1].Sub(timestamps[0]) < 60*time.Millisecond {
		t.Fatalf("rate limiter did not throttle consecutive javdb requests: %v", timestamps)
	}
}
