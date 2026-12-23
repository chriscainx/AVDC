package config

import (
	"path/filepath"
	"testing"
)

func TestINIRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.ini")

	orig := DefaultConfig()
	orig.Common.Website = "javdb"
	orig.Proxy.Type = "socks5"
	orig.Proxy.Proxy = "127.0.0.1:1080"
	orig.Cookies.JavDB = "_jdb_session=abc; over18=1"
	orig.RateLimit.JavDB = 2.5
	orig.Mark.MarkPos = "bottom_right"

	if err := orig.SaveINI(path); err != nil {
		t.Fatalf("SaveINI failed: %v", err)
	}

	loaded, err := LoadINI(path)
	if err != nil {
		t.Fatalf("LoadINI failed: %v", err)
	}
	if loaded.Common.Website != "javdb" {
		t.Fatalf("website mismatch: got %q", loaded.Common.Website)
	}
	if loaded.Proxy.Type != "socks5" || loaded.Proxy.Proxy != "127.0.0.1:1080" {
		t.Fatalf("proxy mismatch: %+v", loaded.Proxy)
	}
	if loaded.Cookies.ForSite("javdb") != "_jdb_session=abc; over18=1" {
		t.Fatalf("cookie mismatch: got %q", loaded.Cookies.ForSite("javdb"))
	}
	if loaded.RateLimit.ForSite("javdb") != 2.5 {
		t.Fatalf("rate limit mismatch: got %v", loaded.RateLimit.ForSite("javdb"))
	}
	if loaded.Mark.MarkPos != "bottom_right" {
		t.Fatalf("mark_pos mismatch: got %q", loaded.Mark.MarkPos)
	}
}
