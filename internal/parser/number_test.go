package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chriscainx/AVDC/internal/config"
)

func TestExtractNumber(t *testing.T) {
	cases := []struct {
		file   string
		escape string
		want   string
	}{
		{"SSIS-001-C.mp4", "1080p,720p", "SSIS-001"},
		{"[22-sht.me]MIDE139-1080p.mkv", "1080p,22-sht.me", "MIDE-139"},
		{"FC2-PPV-1234567.mp4", "", "FC2-1234567"},
		{"fc2_ppv_9876543-CD1.mp4", "", "FC2-9876543"},
		{"200GANA-2150.mp4", "", "200GANA-2150"},
		{"sexart.15.06.14.mp4", "", "sexart.15.06.14"},
		{"ssni00644.mp4", "", "ssni00644"},
		{"012345-678.mp4", "", "012345-678"},
		{"HEYZO-1031.mp4", "", "HEYZO-1031"},
	}

	for _, tc := range cases {
		got := ExtractNumber(tc.file, tc.escape)
		if got != tc.want {
			t.Errorf("ExtractNumber(%q) = %q, want %q", tc.file, got, tc.want)
		}
	}
}

func TestParseAndDiscover(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "JAV_output"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "SSIS-123-C.mp4"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "sub", "HEYZO-1031-流出.mkv"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "JAV_output", "SKIP-001.mp4"), []byte("x"), 0o644)

	cfg := config.DefaultConfig()
	movies := DiscoverMovies(dir, cfg.Media.MediaExtensions(), cfg.Escape.Folders)
	if len(movies) != 2 {
		t.Fatalf("expected 2 movies, got %d: %v", len(movies), movies)
	}

	info := ParseMediaFile(filepath.Join(dir, "sub", "HEYZO-1031-流出.mkv"), cfg)
	if info.Number != "HEYZO-1031" || !info.IsLeak || !info.IsUncensored {
		t.Fatalf("unexpected MediaFileInfo: %+v", info)
	}
}
