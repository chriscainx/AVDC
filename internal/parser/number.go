package parser

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/model"
)

var (
	rePart            = regexp.MustCompile(`-(?:CD|cd)\d+`)
	reDateSuffix      = regexp.MustCompile(`-\d{4}-\d{1,2}-\d{1,2}`)
	reDatePrefix      = regexp.MustCompile(`\d{4}-\d{1,2}-\d{1,2}-`)
	reWestern         = regexp.MustCompile(`[a-zA-Z]+\.\d{2}\.\d{2}\.\d{2}`)
	reXXXAV           = regexp.MustCompile(`(?i)XXX-AV-\d{4,}`)
	reFC2             = regexp.MustCompile(`(?i)FC2-(?:PPV-)?(\d{5,})`)
	reFC2PPV          = regexp.MustCompile(`(?i)PPV[-_]?`)
	reAmateurNum      = regexp.MustCompile(`\d+[a-zA-Z]+-\d+`)
	reStdNum          = regexp.MustCompile(`[a-zA-Z]+-\d+`)
	reAlphaSub        = regexp.MustCompile(`[a-zA-Z]+-[a-zA-Z]\d+`)
	reNumAlpha        = regexp.MustCompile(`\d+-[a-zA-Z]+`)
	reNumDashNum      = regexp.MustCompile(`\d+-\d+`)
	reNumUnderNum     = regexp.MustCompile(`\d+_\d+`)
	reUncensoredStart = regexp.MustCompile(`(?i)^\d{4,}|^n\d{4}`)
	reDMMCID          = regexp.MustCompile(`^[a-zA-Z]{2,}00\d{3,}$`)
	reCNSub           = regexp.MustCompile(`-[cC]\.`)
	reCNSubBeforeExt  = regexp.MustCompile(`-[cC](\.[^.]+)$`)
	reDigits          = regexp.MustCompile(`\d+`)
	reLetters         = regexp.MustCompile(`[a-zA-Z]+`)
	reCommaSplit      = regexp.MustCompile(`[,，]`)
)

