package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chriscainx/AVDC/internal/config"
)

func TestWebUIEndpoints(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.ini")
	EnsureDefaultConfig(cfgPath)
	state := NewState(cfgPath)
	handler := NewHandler(state)

	// 1. GET /
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "AVDC") {
		t.Fatalf("GET / failed: code=%d", rec.Code)
	}

	// 2. GET /api/status
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/status failed: code=%d", rec.Code)
	}
	var snap StatusSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil || snap.Version != config.Version {
		t.Fatalf("unexpected status snapshot: %+v err=%v", snap, err)
	}

	// 3. GET & POST /api/config
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/config failed: code=%d", rec.Code)
	}
	var cfg config.AppConfig
	_ = json.Unmarshal(rec.Body.Bytes(), &cfg)
	cfg.Common.Website = "javdb"
	payload, _ := json.Marshal(cfg)

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewReader(payload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/config failed: code=%d body=%s", rec.Code, rec.Body.String())
	}

	reloaded, _ := config.LoadINI(cfgPath)
	if reloaded.Common.Website != "javdb" {
		t.Fatalf("expected persisted website=javdb, got %q", reloaded.Common.Website)
	}

	// 4. POST /api/scrape/stop when idle returns 409 Conflict
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/scrape/stop", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when stopping idle scrape, got %d", rec.Code)
	}

	// 5. GET /api/library and /api/media/image
	libRoot := filepath.Join(t.TempDir(), "JAV_output")
	movieDir := filepath.Join(libRoot, "ALDN-311")
	extraDir := filepath.Join(movieDir, "extrafanart")
	_ = os.MkdirAll(extraDir, 0o755)
	nfoXML := `<?xml version="1.0" encoding="UTF-8"?>
<movie>
  <title>ALDN-311 Test Title</title>
  <num>ALDN-311</num>
  <studio>TestStudio</studio>
  <release>2024-05-11</release>
  <actor><name>Actor A</name></actor>
  <tag>Drama</tag>
  <poster>ALDN-311-poster.jpg</poster>
  <fanart>ALDN-311-fanart.jpg</fanart>
</movie>`
	_ = os.WriteFile(filepath.Join(movieDir, "ALDN-311.nfo"), []byte(nfoXML), 0o644)
	posterFile := filepath.Join(movieDir, "ALDN-311-poster.jpg")
	_ = os.WriteFile(posterFile, []byte("fakejpg"), 0o644)
	_ = os.WriteFile(filepath.Join(movieDir, "ALDN-311-fanart.jpg"), []byte("fakejpg"), 0o644)
	_ = os.WriteFile(filepath.Join(extraDir, "fanart1.jpg"), []byte("fakejpg"), 0o644)

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/library?path="+url.QueryEscape(libRoot), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/library failed: code=%d", rec.Code)
	}
	var libResp struct {
		Root  string        `json:"root"`
		Items []LibraryItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &libResp); err != nil || len(libResp.Items) != 1 {
		t.Fatalf("unexpected /api/library response: %s err=%v", rec.Body.String(), err)
	}
	it := libResp.Items[0]
	if it.Number != "ALDN-311" || len(it.Actors) != 1 || len(it.ExtraFanart) != 1 || it.PosterPath != posterFile {
		t.Fatalf("unexpected library item: %+v", it)
	}

	// Valid image serves 200
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/media/image?path="+url.QueryEscape(posterFile), nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "fakejpg" {
		t.Fatalf("GET /api/media/image failed: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Non-image extension rejected with 400
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/media/image?path="+url.QueryEscape(cfgPath), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-image file, got %d", rec.Code)
	}

	// 6. POST /api/proxy/test against a local test server
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer targetSrv.Close()

	testPayload, _ := json.Marshal(map[string]any{
		"type":       "direct",
		"timeout":    5,
		"target_url": targetSrv.URL,
	})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/proxy/test", bytes.NewReader(testPayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/proxy/test failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var proxyResp struct {
		OK             bool   `json:"ok"`
		StatusCode     int    `json:"status_code"`
		EffectiveProxy string `json:"effective_proxy"`
		Error          string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &proxyResp); err != nil || !proxyResp.OK || proxyResp.StatusCode != 200 || proxyResp.EffectiveProxy != "direct" {
		t.Fatalf("unexpected /api/proxy/test response: %+v err=%v", proxyResp, err)
	}
}
