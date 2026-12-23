package pipeline

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/media"
	"github.com/chriscainx/AVDC/internal/model"
	"github.com/chriscainx/AVDC/internal/parser"
	"github.com/chriscainx/AVDC/internal/scraper"
)

type Callbacks struct {
	OnLog      func(msg string)
	OnProgress func(cur, total int)
	OnItemDone func(res model.ProcessResult)
}

type Pipeline struct {
	cfg       *config.AppConfig
	http      *httpclient.Client
	router    *scraper.Router
	assetsDir string
	cb        Callbacks
}

func New(cfg *config.AppConfig, http *httpclient.Client, assetsDir string, cb Callbacks) (*Pipeline, error) {
	if http == nil {
		var err error
		http, err = httpclient.NewFromConfig(cfg)
		if err != nil {
			return nil, err
		}
	}
	return &Pipeline{
		cfg:       cfg,
		http:      http,
		router:    scraper.NewRouter(http, cfg),
		assetsDir: assetsDir,
		cb:        cb,
	}, nil
}

func (p *Pipeline) log(msg string) {
	if p.cb.OnLog != nil {
		p.cb.OnLog(msg)
	}
}

func (p *Pipeline) progress(cur, total int) {
	if p.cb.OnProgress != nil {
		p.cb.OnProgress(cur, total)
	}
}

func (p *Pipeline) itemDone(res model.ProcessResult) {
	if p.cb.OnItemDone != nil {
		p.cb.OnItemDone(res)
	}
}

func moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Cross-device fallback: copy then remove
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		in.Close()
		return err
	}
	_, copyErr := io.Copy(out, in)
	in.Close()
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(dst)
		return copyErr
	}
	if closeErr != nil {
		os.Remove(dst)
		return closeErr
	}
	return os.Remove(src)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func (p *Pipeline) moveToFailed(src, failedDir string) {
	if !p.cfg.Common.FailedFileMove || p.cfg.Common.SoftLink {
		return
	}
	if _, err := os.Stat(src); err != nil {
		return
	}
	dest := filepath.Join(failedDir, filepath.Base(src))
	if _, err := os.Stat(dest); err == nil {
		return
	}
	if err := moveFile(src, dest); err == nil {
		p.log("[-] Moved to failed folder: " + filepath.Base(src))
	}
}

func (p *Pipeline) downloadImageWithReferer(ctx context.Context, rawURL, dest, referer string) error {
	if !strings.HasPrefix(rawURL, "http") {
		return fmt.Errorf("invalid image URL %q", rawURL)
	}
	if media.IsValidImage(dest) {
		return nil
	}
	retries := max(1, p.cfg.Proxy.Retry)
	var lastErr error
	for i := 0; i < retries; i++ {
		if ctx != nil && ctx.Err() != nil {
			_ = os.Remove(dest)
			return ctx.Err()
		}
		err := p.http.DownloadFileWithReferer(rawURL, dest, referer)
		if err == nil {
			if media.IsValidImage(dest) {
				return nil
			}
			lastErr = fmt.Errorf("downloaded content is not a valid image")
		} else {
			lastErr = err
		}
	}
	_ = os.Remove(dest)
	return lastErr
}