// EscapePath removes escaped literal sequences configured in [escape].literals.
func EscapePath(path string, escapeLiterals string) string {
	res := path
	for _, r := range escapeLiterals {
		res = strings.ReplaceAll(res, `\`+string(r), "")
	}
	return res
}

// IsUncensored determines whether a movie number corresponds to an uncensored release.
func IsUncensored(number, uncensoredPrefix string) bool {
	upper := strings.ToUpper(number)
	if reUncensoredStart.MatchString(number) || strings.Contains(upper, "HEYZO") {
		return true
	}
	if uncensoredPrefix == "" {
		uncensoredPrefix = "S2M|BT|LAF|SMD"
	}
	for _, pre := range strings.Split(uncensoredPrefix, "|") {
		p := strings.ToUpper(strings.TrimSpace(pre))
		if p != "" && strings.Contains(upper, p) {
			return true
		}
	}
	return false
}

// IsDMMCID returns true if number looks like a raw FANZA/DMM CID (e.g. ssni00321).
func IsDMMCID(number string) bool {
	return reDMMCID.MatchString(number)
}

// IsWesternNumber returns true if number looks like a Western release (e.g. sexart.15.06.14).
func IsWesternNumber(number string) bool {
	return reWestern.MatchString(number)
}

// ExtractPart extracts a multi-disc suffix such as -CD1 or -cd2.
func ExtractPart(path string) string {
	return rePart.FindString(filepath.Base(path))
}

// ExtractNumber extracts the canonical movie number from a media filepath.
func ExtractNumber(path string, escapeString string) string {
	name := filepath.Base(path)
	// Strip trailing -C / -c subtitle marker before extension
	cleanedName := reCNSubBeforeExt.ReplaceAllString(name, "$1")
	ext := filepath.Ext(cleanedName)
	stem := strings.TrimSuffix(cleanedName, ext)

	if escapeString != "" {
		for _, tok := range reCommaSplit.Split(escapeString, -1) {
			tok = strings.TrimSpace(tok)
			if tok != "" {
				stem = strings.ReplaceAll(stem, tok, "")
			}
		}
	}

	if part := rePart.FindString(stem); part != "" {
		stem = strings.ReplaceAll(stem, part, "")
	}

	stem = reDateSuffix.ReplaceAllString(stem, "")
	stem = reDatePrefix.ReplaceAllString(stem, "")
	stem = strings.Trim(stem, " .-_")

	if m := reWestern.FindString(stem); m != "" {
		return m
	}
	if m := reXXXAV.FindString(stem); m != "" {
		return strings.ToUpper(m)
	}

	if strings.Contains(stem, "-") || strings.Contains(stem, "_") {
		if strings.Contains(strings.ToUpper(stem), "FC2") {
			norm := strings.ToUpper(stem)
			norm = reFC2PPV.ReplaceAllString(norm, "")
			norm = strings.ReplaceAll(norm, "_", "-")
			for strings.Contains(norm, "--") {
				norm = strings.ReplaceAll(norm, "--", "-")
			}
			if sub := reFC2.FindStringSubmatch(norm); len(sub) == 2 {
				return "FC2-" + sub[1]
			}
		}
		if m := reAmateurNum.FindString(stem); m != "" {
			return strings.ToUpper(m)
		}
		if m := reStdNum.FindString(stem); m != "" {
			return strings.ToUpper(m)
		}
		if m := reAlphaSub.FindString(stem); m != "" {
			return strings.ToUpper(m)
		}
		if m := reNumAlpha.FindString(stem); m != "" {
			return strings.ToUpper(m)
		}
		if m := reNumDashNum.FindString(stem); m != "" {
			return m
		}
		if m := reNumUnderNum.FindString(stem); m != "" {
			return m
		}
		return stem
	}

	// Numbers without hyphen (e.g. MIDE139 -> MIDE-139, keep DMM CID ssni00644)
	digits := reDigits.FindAllString(stem, -1)
	chars := reLetters.FindAllString(stem, -1)
	if len(digits) > 0 && len(chars) > 0 && len(digits[0]) <= 4 && len(chars[0]) > 1 {
		return strings.ToUpper(chars[0]) + "-" + digits[0]
	}
	return stem
}

// ParseMediaFile parses number and feature flags from a media file path.
func ParseMediaFile(path string, cfg *config.AppConfig) model.MediaFileInfo {
	name := filepath.Base(path)
	number := ExtractNumber(path, cfg.Escape.String)
	part := ExtractPart(path)
	hasCNSub := reCNSub.MatchString(name) || strings.Contains(path, "中文") || strings.Contains(path, "字幕")
	isLeak := strings.Contains(name, "流出")
	uncensored := IsUncensored(number, cfg.Uncensored.UncensoredPrefix)
	return model.MediaFileInfo{
		Filepath:     path,
		Filename:     name,
		Number:       number,
		Part:         part,
		HasCNSub:     hasCNSub,
		IsLeak:       isLeak,
		IsUncensored: uncensored,
	}
}

// DiscoverMovies recursively finds media files while pruning hidden and excluded folders.
func DiscoverMovies(mediaPath string, mediaExts map[string]struct{}, escapeFolders string) []string {
	excluded := make(map[string]struct{})
	for _, tok := range reCommaSplit.Split(escapeFolders, -1) {
		if s := strings.TrimSpace(tok); s != "" {
			excluded[s] = struct{}{}
		}
	}

	var results []string
	_ = filepath.WalkDir(mediaPath, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != mediaPath {
				if strings.HasPrefix(name, ".") {
					return filepath.SkipDir
				}
				if _, skip := excluded[name]; skip {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if strings.HasPrefix(name, ".") {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(name))
		if _, ok := mediaExts[ext]; ok {
			results = append(results, p)
		}
		return nil
	})

	sort.Strings(results)
	return results
}
