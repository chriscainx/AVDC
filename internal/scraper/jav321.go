package scraper

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
)

type Jav321 struct {
	http    *httpclient.Client
	domains config.DomainsConfig
}

func NewJav321(http *httpclient.Client, domains config.DomainsConfig) *Jav321 {
	return &Jav321{http: http, domains: domains}
}

func (s *Jav321) Name() string { return "jav321" }

func (s *Jav321) Scrape(number string, opts Options) model.MovieMetadata {
	base := strings.TrimRight(s.domains.Jav321, "/")
	var rawHTML string
	var detailURL string
	var err error

	if opts.AppointURL != "" {
		detailURL = opts.AppointURL
		rawHTML, err = s.http.GetText(opts.AppointURL, nil)
	} else {
		detailURL = base + "/search"
		form := url.Values{"sn": {number}}
		rawHTML, err = s.http.PostFormText(detailURL, form, nil)
	}
	if err != nil {
		m, _ := timeoutMeta(s.Name(), err)
		return m
	}
	doc, err := parseDoc(rawHTML)
	if err != nil {
		return model.MovieMetadata{Source: s.Name()}
	}

	title := cleanText(doc.Find("div.panel-heading h3").First().Text())
	if title == "" {
		return model.MovieMetadata{Source: s.Name()}
	}

	doc.Find("a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if strings.Contains(a.Text(), "简体中文") {
			if href, ok := a.Attr("href"); ok && href != "" {
				detailURL = ensureAbsURL(base, href)
				return false
			}
		}
		return true
	})

	parsedNum := strings.ToUpper(number)
	var release, runtime, studio, series string
	var actors, tags []string

	doc.Find("b").Each(func(_ int, b *goquery.Selection) {
		label := cleanText(b.Text())
		nextText := ""
		if len(b.Nodes) > 0 && b.Nodes[0].NextSibling != nil {
			nextText = strings.TrimSpace(strings.TrimLeft(b.Nodes[0].NextSibling.Data, ": "))
		}
		switch {
		case strings.Contains(label, "品番"):
			if nextText != "" {
				parsedNum = strings.ToUpper(nextText)
			}
		case strings.Contains(label, "配信開始日"):
			release = nextText
		case strings.Contains(label, "収録時間"):
			runtime = digitsOnly(nextText)
		case strings.Contains(label, "メーカー"):
			studio = cleanText(b.NextFiltered("a").First().Text())
		case strings.Contains(label, "シリーズ"):
			series = cleanText(b.NextFiltered("a").First().Text())
		case strings.Contains(label, "出演者"):
			for n := b.Next(); n.Length() > 0 && goquery.NodeName(n) != "br" && goquery.NodeName(n) != "b"; n = n.Next() {
				if goquery.NodeName(n) == "a" {
					if name := cleanText(n.Text()); name != "" {
						actors = append(actors, name)
					}
				}
			}
		case strings.Contains(label, "ジャンル"):
			for n := b.Next(); n.Length() > 0 && goquery.NodeName(n) != "br" && goquery.NodeName(n) != "b"; n = n.Next() {
				if goquery.NodeName(n) == "a" {
					if t := cleanText(n.Text()); t != "" {
						tags = append(tags, t)
					}
				}
			}
		}
	})

	coverSrc, _ := doc.Find("div.col-md-3 img.img-responsive").First().Attr("src")
	if coverSrc == "" {
		coverSrc, _ = doc.Find("#vjs_sample_player").First().Attr("poster")
	}
	cover := ensureAbsURL(base, coverSrc)

	coverSmallSrc, _ := doc.Find("div.panel-body div.col-md-3 > img").First().Attr("src")
	coverSmall := ensureAbsURL(base, coverSmallSrc)

	outline := cleanText(doc.Find("div.panel-body > div.row").Eq(2).Find("div").First().Text())

	var extrafanart []string
	doc.Find("div.col-md-3 a img.img-responsive").Each(func(_ int, img *goquery.Selection) {
		if src, ok := img.Attr("src"); ok && strings.TrimSpace(src) != "" {
			extrafanart = append(extrafanart, ensureAbsURL(base, src))
		}
	})

	imagecut := 1
	if opts.IsUncensored {
		imagecut = 3
	}

	return model.MovieMetadata{
		Number:       parsedNum,
		Title:        title,
		Studio:       studio,
		Year:         extractYear(release),
		Release:      release,
		Runtime:      runtime,
		Series:       series,
		Outline:      outline,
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
