package scraper

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/chriscainx/AVDC/internal/httpclient"
	"github.com/chriscainx/AVDC/internal/model"
)

var (
	reYear      = regexp.MustCompile(`(\d{4})`)
	reNonDigits = regexp.MustCompile(`[^\d]`)
)

// Options controls scraper behavior for a single title lookup.
type Options struct {
	AppointURL   string
	IsUncensored bool
	IsWestern    bool
}

// Scraper defines the interface implemented by every site scraper plugin.
type Scraper interface {
	Name() string
	Scrape(number string, opts Options) model.MovieMetadata
}

func parseDoc(rawHTML string) (*goquery.Document, error) {
	return goquery.NewDocumentFromReader(strings.NewReader(rawHTML))
}

func ensureAbsURL(base, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}
	b, err := url.Parse(base)
	if err != nil {
		return raw
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return b.ResolveReference(ref).String()
}

func extractYear(release string) string {
	return reYear.FindString(release)
}

func digitsOnly(s string) string {
	return reNonDigits.ReplaceAllString(s, "")
}

func cleanText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", " "))
}

func timeoutMeta(site string, err error) (model.MovieMetadata, bool) {
	if errors.Is(err, httpclient.ErrTimeout) {
		return model.MovieMetadata{Source: site, Website: "timeout"}, true
	}
	return model.MovieMetadata{Source: site}, false
}

func makeActorMap(actors []string) map[string]string {
	m := make(map[string]string, len(actors))
	for _, a := range actors {
		if s := strings.TrimSpace(a); s != "" {
			m[s] = ""
		}
	}
	return m
}
