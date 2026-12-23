package media

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/chriscainx/AVDC/internal/model"
)

type nfoActor struct {
	Name  string `xml:"name"`
	Thumb string `xml:"thumb,omitempty"`
}

type nfoMovie struct {
	XMLName   xml.Name   `xml:"movie"`
	Title     string     `xml:"title,omitempty"`
	Set       string     `xml:"set"`
	Rating    string     `xml:"rating,omitempty"`
	Studio    string     `xml:"studio,omitempty"`
	Year      string     `xml:"year,omitempty"`
	Outline   string     `xml:"outline,omitempty"`
	Plot      string     `xml:"plot,omitempty"`
	Runtime   string     `xml:"runtime,omitempty"`
	Director  string     `xml:"director,omitempty"`
	Poster    string     `xml:"poster,omitempty"`
	Thumb     string     `xml:"thumb,omitempty"`
	Fanart    string     `xml:"fanart,omitempty"`
	Actors    []nfoActor `xml:"actor"`
	Makers    []string   `xml:"maker,omitempty"`
	Label     string     `xml:"label"`
	Tags      []string   `xml:"tag,omitempty"`
	Genres    []string   `xml:"genre,omitempty"`
	Num       string     `xml:"num,omitempty"`
	Premiered string     `xml:"premiered,omitempty"`
	Release   string     `xml:"release,omitempty"`
	Cover     string     `xml:"cover,omitempty"`
	Website   string     `xml:"website,omitempty"`
}

func cleanField(s string) string {
	s = strings.TrimSpace(s)
	if strings.EqualFold(s, "unknown") {
		return ""
	}
	return s
}

// BuildNFOXML serializes MovieMetadata into a properly escaped UTF-8 Kodi/Emby/Jellyfin NFO XML string.
func BuildNFOXML(meta model.MovieMetadata, nameFile, namingMediaTemplate string, hasCNSub, isLeak bool) (string, error) {
	doc := nfoMovie{
		Title:    cleanField(meta.RenderTemplate(namingMediaTemplate)),
		Studio:   cleanField(meta.Studio),
		Year:     cleanField(meta.Year),
		Runtime:  cleanField(strings.ReplaceAll(meta.Runtime, " ", "")),
		Director: cleanField(meta.Director),
		Poster:   nameFile + "-poster.jpg",
		Thumb:    nameFile + "-thumb.jpg",
		Fanart:   nameFile + "-fanart.jpg",
		Num:      cleanField(meta.Number),
		Cover:    cleanField(meta.Cover),
		Website:  cleanField(meta.Website),
	}

	if s := cleanField(meta.Score); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && f != 0 {
			doc.Rating = s
		}
	}
	if o := cleanField(meta.Outline); o != "" {
		doc.Outline = o
		doc.Plot = o
	}
	if rel := cleanField(meta.Release); rel != "" {
		doc.Premiered = rel
		doc.Release = rel
	}

	// Actors (preserve order from meta.Actors, then any extra keys from ActorPhoto sorted)
	seenActor := make(map[string]struct{})
	addActor := func(name, thumb string) {
		n := cleanField(name)
		if n == "" {
			return
		}
		if _, ok := seenActor[n]; ok {
			return
		}
		seenActor[n] = struct{}{}
		doc.Actors = append(doc.Actors, nfoActor{Name: n, Thumb: strings.TrimSpace(thumb)})
	}
	for _, a := range meta.Actors {
		thumb := ""
		if meta.ActorPhoto != nil {
			thumb = meta.ActorPhoto[a]
		}
		addActor(a, thumb)
	}
	if len(meta.ActorPhoto) > 0 {
		keys := make([]string, 0, len(meta.ActorPhoto))
		for k := range meta.ActorPhoto {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			addActor(k, meta.ActorPhoto[k])
		}
	}

	if st := cleanField(meta.Studio); st != "" {
		doc.Makers = append(doc.Makers, st)
	}
	if pub := cleanField(meta.Publisher); pub != "" && pub != cleanField(meta.Studio) {
		doc.Makers = append(doc.Makers, pub)
	}

	var derived []string
	for _, t := range meta.Tags {
		if c := cleanField(t); c != "" {
			derived = append(derived, c)
		}
	}
	if meta.ImageCut == 3 || meta.IsUncensored {
		derived = append(derived, "無碼")
	}
	if isLeak {
		derived = append(derived, "流出")
	}
	if hasCNSub {
		derived = append(derived, "中文字幕")
	}
	if s := cleanField(meta.Series); s != "" {
		derived = append(derived, "系列:"+s)
	}
	if s := cleanField(meta.Studio); s != "" {
		derived = append(derived, "製作:"+s)
	}
	if s := cleanField(meta.Publisher); s != "" {
		derived = append(derived, "發行:"+s)
	}

	seenTag := make(map[string]struct{})
	for _, t := range derived {
		if _, ok := seenTag[t]; !ok {
			seenTag[t] = struct{}{}
			doc.Tags = append(doc.Tags, t)
			doc.Genres = append(doc.Genres, t)
		}
	}

	out, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(out) + "\n", nil
}

// WriteNFOFile writes `<nameFile>.nfo` into outputDir.
func WriteNFOFile(outputDir, nameFile string, meta model.MovieMetadata, namingMediaTemplate string, hasCNSub, isLeak, overwrite bool) (string, error) {
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return "", err
	}
	nfoPath := filepath.Join(outputDir, nameFile+".nfo")
	if !overwrite {
		if _, err := os.Stat(nfoPath); err == nil {
			return nfoPath, nil
		}
	}
	content, err := BuildNFOXML(meta, nameFile, namingMediaTemplate, hasCNSub, isLeak)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(nfoPath, []byte(content), 0o644); err != nil {
		return "", err
	}
	return nfoPath, nil
}
