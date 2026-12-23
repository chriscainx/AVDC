package pipeline

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
)

type stubRT func(*http.Request) (*http.Response, error)

func (f stubRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func makeJPEGBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 20, G: 40, B: 60, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	return buf.Bytes()
}

func TestPipelineEndToEnd(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "SSIS-001-C.mp4")
	subPath := filepath.Join(root, "SSIS-001-C.srt")
	_ = os.WriteFile(videoPath, []byte("fake video"), 0o644)
	_ = os.WriteFile(subPath, []byte("1\n00:00:01,000 --> 00:00:02,000\nHi\n"), 0o644)

	cfg := config.DefaultConfig()
	cfg.RateLimit = config.RateLimitConfig{}
	cfg.Common.Website = "javbus"
	client, _ := httpclient.NewFromConfig(cfg)

	jpgBytes := makeJPEGBytes(800, 538)
	detailHTML := `
	<div class="container">
	  <h3>SSIS-001 Demo Movie</h3>
	  <a class="bigImage" href="/cover.jpg"></a>
	  <div class="info">
	    <p><span class="header">識別碼:</span> <span>SSIS-001</span></p>
	    <p><span class="header">發行日期:</span> 2024-06-01</p>
	    <p><span class="header">長度:</span> 110分鐘</p>
	    <p><span class="header">製作商:</span> <a href="#">S1</a></p>
	  </div>
	  <div class="star-name"><a href="#">StarA</a></div>
	</div>`

	client.SetTransport(stubRT(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, ".jpg") {
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(bytes.NewReader(jpgBytes)),
				Header:     make(http.Header),
			}, nil
		}
		if strings.Contains(r.URL.Path, "/search/") {
			return &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(`<div id="waterfall"><a class="movie-box" href="/SSIS-001"><date>SSIS-001</date></a></div>`)),
				Header:     make(http.Header),
			}, nil
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(detailHTML)),
			Header:     make(http.Header),
		}, nil
	}))

	pipe, err := New(cfg, client, "", Callbacks{})
	if err != nil {
		t.Fatalf("pipeline.New failed: %v", err)
	}
	results := pipe.ProcessDirectory(root, "javbus")
	if len(results) != 1 || results[0].Status != "success" {
		t.Fatalf("expected 1 successful result, got %+v", results)
	}
	res := results[0]
	for _, p := range []string{res.NFOPath, res.PosterPath, res.ThumbPath} {
		if p == "" {
			t.Fatalf("expected non-empty output artifact path in %+v", res)
		}
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing output file %s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(res.OutputDir, "SSIS-001-C.srt")); err != nil {
		t.Fatalf("expected subtitle moved alongside video: %v", err)
	}
}
