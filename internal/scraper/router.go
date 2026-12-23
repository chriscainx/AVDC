package scraper

import (
	"regexp"
	"strings"

	"github.com/chriscainx/AVDC/internal/config"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
	"github.com/chriscainx/AVDC/internal/parser"
)

var (
	reAmateurPrefix = regexp.MustCompile(`^\d+[a-zA-Z]+-\d+$`)
	reStdSuffix     = regexp.MustCompile(`[a-zA-Z]+-\d+`)
)

// Router orchestrates single-site and multi-site fallback scraping.
type Router struct {
	cfg      *config.AppConfig
	scrapers map[string]Scraper
}

func NewRouter(http *httpclient.Client, cfg *config.AppConfig) *Router {
	return &Router{
		cfg: cfg,
		scrapers: map[string]Scraper{
			"mgstage": NewMGStage(http, cfg.Domains),
			"javbus":  NewJavBus(http, cfg.Domains),
			"jav321":  NewJav321(http, cfg.Domains),
			"javdb":   NewJavDB(http, cfg.Domains),
			"avsox":   NewAVSOX(http, cfg.Domains),
			"xcity":   NewXCity(http, cfg.Domains),
			"dmm":     NewDMM(http, cfg.Domains),
		},
	}
}

type candidate struct {
	site   string
	number string
}

// Scrape routes a movie number to the selected site or an ordered fallback chain.
func (r *Router) Scrape(number, website, appointURL string) model.MovieMetadata {
	site := strings.ToLower(strings.TrimSpace(website))
	if site == "" {
		site = "all"
	}

	uncensored := parser.IsUncensored(number, r.cfg.Uncensored.UncensoredPrefix)
	western := parser.IsWesternNumber(number)
	dmmCID := parser.IsDMMCID(number)

	opts := Options{
		AppointURL:   appointURL,
		IsUncensored: uncensored,
		IsWestern:    western,
	}

	if site != "all" {
		sc, ok := r.scrapers[site]
		if !ok {
			return model.MovieMetadata{}
		}
		return sc.Scrape(number, opts)
	}

	var candidates []candidate
	upper := strings.ToUpper(number)
	switch {
	case uncensored:
		candidates = append(candidates, candidate{"javbus", number}, candidate{"javdb", number})
		if strings.Contains(upper, "HEYZO") {
			candidates = append(candidates, candidate{"jav321", number})
		}
		candidates = append(candidates, candidate{"avsox", number})
	case reAmateurPrefix.MatchString(number) || strings.Contains(upper, "SIRO"):
		candidates = append(candidates, candidate{"mgstage", number})
		fallback := number
		if m := reStdSuffix.FindString(number); m != "" {
			fallback = m
		}
		candidates = append(candidates,
			candidate{"jav321", fallback},
			candidate{"javdb", fallback},
			candidate{"javbus", fallback},
		)
	case strings.Contains(upper, "FC2"):
		candidates = append(candidates, candidate{"javdb", number})
	case dmmCID:
		candidates = append(candidates, candidate{"dmm", number})
	case western:
		candidates = append(candidates, candidate{"javdb", number}, candidate{"javbus", number})
	default:
		candidates = []candidate{
			{"javbus", number},
			{"jav321", number},
			{"xcity", number},
			{"javdb", number},
			{"avsox", number},
		}
	}

	var last model.MovieMetadata
	for _, c := range candidates {
		meta := r.scrapers[c.site].Scrape(c.number, opts)
		if meta.IsValid() {
			return meta
		}
		last = meta
	}
	return last
}