func (p *Pipeline) moveMediaAndSubtitles(srcPath, outputDir, namingRule, failedDir string) bool {
	ext := filepath.Ext(srcPath)
	target := filepath.Join(outputDir, namingRule+ext)
	if _, err := os.Stat(target); err == nil {
		p.log("[+] Movie already exists: " + filepath.Base(target))
		if filepath.Dir(srcPath) != outputDir {
			p.moveToFailed(srcPath, failedDir)
		}
		return false
	}

	if p.cfg.Common.SoftLink {
		absSrc, _ := filepath.Abs(srcPath)
		if err := os.Symlink(absSrc, target); err == nil {
			p.log("[+] Movie linked: " + filepath.Base(target))
		}
	} else {
		if err := moveFile(srcPath, target); err == nil {
			p.log("[+] Movie moved: " + filepath.Base(target))
		}
	}

	movedSub := false
	stem := strings.TrimSuffix(filepath.Base(srcPath), ext)
	dir := filepath.Dir(srcPath)
	for _, subExt := range p.cfg.Media.SubtitleExtensions() {
		cand := filepath.Join(dir, stem+subExt)
		if _, err := os.Stat(cand); err == nil {
			subTarget := filepath.Join(outputDir, namingRule+subExt)
			if err := moveFile(cand, subTarget); err == nil {
				p.log("[+] Subtitle moved: " + filepath.Base(subTarget))
				movedSub = true
			}
		}
	}
	return movedSub
}

func (p *Pipeline) cleanupEmptyDirs(rootDir string) {
	var dirs []string
	_ = filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != rootDir {
			dirs = append(dirs, path)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		entries, err := os.ReadDir(dirs[i])
		if err == nil && len(entries) == 0 {
			if os.Remove(dirs[i]) == nil {
				p.log("[+] Deleted empty folder: " + dirs[i])
			}
		}
	}
}

// ProcessFile scrapes metadata and organizes a single local media file.
func (p *Pipeline) ProcessFile(srcPath, mediaRoot, website, appointNumber, appointURL string) model.ProcessResult {
	return p.ProcessFileCtx(context.Background(), srcPath, mediaRoot, website, appointNumber, appointURL)
}

