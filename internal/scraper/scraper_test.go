package scraper

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
)

type mockRT func(*http.Request) (*http.Response, error)

func (f mockRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func okResp(body string) *http.Response {
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

func TestJavBusAndRouter(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.RateLimit = config.RateLimitConfig{}
	client, err := httpclient.NewFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewFromConfig failed: %v", err)
	}

	searchHTML := `
	<div id="waterfall">
	  <a class="movie-box" href="/SSIS-001">
	    <img src="/pics/thumb/ssis001.jpg"/>
	    <date>SSIS-001</date>
	  </a>
	</div>`
	detailHTML := `
	<div class="container">
	  <h3>SSIS-001 Amazing Title</h3>
	  <a class="bigImage" href="/pics/cover/ssis001_b.jpg"></a>
	  <div class="info">
	    <p><span class="header">識別碼:</span> <span>SSIS-001</span></p>
	    <p><span class="header">發行日期:</span> 2024-05-01</p>
	    <p><span class="header">長度:</span> 120分鐘</p>
	    <p><span class="header">製作商:</span> <a href="#">S1</a></p>
	    <p><span class="header">發行商:</span> <a href="#">S1 NO.1</a></p>
	    <p><span class="header">導演:</span> <a href="#">Director A</a></p>
	    <p><span class="header">系列:</span> <a href="#">Series X</a></p>
	  </div>
	  <div class="star-name"><a href="#">Actor One</a></div>
	  <a class="avatar-box"><img src="/pics/actress/a1.jpg"/><span>Actor One</span></a>
	  <span class="genre"><label><a href="#">Tag1</a></label></span>
	</div>`

	client.SetTransport(mockRT(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "/search/") {
			return okResp(searchHTML), nil
		}
		return okResp(detailHTML), nil
	}))

	router := NewRouter(client, cfg)
	meta := router.Scrape("SSIS-001", "javbus", "")
	if !meta.IsValid() {
		t.Fatalf("expected valid metadata, got %+v", meta)
	}
	if meta.Title != "Amazing Title" || meta.Studio != "S1" || meta.Year != "2024" || meta.Runtime != "120" {
		t.Fatalf("unexpected scraped fields: %+v", meta)
	}
	if len(meta.Actors) != 1 || meta.Actors[0] != "Actor One" {
		t.Fatalf("unexpected actors: %+v", meta.Actors)
	}
	if meta.Cover != "https://www.javbus.com/pics/cover/ssis001_b.jpg" {
		t.Fatalf("unexpected cover URL: %q", meta.Cover)
	}
}

func TestJavDBScraper(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.RateLimit = config.RateLimitConfig{}
	client, _ := httpclient.NewFromConfig(cfg)

	detailHTML := `
	<h2 class="title"><strong class="current-title">FC2-1234567 Sample FC2</strong></h2>
	<div class="panel-block"><strong>番號:</strong><span class="value">FC2-1234567</span></div>
	<div class="panel-block"><strong>日期:</strong><span class="value">2025-01-15</span></div>
	<div class="panel-block"><strong>時長:</strong><span class="value">65 分鍾</span></div>
	<div class="panel-block"><strong>片商:</strong><span class="value"><a>Creator</a></span></div>
	<div class="panel-block"><strong>類別:</strong><span class="value"><a>Amateur</a></span></div>
	<span class="score-label">4.75分</span>
	<img class="video-cover" src="https://cdn.example.com/fc2.jpg"/>`

	client.SetTransport(mockRT(func(r *http.Request) (*http.Response, error) {
		return okResp(detailHTML), nil
	}))

	sc := NewJavDB(client, cfg.Domains)
	meta := sc.Scrape("FC2-1234567", Options{AppointURL: "https://javdb.com/v/xyz"})
	if !meta.IsValid() || meta.Title != "Sample FC2" || meta.Score != "4.75" || meta.ImageCut != 3 {
		t.Fatalf("unexpected javdb meta: %+v", meta)
	}
}
