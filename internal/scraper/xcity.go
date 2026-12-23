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

var reXCityDate = regexp.MustCompile(`(\d{4}/\d{2}/\d{2})`)

type XCity struct {
	http    *httpclient.Client
	domains config.DomainsConfig
}

func NewXCity(http *httpclient.Client, domains config.DomainsConfig) *XCity {
	return &XCity{http: http, domains: domains}
}

func (s *XCity) Name() string { return "xcity" }

func (s *XCity) findDetail(base, number string) (string, string, error) {
	q := strings.ReplaceAll(number, "-", "")
	rawHTML, err := s.http.GetText(base+"/result_published/?q="+url.QueryEscape(q), nil)
	if err != nil {
		return "", "", err
	}
	doc, err := parseDoc(rawHTML)
	if err != nil {
		return "", "", err
	}

	var links []string
	doc.Find("#searchResult table.resultList a").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			links = append(links, href)
		}
	})

	target := strings.ToUpper(q)
	for _, href := range links {
		detailURL := ensureAbsURL(base, href)
		detailHTML, err := s.http.GetText(detailURL, nil)
		if err != nil {
			continue
		}
		detailDoc, err := parseDoc(detailHTML)
		if err != nil {
			continue
		}
		hinban := strings.ToUpper(strings.ReplaceAll(cleanText(detailDoc.Find("span#hinban").First().Text()), "-", ""))
		if hinban == target {
			return detailURL, detailHTML, nil
		}
	}
	return "", "", nil
}

func (s *XCity) Scrape(number string, opts Options) model.MovieMetadata {
	base := strings.TrimRight(s.domains.XCity, "/")
	var detailURL, rawHTML string
	var err error
	if opts.AppointURL != "" {
		detailURL = opts.AppointURL
		rawHTML, err = s.http.GetText(opts.AppointURL, nil)
	} else {
		detailURL, rawHTML, err = s.findDetail(base, number)
	}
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

	title := cleanText(doc.Find("span#program_detail_title").First().Text())
	if title == "" {
		return model.MovieMetadata{Source: s.Name()}
	}

	parsedNum := cleanText(doc.Find("span#hinban").First().Text())
	if parsedNum == "" {
		parsedNum = number
	}

	var release, runtime, series string
	doc.Find("li").Each(func(_ int, li *goquery.Selection) {
		sp := cleanText(li.Find("span").First().Text())
		full := cleanText(li.Text())
		switch {
		case strings.Contains(sp, "発売日"):
			if m := reXCityDate.FindString(full); m != "" {
				release = strings.ReplaceAll(m, "/", "-")
			}
		case strings.Contains(sp, "収録時間"):
			runtime = digitsOnly(strings.ReplaceAll(full, sp, ""))
		case strings.Contains(sp, "シリーズ"):
			series = cleanText(li.Find("a span").First().Text())
			if series == "" {
				series = cleanText(li.Find("a").First().Text())
			}
		}
	})

	studio := cleanText(doc.Find("span#program_detail_maker_name").First().Text())
	director := cleanText(doc.Find("span#program_detail_director").First().Text())

	var actors []string
	doc.Find("li.credit-links a").Each(func(_ int, a *goquery.Selection) {
		if name := cleanText(a.Text()); name != "" {
			actors = append(actors, name)
		}
	})

	var tags []string
	doc.Find("a.genre").Each(func(_ int, a *goquery.Selection) {
		if t := cleanText(a.Text()); t != "" {
			tags = append(tags, t)
		}
	})

	coverHref, _ := doc.Find("div.photo p.tn a").First().Attr("href")
	cover := ensureAbsURL(base, coverHref)
	outline := cleanText(doc.Find("p.lead").First().Text())

	var extrafanart []string
	doc.Find("#sample_images a").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			extrafanart = append(extrafanart, ensureAbsURL(base, href))
		}
	})

	return model.MovieMetadata{
		Number:       parsedNum,
		Title:        title,
		Studio:       studio,
		Year:         extractYear(release),
		Release:      release,
		Runtime:      runtime,
		Director:     director,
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