// ProcessFileCtx scrapes metadata and organizes a single local media file with cancellation support.
func (p *Pipeline) ProcessFileCtx(ctx context.Context, srcPath, mediaRoot, website, appointNumber, appointURL string) model.ProcessResult {
	if ctx == nil {
		ctx = context.Background()
	}
	p.http.SetContext(ctx)
	if ctx.Err() != nil {
		return model.ProcessResult{
			Filepath: srcPath,
			Filename: filepath.Base(srcPath),
			Status:   "stopped",
			Message:  "Stopped by user",
		}
	}

	root := mediaRoot
	if root == "" {
		if p.cfg.Media.MediaPath != "" {
			root = p.cfg.Media.MediaPath
		} else {
			root = filepath.Dir(srcPath)
		}
	}
	successRoot := filepath.Join(root, p.cfg.Common.SuccessOutputFolder)
	failedRoot := filepath.Join(root, p.cfg.Common.FailedOutputFolder)

	info := parser.ParseMediaFile(srcPath, p.cfg)
	number := strings.TrimSpace(appointNumber)
	if number == "" {
		number = info.Number
	}
	site := strings.TrimSpace(website)
	if site == "" {
		site = p.cfg.Common.Website
	}

	p.log(fmt.Sprintf("[!] Processing [%s] -> number [%s] (site=%s)", filepath.Base(srcPath), number, site))
	meta := p.router.Scrape(number, site, appointURL)

	if ctx.Err() != nil {
		return model.ProcessResult{
			Filepath: srcPath,
			Filename: filepath.Base(srcPath),
			Number:   number,
			Status:   "stopped",
			Message:  "Stopped by user",
		}
	}

	if meta.Website == "timeout" {
		res := model.ProcessResult{
			Filepath: srcPath,
			Filename: filepath.Base(srcPath),
			Number:   number,
			Status:   "timeout",
			Message:  "Network timeout",
		}
		p.itemDone(res)
		return res
	}

	if !meta.IsValid() {
		p.log("[-] Metadata not found for " + number)
		p.moveToFailed(srcPath, failedRoot)
		res := model.ProcessResult{
			Filepath: srcPath,
			Filename: filepath.Base(srcPath),
			Number:   number,
			Status:   "not_found",
			Message:  "Not found",
		}
		p.itemDone(res)
		return res
	}

	p.log(fmt.Sprintf("[+] Matched [%s] from %s: %s", meta.Number, meta.Source, meta.Title))

	relFolder := parser.EscapePath(meta.RenderTemplate(p.cfg.NameRule.FolderName), p.cfg.Escape.Literals)
	outputDir := filepath.Join(successRoot, filepath.FromSlash(relFolder))
	_ = os.MkdirAll(outputDir, 0o755)

	namingRule := meta.RenderTemplate(p.cfg.NameRule.NamingFile)
	if info.IsLeak {
		namingRule += "-流出"
	}
	if info.Part != "" {
		namingRule += info.Part
	}
	if info.HasCNSub {
		namingRule += "-C"
	}

	thumbPath := filepath.Join(outputDir, namingRule+"-thumb.jpg")
	posterPath := filepath.Join(outputDir, namingRule+"-poster.jpg")
	fanartPath := filepath.Join(outputDir, namingRule+"-fanart.jpg")
	nfoPath := ""

	hasCNSub := info.HasCNSub
	isUncensored := info.IsUncensored || meta.IsUncensored || meta.ImageCut == 3

	if p.cfg.Common.MainMode == 1 {
		if meta.Cover != "" {
			if err := p.downloadImageWithReferer(ctx, meta.Cover, thumbPath, meta.Website); err != nil {
				if ctx.Err() != nil {
					return model.ProcessResult{
						Filepath: srcPath,
						Filename: filepath.Base(srcPath),
						Number:   number,
						Status:   "stopped",
						Message:  "Stopped by user",
					}
				}
				p.log(fmt.Sprintf("[-] Failed to download cover for %s (source=%s, url=%s): %v", number, meta.Source, meta.Cover, err))
				p.moveToFailed(srcPath, failedRoot)
				metaCopy := meta
				res := model.ProcessResult{
					Filepath: srcPath,
					Filename: filepath.Base(srcPath),
					Number:   number,
					Status:   "error",
					Metadata: &metaCopy,
					Message:  "Cover download failed: " + err.Error(),
				}
				p.itemDone(res)
				return res
			}
		}

		if p.cfg.FileDownload.Poster && media.IsValidImage(thumbPath) {
			imagecut := meta.ImageCut
			if imagecut == 3 && p.cfg.Uncensored.UncensoredPoster == 1 {
				imagecut = 0
			}
			posterReady := false
			if imagecut == 3 && meta.CoverSmall != "" {
				tmpSmall := filepath.Join(outputDir, "cover_small.tmp.jpg")
				if p.downloadImageWithReferer(ctx, meta.CoverSmall, tmpSmall, meta.Website) == nil {
					if w, h, err := media.ImageDimensions(tmpSmall); err == nil && w > 0 {
						ratio := float64(h) / float64(w)
						if ratio >= 1.4 && ratio <= 1.6 {
							_ = copyFile(tmpSmall, posterPath)
							posterReady = true
						}
					}
					_ = os.Remove(tmpSmall)
				}
				if !posterReady {
					imagecut = 0
				}
			}
			if !posterReady {
				if _, err := os.Stat(posterPath); err != nil {
					mode := 0
					if imagecut == 1 {
						mode = 1
					}
					_ = media.CropPosterFromThumb(thumbPath, posterPath, mode)
				}
			}
			if _, err := os.Stat(posterPath); err == nil {
				_ = media.FixPosterAspect(posterPath)
			}
		}

		if p.cfg.FileDownload.Fanart && media.IsValidImage(thumbPath) {
			if _, err := os.Stat(fanartPath); err != nil {
				_ = copyFile(thumbPath, fanartPath)
			}
		}

		if !p.cfg.FileDownload.Thumb {
			_ = os.Remove(thumbPath)
		}

		if p.moveMediaAndSubtitles(srcPath, outputDir, namingRule, failedRoot) {
			hasCNSub = true
		}

		if p.cfg.FileDownload.NFO {
			if np, err := media.WriteNFOFile(outputDir, namingRule, meta, p.cfg.NameRule.NamingMedia, hasCNSub, info.IsLeak, false); err == nil {
				nfoPath = np
				p.log("[+] NFO written: " + filepath.Base(np))
			}
		}

		if p.cfg.ExtraFanart.ExtraFanartDownload && len(meta.ExtraFanart) > 0 {
			folder := p.cfg.ExtraFanart.ExtraFanartFolder
			if folder == "" {
				folder = "extrafanart"
			}
			extraDir := filepath.Join(outputDir, folder)
			_ = os.MkdirAll(extraDir, 0o755)
			for idx, u := range meta.ExtraFanart {
				if ctx.Err() != nil {
					break
				}
				_ = p.downloadImageWithReferer(ctx, u, filepath.Join(extraDir, fmt.Sprintf("fanart%d.jpg", idx+1)), meta.Website)
			}
		}

		if p.cfg.Mark.ThumbMark && media.IsValidImage(thumbPath) {
			_, _ = media.ApplyWatermarks(thumbPath, p.cfg.Mark, hasCNSub, info.IsLeak, isUncensored, p.assetsDir)
		}
		if p.cfg.Mark.PosterMark && media.IsValidImage(posterPath) {
			_, _ = media.ApplyWatermarks(posterPath, p.cfg.Mark, hasCNSub, info.IsLeak, isUncensored, p.assetsDir)
		}
	} else {
		p.moveMediaAndSubtitles(srcPath, outputDir, namingRule, failedRoot)
	}

	metaCopy := meta
	res := model.ProcessResult{
		Filepath:  srcPath,
		Filename:  filepath.Base(srcPath),
		Number:    meta.Number,
		Status:    "success",
		Metadata:  &metaCopy,
		OutputDir: outputDir,
		NFOPath:   nfoPath,
		Part:      info.Part,
		HasCNSub:  hasCNSub,
		IsLeak:    info.IsLeak,
	}
	if _, err := os.Stat(thumbPath); err == nil {
		res.ThumbPath = thumbPath
	}
	if _, err := os.Stat(posterPath); err == nil {
		res.PosterPath = posterPath
	}
	p.itemDone(res)
	return res
}

