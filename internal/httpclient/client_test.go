package httpclient

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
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

func TestDownloadFileWithRefererAndCancel(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Proxy.Retry = 1
	cfg.RateLimit.Default = 0
	client, err := NewFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewFromConfig failed: %v", err)
	}

	var gotRef, gotAccept string
	client.SetTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotRef = r.Header.Get("Referer")
		gotAccept = r.Header.Get("Accept")
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader("imgdata")),
			Header:     make(http.Header),
		}, nil
	}))

	dest := filepath.Join(t.TempDir(), "cover.jpg")
	if err := client.DownloadFileWithReferer("https://www.javbus.com/pics/cover/abc_b.jpg", dest, "https://www.javbus.com/ALDN-311"); err != nil {
		t.Fatalf("DownloadFileWithReferer failed: %v", err)
	}
	if gotRef != "https://www.javbus.com/ALDN-311" {
		t.Fatalf("expected explicit Referer, got %q", gotRef)
	}
	if !strings.Contains(gotAccept, "image/") {
		t.Fatalf("expected image Accept header, got %q", gotAccept)
	}

	// Default DownloadFile should still synthesize same-origin Referer.
	dest2 := filepath.Join(t.TempDir(), "cover2.jpg")
	if err := client.DownloadFile("https://www.javbus.com/pics/cover/abc_b.jpg", dest2); err != nil {
		t.Fatalf("DownloadFile failed: %v", err)
	}
	if gotRef != "https://www.javbus.com/" {
		t.Fatalf("expected same-origin Referer, got %q", gotRef)
	}

	// Cross-origin CDN rejecting foreign Referer (like jav321 -> aventertainments.com)
	// should try same-origin Referer first and succeed without hitting 403.
	var seenRefs []string
	client.SetTransport(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		ref := r.Header.Get("Referer")
		seenRefs = append(seenRefs, ref)
		if strings.Contains(ref, "jav321.com") {
			return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("forbidden")), Header: make(http.Header)}, nil
		}
		if ref != "" {
			// Simulate CDN that rejects even same-origin Referer and only accepts empty Referer
			return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("forbidden")), Header: make(http.Header)}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("webpdata")), Header: make(http.Header)}, nil
	}))
	dest3 := filepath.Join(t.TempDir(), "cover3.webp")
	if err := client.DownloadFileWithReferer("https://imgs02.aventertainments.com/new/bigcover/dvd1smbd-171.webp", dest3, "https://www.jav321.com/video/smbd171"); err != nil {
		t.Fatalf("cross-origin fallback download failed: %v", err)
	}
	if len(seenRefs) != 2 || seenRefs[0] != "https://imgs02.aventertainments.com/" || seenRefs[1] != "" {
		t.Fatalf("unexpected cross-origin Referer sequence: %v", seenRefs)
	}

	// Canceled context must abort immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client.SetContext(ctx)
	if _, err := client.GetText("https://www.javbus.com/ALDN-311", nil); err == nil {
		t.Fatalf("expected error on canceled context")
	}
}
