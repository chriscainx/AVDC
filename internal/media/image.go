package media

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	stdDraw "image/draw"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/chriscainx/AVDC/internal/config"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

//go:embed assets/*.png
var embeddedBadges embed.FS

var posOrder = map[string]int{
	"top_left":     0,
	"top_right":    1,
	"bottom_right": 2,
	"bottom_left":  3,
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

func saveJPEG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	encErr := jpeg.Encode(f, img, &jpeg.Options{Quality: 95})
	closeErr := f.Close()
	if encErr != nil {
		return encErr
	}
	return closeErr
}

// IsValidImage returns true if path exists and decodes cleanly as an image.
func IsValidImage(path string) bool {
	_, err := decodeImageFile(path)
	return err == nil
}

// ImageDimensions returns width and height of an image file.
func ImageDimensions(path string) (int, int, error) {
	img, err := decodeImageFile(path)
	if err != nil {
		return 0, 0, err
	}
	b := img.Bounds()
	return b.Dx(), b.Dy(), nil
}

// CropPosterFromThumb generates a 2:3-friendly poster via pure geometric cropping (no Baidu AI).
// mode == 1: standard DVD jacket right-half crop (w/1.9 .. w).
// mode == 0: centered 2:3 crop.
func CropPosterFromThumb(thumbPath, posterPath string, mode int) error {
	src, err := decodeImageFile(thumbPath)
	if err != nil {
		return err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var rect image.Rectangle
	if mode == 1 {
		left := int(float64(w) / 1.9)
		rect = image.Rect(b.Min.X+left, b.Min.Y, b.Max.X, b.Max.Y)
	} else {
		if float64(h)/float64(w) <= 1.5 {
			targetW := int(float64(h) / 1.5)
			if targetW > w {
				targetW = w
			}
			left := (w - targetW) / 2
			rect = image.Rect(b.Min.X+left, b.Min.Y, b.Min.X+left+targetW, b.Max.Y)
		} else {
			targetH := int(float64(w) * 1.5)
			if targetH > h {
				targetH = h
			}
			rect = image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+targetH)
		}
	}

	dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	stdDraw.Draw(dst, dst.Bounds(), src, rect.Min, stdDraw.Src)
	return saveJPEG(posterPath, dst)
}

func fastBoxBlur(src *image.RGBA, radius int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	tmp := image.NewRGBA(image.Rect(0, 0, w, h))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))

	// Horizontal pass
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var rSum, gSum, bSum, count int
			x0 := max(0, x-radius)
			x1 := min(w-1, x+radius)
			for i := x0; i <= x1; i++ {
				off := src.PixOffset(b.Min.X+i, b.Min.Y+y)
				rSum += int(src.Pix[off])
				gSum += int(src.Pix[off+1])
				bSum += int(src.Pix[off+2])
				count++
			}
			tmp.SetRGBA(x, y, color.RGBA{
				R: uint8(rSum / count),
				G: uint8(gSum / count),
				B: uint8(bSum / count),
				A: 255,
			})
		}
	}
	// Vertical pass
	for y := 0; y < h; y++ {
		y0 := max(0, y-radius)
		y1 := min(h-1, y+radius)
		for x := 0; x < w; x++ {
			var rSum, gSum, bSum, count int
			for j := y0; j <= y1; j++ {
				off := tmp.PixOffset(x, j)
				rSum += int(tmp.Pix[off])
				gSum += int(tmp.Pix[off+1])
				bSum += int(tmp.Pix[off+2])
				count++
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(rSum / count),
				G: uint8(gSum / count),
				B: uint8(bSum / count),
				A: 255,
			})
		}
	}
	return dst
}

