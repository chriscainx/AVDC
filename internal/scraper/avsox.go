package scraper

import (
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
)

type AVSOX struct {
	http    *httpclient.Client
	domains config.DomainsConfig
}

func NewAVSOX(http *httpclient.Client, domains config.DomainsConfig) *AVSOX {
	return &AVSOX{http: http, domains: domains}
}

func (s *AVSOX) Name() string { return "avsox" }

func (s *AVSOX) findDetailURL(base, number string) (string, string, error) {
	rawHTML, err := s.http.GetText(base+"/cn/search/"+url.PathEscape(number), nil)
	if err != nil {
		return "", "", err
	}
	doc, err := parseDoc(rawHTML)
	if err != nil {
		return "", "", err
	}

	cards := doc.Find("#waterfall div a.movie-box")
	if cards.Length() == 0 {
		cards = doc.Find("#waterfall div a")
	}

	target := strings.ToUpper(number)
	var matchedHref, matchedThumb string
	cards.EachWithBreak(func(_ int, card *goquery.Selection) bool {
		code := strings.ToUpper(cleanText(card.Find("date").First().Text()))
		href, _ := card.Attr("href")
		if code == target || strings.ReplaceAll(code, "_", "-") == strings.ReplaceAll(target, "_", "-") {
			thumb, _ := card.Find("img").First().Attr("src")
			matchedHref = ensureAbsURL(base, href)
			matchedThumb = ensureAbsURL(base, thumb)
			return false
		}
		return true
	})
	return matchedHref, matchedThumb, nil
}

func (s *AVSOX) Scrape(number string, opts Options) model.MovieMetadata {
	base := strings.TrimRight(s.domains.AVSOX, "/")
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
	var release, runtime, studio, series string

	doc.Find("p").Each(func(_ int, p *goquery.Selection) {
		txt := cleanText(p.Text())
		firstSpan := cleanText(p.Find("span").First().Text())
		switch {
		case strings.Contains(firstSpan, "识别码"):
			if v := cleanText(p.Find("span").Eq(1).Text()); v != "" {
				parsedNum = v
			}
		case strings.Contains(firstSpan, "发行时间"):
			release = cleanText(strings.ReplaceAll(txt, firstSpan, ""))
		case strings.Contains(firstSpan, "长度"):
			runtime = digitsOnly(strings.ReplaceAll(txt, firstSpan, ""))
		case strings.Contains(txt, "制作商"):
			studio = cleanText(p.NextFiltered("p").First().Find("a").First().Text())
		case strings.Contains(txt, "系列"):
			series = cleanText(p.NextFiltered("p").First().Find("a").First().Text())
		}
	})

	title := strings.TrimSpace(strings.ReplaceAll(rawTitle, parsedNum, ""))

	var actors []string
	actorPhoto := make(map[string]string)
	doc.Find("#avatar-waterfall a.avatar-box").Each(func(_ int, box *goquery.Selection) {
		name := cleanText(box.Find("span").First().Text())
		imgSrc, _ := box.Find("img").First().Attr("src")
		if name != "" {
			actors = append(actors, name)
			actorPhoto[name] = ensureAbsURL(base, imgSrc)
		}
	})
	if len(actors) == 0 {
		doc.Find("#avatar-waterfall span").Each(func(_ int, sp *goquery.Selection) {
			if name := cleanText(sp.Text()); name != "" {
				actors = append(actors, name)
				actorPhoto[name] = ""
			}
		})
	}

	var tags []string
	doc.Find("span.genre a").Each(func(_ int, a *goquery.Selection) {
		if t := cleanText(a.Text()); t != "" {
			tags = append(tags, t)
		}
	})

	coverHref, _ := doc.Find("a.bigImage").First().Attr("href")
	if coverHref == "" {
		coverHref, _ = doc.Find("a.bigImage img").First().Attr("src")
	}
	cover := ensureAbsURL(base, coverHref)

	return model.MovieMetadata{
		Number:       parsedNum,
		Title:        title,
		Studio:       studio,
		Year:         extractYear(release),
		Release:      release,
		Runtime:      runtime,
		Series:       series,
		Actors:       actors,
		ActorPhoto:   actorPhoto,
		Tags:         tags,
		Cover:        cover,
		CoverSmall:   coverSmall,
		ImageCut:     3,
		Website:      detailURL,
		Source:       s.Name(),
		IsUncensored: true,
	}
}
