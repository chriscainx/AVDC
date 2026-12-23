package media

import (
	"encoding/xml"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/model"
)

func createTestJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 80, B: 120, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create jpeg failed: %v", err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode jpeg failed: %v", err)
	}
}

func TestBuildNFOXMLSafety(t *testing.T) {
	meta := model.MovieMetadata{
		Number:   "SSIS-001",
		Title:    `Title & <Special> "Chars"`,
		Studio:   "S1",
		Year:     "2024",
		Release:  "2024-05-01",
		Runtime:  "120",
		Score:    "4.5",
		Actors:   []string{"Actor A"},
		Tags:     []string{"HD"},
		ImageCut: 1,
	}
	xmlStr, err := BuildNFOXML(meta, "SSIS-001", "number-title", true, false)
	if err != nil {
		t.Fatalf("BuildNFOXML failed: %v", err)
	}
	var parsed any
	if err := xml.Unmarshal([]byte(xmlStr), &parsed); err != nil {
		t.Fatalf("generated NFO is not valid XML: %v\n%s", err, xmlStr)
	}
	if !strings.Contains(xmlStr, "中文字幕") {
		t.Fatalf("expected CN sub tag in NFO:\n%s", xmlStr)
	}
}

func TestCropFixAndEmbeddedWatermarks(t *testing.T) {
	dir := t.TempDir()
	thumb := filepath.Join(dir, "thumb.jpg")
	poster := filepath.Join(dir, "poster.jpg")
	createTestJPEG(t, thumb, 800, 538)

	if err := CropPosterFromThumb(thumb, poster, 1); err != nil {
		t.Fatalf("CropPosterFromThumb failed: %v", err)
	}
	w, h, err := ImageDimensions(poster)
	if err != nil || w <= 0 || h != 538 {
		t.Fatalf("unexpected cropped dimensions: %dx%d err=%v", w, h, err)
	}
	if err := FixPosterAspect(poster); err != nil {
		t.Fatalf("FixPosterAspect failed: %v", err)
	}

	markCfg := config.DefaultConfig().Mark
	applied, err := ApplyWatermarks(poster, markCfg, true, true, true, "")
	if err != nil {
		t.Fatalf("ApplyWatermarks failed: %v", err)
	}
	if len(applied) != 3 {
		t.Fatalf("expected 3 embedded watermarks applied, got %v", applied)
	}
}