// FixPosterAspect pads non-2:3 posters with a softly blurred background so media servers don't stretch them.
func FixPosterAspect(posterPath string) error {
	src, err := decodeImageFile(posterPath)
	if err != nil {
		return err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if h == 0 {
		return nil
	}
	ratio := float64(w) / float64(h)
	if ratio >= (2.0/3.0-0.05) && ratio <= (2.0/3.0+0.05) {
		return nil
	}
	targetH := int(1.5 * float64(w))
	if targetH <= h {
		return nil
	}

	// Downscale -> blur -> upscale for fast smooth background blur
	smallW := max(16, w/8)
	smallH := max(24, targetH/8)
	small := image.NewRGBA(image.Rect(0, 0, smallW, smallH))
	draw.BiLinear.Scale(small, small.Bounds(), src, b, draw.Over, nil)
	blurredSmall := fastBoxBlur(small, 6)

	bg := image.NewRGBA(image.Rect(0, 0, w, targetH))
	draw.CatmullRom.Scale(bg, bg.Bounds(), blurredSmall, blurredSmall.Bounds(), draw.Src, nil)

	yOffset := (targetH - h) / 2
	stdDraw.Draw(bg, image.Rect(0, yOffset, w, yOffset+h), src, b.Min, stdDraw.Src)
	return saveJPEG(posterPath, bg)
}

func loadBadge(filename, assetsDir string) (image.Image, error) {
	if assetsDir != "" {
		extPath := filepath.Join(assetsDir, filename)
		if _, err := os.Stat(extPath); err == nil {
			return decodeImageFile(extPath)
		}
	}
	raw, err := embeddedBadges.ReadFile("assets/" + filename)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	return img, err
}

// ApplyWatermarks overlays enabled transparent PNG badges clockwise starting from mark_pos.
func ApplyWatermarks(imagePath string, markCfg config.MarkConfig, hasCNSub, isLeak, isUncensored bool, assetsDir string) ([]string, error) {
	enabled := markCfg.EnabledMarks()
	type badgeSpec struct {
		label    string
		filename string
	}
	var toApply []badgeSpec
	if hasCNSub {
		if _, ok := enabled["SUB"]; ok {
			toApply = append(toApply, badgeSpec{"SUB", "SUB.png"})
		}
	}
	if isLeak {
		if _, ok := enabled["LEAK"]; ok {
			toApply = append(toApply, badgeSpec{"LEAK", "LEAK.png"})
		}
	}
	if isUncensored {
		if _, ok := enabled["UNCENSORED"]; ok {
			toApply = append(toApply, badgeSpec{"UNCENSORED", "UNCENSORED.png"})
		}
	}
	if len(toApply) == 0 {
		return nil, nil
	}

	baseImg, err := decodeImageFile(imagePath)
	if err != nil {
		return nil, err
	}
	bb := baseImg.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bb.Dx(), bb.Dy()))
	stdDraw.Draw(canvas, canvas.Bounds(), baseImg, bb.Min, stdDraw.Src)

	sizeDivisor := max(2, 14-markCfg.MarkSize)
	cornerIdx := posOrder[markCfg.MarkPos]

	var applied []string
	for _, spec := range toApply {
		badge, err := loadBadge(spec.filename, assetsDir)
		if err != nil {
			continue
		}
		bRect := badge.Bounds()
		if bRect.Dy() == 0 {
			continue
		}
		targetH := max(1, canvas.Bounds().Dy()/sizeDivisor)
		targetW := max(1, targetH*bRect.Dx()/bRect.Dy())

		resized := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
		draw.CatmullRom.Scale(resized, resized.Bounds(), badge, bRect, draw.Src, nil)

		cw, ch := canvas.Bounds().Dx(), canvas.Bounds().Dy()
		positions := [4]image.Point{
			{X: 0, Y: 0},
			{X: cw - targetW, Y: 0},
			{X: cw - targetW, Y: ch - targetH},
			{X: 0, Y: ch - targetH},
		}
		pt := positions[cornerIdx]
		dstRect := image.Rect(pt.X, pt.Y, pt.X+targetW, pt.Y+targetH)
		stdDraw.Draw(canvas, dstRect, resized, image.Point{}, stdDraw.Over)

		cornerIdx = (cornerIdx + 1) % 4
		applied = append(applied, spec.label)
	}

	if len(applied) > 0 {
		if err := saveJPEG(imagePath, canvas); err != nil {
			return nil, err
		}
	}
	return applied, nil
}