// ProcessDirectory scans mediaPath and processes every discovered movie.
func (p *Pipeline) ProcessDirectory(mediaPath, website string) []model.ProcessResult {
	return p.ProcessDirectoryCtx(context.Background(), mediaPath, website)
}

// ProcessDirectoryCtx scans mediaPath and processes every discovered movie until completion or ctx cancellation.
func (p *Pipeline) ProcessDirectoryCtx(ctx context.Context, mediaPath, website string) []model.ProcessResult {
	if ctx == nil {
		ctx = context.Background()
	}
	p.http.SetContext(ctx)

	root := strings.TrimSpace(mediaPath)
	if root == "" {
		root = strings.TrimSpace(p.cfg.Media.MediaPath)
	}
	if root == "" {
		root, _ = os.Getwd()
	}

	movies := parser.DiscoverMovies(root, p.cfg.Media.MediaExtensions(), p.cfg.Escape.Folders)
	total := len(movies)
	p.log(fmt.Sprintf("[+] Found %d movies in %s", total, root))
	if total == 0 {
		p.progress(1, 1)
		return nil
	}

	results := make([]model.ProcessResult, 0, total)
	for idx, movie := range movies {
		if ctx.Err() != nil {
			p.log("[!] Scraping stopped by user.")
			return results
		}
		res := p.ProcessFileCtx(ctx, movie, root, website, "", "")
		if ctx.Err() != nil || res.Status == "stopped" {
			p.log("[!] Scraping stopped by user.")
			return results
		}
		results = append(results, res)
		p.progress(idx+1, total)
		if res.Status == "timeout" {
			break
		}
	}
	p.cleanupEmptyDirs(root)
	p.log("[+] Batch processing finished.")
	return results
}
