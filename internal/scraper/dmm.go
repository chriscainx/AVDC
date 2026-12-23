package scraper

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
)

var dmmDetailPaths = []string{
	"/digital/videoa/-/detail/=/cid=%s/",
	"/mono/dvd/-/detail/=/cid=%s/",
	"/digital/anime/-/detail/=/cid=%s/",
	"/mono/anime/-/detail/=/cid=%s/",
	"/digital/videoc/-/detail/=/cid=%s/",
	"/digital/nikkatsu/-/detail/=/cid=%s/",
	"/rental/-/detail/=/cid=%s/",
}

type DMM struct {
	http    *httpclient.Client
	domains config.DomainsConfig
}

func NewDMM(http *httpclient.Client, domains config.DomainsConfig) *DMM {
	return &DMM{http: http, domains: domains}
}

func (s *DMM) Name() string { return "dmm" }

func (s *DMM) fetchDetail(base, cid, appointURL string) (string, string, error) {
	cookies := map[string]string{"age_check_done": "1"}
	if appointURL != "" {
		raw, err := s.http.GetText(appointURL, cookies)
		return appointURL, raw, err
	}
	for _, tpl := range dmmDetailPaths {
		u := base + strings.ReplaceAll(tpl, "%s", strings.ToLower(cid))
		raw, err := s.http.GetText(u, cookies)
		if err != nil {
			continue
		}
		if strings.Contains(raw, "title") && !strings.Contains(raw, "404 Not Found") {
			doc, err := parseDoc(raw)
			if err == nil && cleanText(doc.Find(`[id^="title"]`).First().Text()) != "" {
				return u, raw, nil
			}
		}
	}
	return "", "", nil
}

func (s *DMM) Scrape(number string, opts Options) model.MovieMetadata {
	base := strings.TrimRight(s.domains.DMM, "/")
	cid := strings.ToLower(strings.ReplaceAll(number, "-", ""))
	detailURL, rawHTML, err := s.fetchDetail(base, cid, opts.AppointURL)
	if err != nil {
		m, _ := timeoutMeta(s.Name(), err)
		return m
	}
	if rawHTML == "" {
		return model.MovieMetadata{Source: s.Name()}
	}
	doc, err := parseDoc(rawHTML)
	if err != nil {
		return model.MovieMetadata{Source: s.Name()}
	}

	title := cleanText(doc.Find(`[id^="title"]`).First().Text())
	parsedNum := number
	var release, runtime, studio, publisher, director, series string
	var tags []string

	doc.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 2 {
			return
		}
		label := cleanText(tds.Eq(0).Text())
		valCell := tds.Eq(1)
		switch {
		case strings.Contains(label, "品番"):
			if v := cleanText(valCell.Text()); v != "" {
				parsedNum = v
			}
		case strings.Contains(label, "配信開始日") || strings.Contains(label, "発売日") || strings.Contains(label, "貸出開始日"):
			if release == "" {
				release = strings.ReplaceAll(cleanText(valCell.Text()), "/", "-")
			}
		case strings.Contains(label, "収録時間"):
			runtime = digitsOnly(valCell.Text())
		case strings.Contains(label, "メーカー"):
			studio = cleanText(valCell.Find("a").First().Text())
			if studio == "" {
				studio = cleanText(valCell.Text())
			}
		case strings.Contains(label, "レーベル"):
			publisher = cleanText(valCell.Find("a").First().Text())
			if publisher == "" {
				publisher = cleanText(valCell.Text())
			}
		case strings.Contains(label, "監督"):
			director = cleanText(valCell.Find("a").First().Text())
			if director == "" {
				director = cleanText(valCell.Text())
			}
		case strings.Contains(label, "シリーズ"):
			series = cleanText(valCell.Find("a").First().Text())
			if series == "" {
				series = cleanText(valCell.Text())
			}
		case strings.Contains(label, "ジャンル"):
			valCell.Find("a").Each(func(_ int, a *goquery.Selection) {
				if t := cleanText(a.Text()); t != "" {
					tags = append(tags, t)
				}
			})
		}
	})

	var actors []string
	doc.Find("#performer a").Each(func(_ int, a *goquery.Selection) {
		if name := cleanText(a.Text()); name != "" {
			actors = append(actors, name)
		}
	})

	coverHref, _ := doc.Find("#" + cid).First().Attr("href")
	if coverHref == "" {
		coverHref, _ = doc.Find("#sample-video a").First().Attr("href")
	}
	cover := ensureAbsURL(base, coverHref)

	outline := cleanText(doc.Find("div.mg-b20.lh4 p").First().Text())
	if outline == "" {
		outline = cleanText(doc.Find("div.mg-b20.lh4").First().Text())
	}
	score := cleanText(doc.Find("p.d-review__average strong").First().Text())

	var extrafanart []string
	doc.Find("#sample-image-block img").Each(func(_ int, img *goquery.Selection) {
		if src, ok := img.Attr("src"); ok && strings.TrimSpace(src) != "" {
			if !strings.Contains(src, "jp-") {
				src = strings.Replace(src, "-", "jp-", 1)
			}
			extrafanart = append(extrafanart, ensureAbsURL(base, src))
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
		Director:     director,
		Series:       series,
		Outline:      outline,
		Score:        score,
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
