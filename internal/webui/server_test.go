package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
}
