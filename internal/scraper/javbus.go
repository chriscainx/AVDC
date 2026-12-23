package scraper

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
)

type JavBus struct {
	http    *httpclient.Client
	domains config.DomainsConfig
}

func NewJavBus(http *httpclient.Client, domains config.DomainsConfig) *JavBus {
	return &JavBus{http: http, domains: domains}
}

func (s *JavBus) Name() string { return "javbus" }

func (s *JavBus) findDetailURL(base, number string, opts Options) (string, string, error) {
	var searchURL string
	if opts.IsWestern {
		searchURL = base + "/search/" + url.PathEscape(number)
	} else {
		searchPath := "search"
		if opts.IsUncensored {
			searchPath = "uncensored/search"
		}
		searchURL = base + "/" + searchPath + "/" + url.PathEscape(number) + "&type=1"
	}

	rawHTML, err := s.http.GetText(searchURL, nil)
	if err != nil {
		return "", "", err
	}
	doc, err := parseDoc(rawHTML)
	if err != nil {
		return "", "", err
	}

	cards := doc.Find("#waterfall a.movie-box")
	target := strings.ToUpper(number)
	if opts.IsWestern {
		target = strings.ToUpper(strings.ReplaceAll(number, ".", "-"))
	}

	var matchedHref, matchedThumb string
	cards.EachWithBreak(func(_ int, card *goquery.Selection) bool {
		href, _ := card.Attr("href")
		code := strings.ToUpper(cleanText(card.Find("date").First().Text()))
		if code == target ||
			strings.ReplaceAll(code, "_", "-") == strings.ReplaceAll(target, "_", "-") ||
			(opts.IsWestern && strings.Contains(strings.ToUpper(href), target)) {
			thumb, _ := card.Find("img").First().Attr("src")
			matchedHref = ensureAbsURL(base, href)
			matchedThumb = ensureAbsURL(base, thumb)
			return false
		}
		return true
	})
	if matchedHref != "" {
		return matchedHref, matchedThumb, nil
	}
	if cards.Length() > 0 {
		first := cards.First()
		href, _ := first.Attr("href")
		thumb, _ := first.Find("img").First().Attr("src")
		return ensureAbsURL(base, href), ensureAbsURL(base, thumb), nil
	}
	if opts.IsWestern {
		return "", "", nil
	}
	return base + "/" + url.PathEscape(number), "", nil
}

func (s *JavBus) Scrape(number string, opts Options) model.MovieMetadata {
	base := strings.TrimRight(s.domains.JavBus, "/")
	if opts.IsWestern {
		base = strings.TrimRight(s.domains.JavBusUS, "/")
	}

	detailURL := opts.AppointURL
	coverSmall := ""
	if detailURL == "" {
		var err error
		detailURL, coverSmall, err = s.findDetailURL(base, number, opts)
		if err != nil {
			m, _ := timeoutMeta(s.Name(), err)
			return m
		}
	}
	if detailURL == "" {
		return model.MovieMetadata{Source: s.Name()}
	}

	rawHTML, err := s.http.GetText(detailURL, nil)
	if err != nil {
		m, _ := timeoutMeta(s.Name(), err)
		return m
	}
	doc, err := parseDoc(rawHTML)
	if err != nil {
		return model.MovieMetadata{Source: s.Name()}
	}

	rawTitle := cleanText(doc.Find("div.container > h3").First().Text())
	if rawTitle == "" {
		rawTitle = cleanText(doc.Find("h3").First().Text())
	}

	parsedNum := number
	var release, runtime, studio, publisher, director, series string

	doc.Find("div.info p, p").Each(func(_ int, p *goquery.Selection) {
		header := cleanText(p.Find("span.header").First().Text())
		if header == "" {
			header = cleanText(p.Find("span").First().Text())
		}
		switch {
		case strings.Contains(header, "識別碼"):
			if v := cleanText(p.Find("span").Eq(1).Text()); v != "" {
				parsedNum = v
			}
		case strings.Contains(header, "發行日期"):
			release = cleanText(strings.ReplaceAll(p.Text(), header, ""))
		case strings.Contains(header, "長度"):
			r := cleanText(strings.ReplaceAll(p.Text(), header, ""))
			runtime = strings.TrimSpace(strings.ReplaceAll(r, "分鐘", ""))
		case strings.Contains(header, "製作商"):
			studio = cleanText(p.Find("a").First().Text())
		case strings.Contains(header, "發行商"):
			publisher = cleanText(p.Find("a").First().Text())
		case strings.Contains(header, "導演"):
			director = cleanText(p.Find("a").First().Text())
		case strings.Contains(header, "系列"):
			series = cleanText(p.Find("a").First().Text())
		}
	})

	title := strings.TrimSpace(strings.ReplaceAll(rawTitle, parsedNum, ""))
	coverHref, _ := doc.Find("a.bigImage").First().Attr("href")
	cover := ensureAbsURL(base, coverHref)

	var actors []string
	doc.Find("div.star-name a").Each(func(_ int, a *goquery.Selection) {
		if name := cleanText(a.Text()); name != "" {
			actors = append(actors, name)
		}
	})

	actorPhoto := make(map[string]string)
	doc.Find("a.avatar-box").Each(func(_ int, box *goquery.Selection) {
		name := cleanText(box.Find("span").First().Text())
		imgSrc, _ := box.Find("img").First().Attr("src")
		if name != "" {
			actorPhoto[name] = ensureAbsURL(base, imgSrc)
		}
	})
	for _, a := range actors {
		if _, ok := actorPhoto[a]; !ok {
			actorPhoto[a] = ""
		}
	}

	var tags []string
	doc.Find("span.genre label a").Each(func(_ int, a *goquery.Selection) {
		if t := cleanText(a.Text()); t != "" {
			tags = append(tags, t)
		}
	})

	var extrafanart []string
	doc.Find("#sample-waterfall a.sample-box").Each(func(_ int, a *goquery.Selection) {
		if href, ok := a.Attr("href"); ok && strings.TrimSpace(href) != "" {
			extrafanart = append(extrafanart, ensureAbsURL(base, href))
		}
	})

	imagecut := 1
	if opts.IsUncensored || opts.IsWestern {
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
		Actors:       actors,
		ActorPhoto:   actorPhoto,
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
