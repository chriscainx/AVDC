package webui

import (
	"encoding/xml"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// LibraryItem represents a scraped movie discovered on disk from its NFO and artwork files.
type LibraryItem struct {
	Dir           string   `json:"dir"`
	NFOPath       string   `json:"nfo_path"`
	Number        string   `json:"number"`
	Title         string   `json:"title"`
	OriginalTitle string   `json:"original_title"`
	Studio        string   `json:"studio"`
	Publisher     string   `json:"publisher"`
	Director      string   `json:"director"`
	Series        string   `json:"series"`
	Year          string   `json:"year"`
	Release       string   `json:"release"`
	Runtime       string   `json:"runtime"`
	Rating        string   `json:"rating"`
	Plot          string   `json:"plot"`
	Website       string   `json:"website"`
	Actors        []string `json:"actors"`
	Tags          []string `json:"tags"`
	PosterPath    string   `json:"poster_path"`
	FanartPath    string   `json:"fanart_path"`
	ThumbPath     string   `json:"thumb_path"`
	ExtraFanart   []string `json:"extrafanart"`
	ModTime       int64    `json:"mod_time"`
}

type nfoXML struct {
	Title         string `xml:"title"`
	OriginalTitle string `xml:"originaltitle"`
	Plot          string `xml:"plot"`
	Runtime       string `xml:"runtime"`
	Director      string `xml:"director"`
	Year          string `xml:"year"`
	Premiered     string `xml:"premiered"`
	Release       string `xml:"release"`
	Num           string `xml:"num"`
	Studio        string `xml:"studio"`
	Maker         string `xml:"maker"`
	Label         string `xml:"label"`
	Set           string `xml:"set"`
	Rating        string `xml:"rating"`
	Website       string `xml:"website"`
	Poster        string `xml:"poster"`
	Thumb         string `xml:"thumb"`
	Fanart        string `xml:"fanart"`
	Actors        []struct {
		Name string `xml:"name"`
	} `xml:"actor"`
	Tags   []string `xml:"tag"`
	Genres []string `xml:"genre"`
}

func isAllowedImageExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	default:
		return false
	}
}

func firstExistingFile(candidates ...string) string {
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func findExtraFanart(movieDir, extraFolder string) []string {
	if extraFolder == "" {
		extraFolder = "extrafanart"
	}
	dir := filepath.Join(movieDir, extraFolder)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		full := filepath.Join(dir, e.Name())
		if isAllowedImageExt(full) {
			out = append(out, full)
		}
	}
	sort.Strings(out)
	return out
}

func parseNFOItem(nfoPath, extraFolder string) (LibraryItem, bool) {
	data, err := os.ReadFile(nfoPath)
	if err != nil {
		return LibraryItem{}, false
	}
	var doc nfoXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return LibraryItem{}, false
	}

	movieDir := filepath.Dir(nfoPath)
	stem := strings.TrimSuffix(filepath.Base(nfoPath), filepath.Ext(nfoPath))
	st, _ := os.Stat(nfoPath)
	var modTime int64
	if st != nil {
		modTime = st.ModTime().Unix()
	}

	actors := make([]string, 0, len(doc.Actors))
	seenActor := make(map[string]struct{})
	for _, a := range doc.Actors {
		name := strings.TrimSpace(a.Name)
		if name != "" {
			if _, ok := seenActor[name]; !ok {
				seenActor[name] = struct{}{}
				actors = append(actors, name)
			}
		}
	}

	tags := make([]string, 0, len(doc.Tags)+len(doc.Genres))
	seenTag := make(map[string]struct{})
	for _, raw := range append(doc.Tags, doc.Genres...) {
		t := strings.TrimSpace(raw)
		if t != "" {
			if _, ok := seenTag[t]; !ok {
				seenTag[t] = struct{}{}
				tags = append(tags, t)
			}
		}
	}

	resolveRel := func(rel string) string {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			return ""
		}
		if filepath.IsAbs(rel) {
			return rel
		}
		return filepath.Join(movieDir, rel)
	}

	posterPath := firstExistingFile(
		resolveRel(doc.Poster),
		filepath.Join(movieDir, stem+"-poster.jpg"),
		filepath.Join(movieDir, stem+"-poster.png"),
		filepath.Join(movieDir, "poster.jpg"),
		filepath.Join(movieDir, "folder.jpg"),
	)
	fanartPath := firstExistingFile(
		resolveRel(doc.Fanart),
		filepath.Join(movieDir, stem+"-fanart.jpg"),
		filepath.Join(movieDir, stem+"-fanart.png"),
		filepath.Join(movieDir, "fanart.jpg"),
	)
	thumbPath := firstExistingFile(
		resolveRel(doc.Thumb),
		filepath.Join(movieDir, stem+"-thumb.jpg"),
		filepath.Join(movieDir, stem+"-thumb.png"),
		filepath.Join(movieDir, "thumb.jpg"),
	)
	if posterPath == "" {
		posterPath = thumbPath
	}
	if fanartPath == "" {
		fanartPath = thumbPath
	}

	release := strings.TrimSpace(doc.Release)
	if release == "" {
		release = strings.TrimSpace(doc.Premiered)
	}
	studio := strings.TrimSpace(doc.Studio)
	if studio == "" {
		studio = strings.TrimSpace(doc.Maker)
	}
	number := strings.TrimSpace(doc.Num)
	if number == "" {
		number = stem
	}
	title := strings.TrimSpace(doc.Title)
	if title == "" {
		title = number
	}

	extra := findExtraFanart(movieDir, extraFolder)
	if extra == nil {
		extra = []string{}
	}

	return LibraryItem{
		Dir:           movieDir,
		NFOPath:       nfoPath,
		Number:        number,
		Title:         title,
		OriginalTitle: strings.TrimSpace(doc.OriginalTitle),
		Studio:        studio,
		Publisher:     strings.TrimSpace(doc.Label),
		Director:      strings.TrimSpace(doc.Director),
		Series:        strings.TrimSpace(doc.Set),
		Year:          strings.TrimSpace(doc.Year),
		Release:       release,
		Runtime:       strings.TrimSpace(doc.Runtime),
		Rating:        strings.TrimSpace(doc.Rating),
		Plot:          strings.TrimSpace(doc.Plot),
		Website:       strings.TrimSpace(doc.Website),
		Actors:        actors,
		Tags:          tags,
		PosterPath:    posterPath,
		FanartPath:    fanartPath,
		ThumbPath:     thumbPath,
		ExtraFanart:   extra,
		ModTime:       modTime,
	}, true
}

// ScanLibrary recursively discovers scraped movies (NFO + artwork + extrafanart) under root.
func ScanLibrary(root, extraFolder string) ([]LibraryItem, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return []LibraryItem{}, nil
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return []LibraryItem{}, nil
	}

	items := make([]LibraryItem, 0)
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") || strings.EqualFold(name, "extrafanart") || (extraFolder != "" && strings.EqualFold(name, extraFolder)) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(d.Name()), ".nfo") {
			if item, ok := parseNFOItem(path, extraFolder); ok {
				items = append(items, item)
			}
		}
		return nil
	})

	sort.Slice(items, func(i, j int) bool {
		if items[i].ModTime != items[j].ModTime {
			return items[i].ModTime > items[j].ModTime
		}
		return items[i].Number < items[j].Number
	})
	return items, nil
}
