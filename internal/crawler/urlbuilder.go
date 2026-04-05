package crawler

import (
	"fmt"
	"net/url"
	"strings"
)

// searchURL returns the keyword search URL for the given domain.
// It understands the search query parameter convention of several popular
// Indian e-commerce sites and falls back to a generic ?q= form.
func searchURL(domain, keyword string) string {
	encoded := url.QueryEscape(keyword)

	switch {
	case strings.Contains(domain, "snapdeal"):
		return fmt.Sprintf("https://%s/search?keyword=%s&sort=rlvncy", domain, encoded)
	case strings.Contains(domain, "myntra"):
		return fmt.Sprintf("https://%s/%s?rawQuery=%s", domain, encoded, encoded)
	case strings.Contains(domain, "flipkart"):
		return fmt.Sprintf("https://%s/search?q=%s&sort=relevance", domain, encoded)
	case strings.Contains(domain, "amazon"):
		return fmt.Sprintf("https://%s/s?k=%s", domain, encoded)
	case strings.Contains(domain, "meesho"):
		return fmt.Sprintf("https://%s/search?q=%s", domain, encoded)
	default:
		return fmt.Sprintf("https://%s/search?q=%s", domain, encoded)
	}
}
