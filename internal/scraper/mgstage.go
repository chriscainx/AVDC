package scraper

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
)

type MGStage struct {
	http    *httpclient.Client
	domains config.DomainsConfig
}

func NewMGStage(http *httpclient.Client, domains config.DomainsConfig) *MGStage {
	return &MGStage{http: http, domains: domains}
}

func (s *MGStage) Name() string { return "mgstage" }

func (s *MGStage) Scrape(number string, opts Options) model.MovieMetadata {
	base := strings.TrimRight(s.domains.MGStage, "/")
	detailURL := opts.AppointURL
	if detailURL == "" {
		detailURL = base + "/product/product_detail/" + strings.ToUpper(number) + "/"
	}

	rawHTML, err := s.http.GetText(detailURL, map[string]string{"adc": "1"})
	if err != nil {
		m, _ := timeoutMeta(s.Name(), err)
		return m
	}
	doc, err := parseDoc(rawHTML)
	if err != nil {
		return model.MovieMetadata{Source: s.Name()}
	}

	title := cleanText(doc.Find("#center_column > div").First().Find("h1").First().Text())
	if title == "" {
		title = cleanText(doc.Find("h1").First().Text())
	}
	if title == "" {
		return model.MovieMetadata{Source: s.Name()}
	}

	parsedNum := strings.ToUpper(number)
	var release, runtime, studio, publisher, series string
	var actors, tags []string

	doc.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		th := cleanText(tr.Find("th").First().Text())
		td := tr.Find("td").First()
		if th == "" || td.Length() == 0 {
			return
		}
		switch {
		case strings.Contains(th, "品番"):
			if v := cleanText(td.Text()); v != "" {
				parsedNum = v
			}
		case strings.Contains(th, "配信開始日"):
			release = strings.ReplaceAll(cleanText(td.Text()), "/", "-")
		case strings.Contains(th, "収録時間"):
			runtime = digitsOnly(td.Text())
		case strings.Contains(th, "メーカー"):
			studio = cleanText(td.Find("a").First().Text())
			if studio == "" {
				studio = cleanText(td.Text())
			}
		case strings.Contains(th, "レーベル"):
			publisher = cleanText(td.Find("a").First().Text())
			if publisher == "" {
				publisher = cleanText(td.Text())
			}
		case strings.Contains(th, "シリーズ"):
			series = cleanText(td.Find("a").First().Text())
			if series == "" {
				series = cleanText(td.Text())
			}
		case strings.Contains(th, "出演"):
			td.Find("a").Each(func(_ int, a *goquery.Selection) {
				if name := cleanText(a.Text()); name != "" {
					actors = append(actors, name)
				}
			})
		case strings.Contains(th, "ジャンル"):
			td.Find("a").Each(func(_ int, a *goquery.Selection) {
				if t := cleanText(a.Text()); t != "" {
					tags = append(tags, t)
				}
			})
		}
	})

	coverHref, _ := doc.Find("a#EnlargeImage").First().Attr("href")
	if coverHref == "" {
		coverHref, _ = doc.Find("#center_column h2 img").First().Attr("src")
	}
	cover := ensureAbsURL(base, coverHref)
	outline := cleanText(doc.Find("#introduction dd p").First().Text())

	var extrafanart []string
	doc.Find("dl#sample-photo a.sample_image").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			extrafanart = append(extrafanart, ensureAbsURL(base, href))
		}
	})

	return model.MovieMetadata{
		Number:       parsedNum,
		Title:        title,
		Studio:       studio,
		Publisher:    publisher,
		Year:         extractYear(release),
		Release:      release,
		Runtime:      runtime,
		Series:       series,
		Outline:      outline,
		Actors:       actors,
		ActorPhoto:   makeActorMap(actors),
		Tags:         tags,
		Cover:        cover,
		ExtraFanart:  extrafanart,
		ImageCut:     1,
		Website:      detailURL,
		Source:       s.Name(),
		IsUncensored: opts.IsUncensored,
	}
}
