package scraper

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
)

var reScore = regexp.MustCompile(`([0-9]+(?:\.[0-9]+)?)`)

type JavDB struct {
	http    *httpclient.Client
	domains config.DomainsConfig
}

func NewJavDB(http *httpclient.Client, domains config.DomainsConfig) *JavDB {
	return &JavDB{http: http, domains: domains}
}

func (s *JavDB) Name() string { return "javdb" }

func (s *JavDB) findDetailURL(base, number string) (string, string, error) {
	searchURL := base + "/search?q=" + url.QueryEscape(number) + "&f=all"
	rawHTML, err := s.http.GetText(searchURL, nil)
	if err != nil {
		return "", "", err
	}
	doc, err := parseDoc(strings.ReplaceAll(rawHTML, "\u00a0", " "))
	if err != nil {
		return "", "", err
	}

	items := doc.Find("div.movie-list a.box")
	if items.Length() == 0 {
		items = doc.Find("#videos a.box")
	}

	target := strings.ToUpper(number)
	var matchedHref, matchedThumb string
	items.EachWithBreak(func(_ int, item *goquery.Selection) bool {
		uid := cleanText(item.Find("div.video-title strong").First().Text())
		if uid == "" {
			uid = cleanText(item.Find("div.uid").First().Text())
		}
		href, _ := item.Attr("href")
		u := strings.ToUpper(uid)
		if u == target || strings.Contains(u, target) {
			thumb, ok := item.Find("img").First().Attr("data-src")
			if !ok || thumb == "" {
				thumb, _ = item.Find("img").First().Attr("src")
			}
			matchedHref = ensureAbsURL(base, href)
			matchedThumb = ensureAbsURL(base, thumb)
			return false
		}
		return true
	})
	if matchedHref != "" {
		return matchedHref, matchedThumb, nil
	}
	if items.Length() > 0 {
		first := items.First()
		href, _ := first.Attr("href")
		thumb, ok := first.Find("img").First().Attr("data-src")
		if !ok || thumb == "" {
			thumb, _ = first.Find("img").First().Attr("src")
		}
		return ensureAbsURL(base, href), ensureAbsURL(base, thumb), nil
	}
	return "", "", nil
}

func (s *JavDB) Scrape(number string, opts Options) model.MovieMetadata {
	base := strings.TrimRight(s.domains.JavDB, "/")
	detailURL := opts.AppointURL
	coverSmall := ""
	if detailURL == "" {
		var err error
		detailURL, coverSmall, err = s.findDetailURL(base, number)
		if err != nil {
			m, _ := timeoutMeta(s.Name(), err)
			return m
		}
	}
	if detailURL == "" {
		return model.MovieMetadata{Source: s.Name()}
	}

	sep := "?"
	if strings.Contains(detailURL, "?") {
		sep = "&"
	}
	rawHTML, err := s.http.GetText(detailURL+sep+"locale=zh", nil)
	if err != nil {
		m, _ := timeoutMeta(s.Name(), err)
		return m
	}
	doc, err := parseDoc(strings.ReplaceAll(rawHTML, "\u00a0", " "))
	if err != nil {
		return model.MovieMetadata{Source: s.Name()}
	}

	title := cleanText(doc.Find("h2.title strong.current-title").First().Text())
	if title == "" {
		title = cleanText(doc.Find("h2.title strong").First().Text())
	}

	parsedNum := number
	var release, runtime, studio, publisher, director, series string
	var actors, tags []string

	doc.Find("div.panel-block").Each(func(_ int, blk *goquery.Selection) {
		label := cleanText(blk.Find("strong").First().Text())
		valSpan := blk.Find("span.value").First()
		if valSpan.Length() == 0 {
			valSpan = blk.Find("span").First()
		}
		switch {
		case strings.Contains(label, "番號") || strings.Contains(label, "ID:"):
			if v := cleanText(valSpan.Text()); v != "" {
				parsedNum = v
			}
		case strings.Contains(label, "日期") || strings.Contains(label, "Released Date"):
			release = cleanText(valSpan.Text())
		case strings.Contains(label, "時長") || strings.Contains(label, "Duration"):
			runtime = digitsOnly(valSpan.Text())
		case strings.Contains(label, "片商") || strings.Contains(label, "Maker"):
			studio = cleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "發行") || strings.Contains(label, "Publisher"):
			publisher = cleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "導演") || strings.Contains(label, "Director"):
			director = cleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "系列") || strings.Contains(label, "Series"):
			series = cleanText(valSpan.Find("a").First().Text())
		case strings.Contains(label, "演員") || strings.Contains(label, "Actor"):
			valSpan.Find("a").Each(func(_ int, a *goquery.Selection) {
				if name := cleanText(a.Text()); name != "" {
					actors = append(actors, name)
				}
			})
		case strings.Contains(label, "類別") || strings.Contains(label, "Tags"):
			valSpan.Find("a").Each(func(_ int, a *goquery.Selection) {
				if t := cleanText(a.Text()); t != "" {
					tags = append(tags, t)
				}
			})
		}
	})

	if parsedNum != "" && strings.HasPrefix(title, parsedNum) {
		title = strings.TrimSpace(title[len(parsedNum):])
	}

	coverSrc, _ := doc.Find("img.video-cover").First().Attr("src")
	cover := ensureAbsURL(base, coverSrc)

	var extrafanart []string
	doc.Find("div.preview-images a").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			extrafanart = append(extrafanart, ensureAbsURL(base, href))
		}
	})

	score := reScore.FindString(cleanText(doc.Find("span.score-label").First().Text()))

	imagecut := 1
	if opts.IsUncensored || opts.IsWestern || strings.Contains(strings.ToUpper(parsedNum), "FC2") {
		imagecut = 3
	}

	return model.MovieMetadata{
		Number:       parsedNum,
		Title:        title,
		Studio:       studio,
		Publisher:    publisher,
		Year:         extractYear(release),
		Release:      release,
		Runtime:      runtime,
		Director:     director,
		Series:       series,
		Score:        score,
		Actors:       actors,
		ActorPhoto:   makeActorMap(actors),
		Tags:         tags,
		Cover:        cover,
		CoverSmall:   coverSmall,
		ExtraFanart:  extrafanart,
		ImageCut:     imagecut,
		Website:      detailURL,
		Source:       s.Name(),
		IsUncensored: opts.IsUncensored,
	}
}
