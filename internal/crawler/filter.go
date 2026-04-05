package crawler

import (
	"net/url"
	"regexp"
	"strings"
)

// blocklist contains path fragments that are never product pages.
var blocklist = []string{
	"/filters/", "/page/", "/help", "/privacy", "/terms",
	"/cart", "/checkout", "/wishlist", "/account", "/login",
	"/register", "/sitemap", "/about", "/contact", "/blog",
	"/faq", "/return", "/refund", "/shipping", "/careers",
	"javascript:", "mailto:", "tel:",
}

// isBlocklisted returns true if the URL path matches any blocklisted fragment.
func isBlocklisted(raw string) bool {
	lower := strings.ToLower(raw)
	for _, b := range blocklist {
		if strings.Contains(lower, b) {
			return true
		}
	}
	return false
}

// productFilter holds pre-compiled regexes for detecting product URLs.
type productFilter struct {
	categoryRe *regexp.Regexp // matches any category path segment
	idRe       *regexp.Regexp // looks like a product ID in the path
}

func newProductFilter(categoryPattern string) *productFilter {
	return &productFilter{
		// Match path segments that look like product/category slugs.
		categoryRe: regexp.MustCompile(`(?i)/(?:` + categoryPattern + `)/`),
		// Many sites include a numeric product ID as the last path segment or a query param.
		idRe: regexp.MustCompile(`/\d{5,}`),
	}
}

// IsProduct returns true when the URL looks like a product page on the given domain.
func (f *productFilter) IsProduct(domain, raw string) bool {
	if strings.Contains(domain, "myntra") {
		u, err := url.Parse(raw)
		if err != nil {
			return false
		}
		return strings.Contains(u.Path, "/buy")
	}

	if isBlocklisted(raw) {
		return false
	}

	u, err := url.Parse(raw)
	if err != nil {
		return false
	}

	// Must belong to the crawled domain.
	if !strings.Contains(u.Host, domain) {
		return false
	}

	path := u.Path

	// Default logic
	return f.categoryRe.MatchString(path) || f.idRe.MatchString(path)
}

// Normalize makes the URL canonical: strips fragments, lowercases host,
// removes common tracking query parameters.
func Normalize(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)

	// Drop well-known tracking params.
	tracking := []string{
		"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content",
		"ref", "referrer", "clickid", "affid",
	}
	q := u.Query()
	for _, p := range tracking {
		q.Del(p)
	}
	u.RawQuery = q.Encode()

	return u.String()
}
