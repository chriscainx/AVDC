package model

import (
	"regexp"
	"strings"
)

var invalidFSChars = regexp.MustCompile(`[\\/:*?"<>|]`)

// SanitizeFilename strips characters that are invalid in Windows/POSIX filenames.
func SanitizeFilename(value string) string {
	return strings.TrimSpace(invalidFSChars.ReplaceAllString(value, ""))
}

// MovieMetadata holds normalized scraped metadata for a single title.
type MovieMetadata struct {
	Number       string            `json:"number"`
	Title        string            `json:"title"`
	Studio       string            `json:"studio"`
	Publisher    string            `json:"publisher"`
	Year         string            `json:"year"`
	Release      string            `json:"release"`
	Runtime      string            `json:"runtime"`
	Director     string            `json:"director"`
	Series       string            `json:"series"`
	Outline      string            `json:"outline"`
	Score        string            `json:"score"`
	Actors       []string          `json:"actors"`
	ActorPhoto   map[string]string `json:"actor_photo"`
	Tags         []string          `json:"tags"`
	Cover        string            `json:"cover"`
	CoverSmall   string            `json:"cover_small"`
	ExtraFanart  []string          `json:"extrafanart"`
	ImageCut     int               `json:"imagecut"`
	Website      string            `json:"website"`
	Source       string            `json:"source"`
	IsUncensored bool              `json:"is_uncensored"`
}

// IsValid returns true when essential metadata fields (title and number) were scraped.
func (m MovieMetadata) IsValid() bool {
	return strings.TrimSpace(m.Title) != "" && strings.TrimSpace(m.Number) != ""
}

// PrimaryActor returns the first actor name or "Unknown".
func (m MovieMetadata) PrimaryActor() string {
	for _, a := range m.Actors {
		if s := strings.TrimSpace(a); s != "" {
			return s
		}
	}
	return "Unknown"
}

// RenderTemplate substitutes AVDC naming rule tokens (actor, number, title, release, etc.).
func (m MovieMetadata) RenderTemplate(tpl string) string {
	actor := SanitizeFilename(m.PrimaryActor())
	if actor == "" {
		actor = "Unknown"
	}
	number := SanitizeFilename(m.Number)
	title := SanitizeFilename(m.Title)
	if len([]rune(title)) > 80 {
		title = string([]rune(title)[:80])
	}
	release := SanitizeFilename(m.Release)
	year := SanitizeFilename(m.Year)
	studio := SanitizeFilename(m.Studio)
	if studio == "" {
		studio = "Unknown"
	}
	publisher := SanitizeFilename(m.Publisher)
	if publisher == "" {
		publisher = studio
	}
	director := SanitizeFilename(m.Director)
	if director == "" {
		director = "Unknown"
	}
	series := SanitizeFilename(m.Series)
	if series == "" {
		series = "Unknown"
	}

	replacer := strings.NewReplacer(
		"actor", actor,
		"number", number,
		"title", title,
		"release", release,
		"year", year,
		"studio", studio,
		"publisher", publisher,
		"director", director,
		"series", series,
	)
	out := replacer.Replace(tpl)
	// Clean dangling dashes if optional fields like release were empty
	parts := strings.Split(out, "/")
	for i, seg := range parts {
		seg = strings.TrimSpace(seg)
		seg = strings.Trim(seg, "- ")
		for strings.Contains(seg, "--") {
			seg = strings.ReplaceAll(seg, "--", "-")
		}
		if seg == "" {
			seg = "Unknown"
		}
		parts[i] = seg
	}
	return strings.Join(parts, "/")
}

// MediaFileInfo represents parsed attributes of a discovered local video file.
type MediaFileInfo struct {
	Filepath     string `json:"filepath"`
	Filename     string `json:"filename"`
	Number       string `json:"number"`
	Part         string `json:"part"`
	HasCNSub     bool   `json:"has_cn_sub"`
	IsLeak       bool   `json:"is_leak"`
	IsUncensored bool   `json:"is_uncensored"`
}

// ProcessResult captures the outcome of scraping and organizing a single video file.
type ProcessResult struct {
	Filepath   string         `json:"filepath"`
	Filename   string         `json:"filename"`
	Number     string         `json:"number"`
	Status     string         `json:"status"` // "success", "not_found", "timeout", "error"
	Message    string         `json:"message"`
	Metadata   *MovieMetadata `json:"metadata,omitempty"`
	OutputDir  string         `json:"output_dir,omitempty"`
	ThumbPath  string         `json:"thumb_path,omitempty"`
	PosterPath string         `json:"poster_path,omitempty"`
	NFOPath    string         `json:"nfo_path,omitempty"`
	Part       string         `json:"part,omitempty"`
	HasCNSub   bool           `json:"has_cn_sub"`
	IsLeak     bool           `json:"is_leak"`
}
