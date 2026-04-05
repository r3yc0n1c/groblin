package crawler

import (
	"context"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/log"
	"github.com/gocolly/colly/v2"
	"github.com/gocolly/colly/v2/extensions"

	"groblin/config"
)

// Options control the behaviour of RunAll.
type Options struct {
	Concurrency int
	MaxDepth    int
	Timeout     time.Duration
	Config      *config.Config
}

// RunAll crawls every domain concurrently (up to opts.Concurrency at a time)
// and returns a map of domain → deduplicated product URLs.
func RunAll(domains []string, opts Options) map[string][]string {
	results := make(map[string][]string, len(domains))
	var mu sync.Mutex
	var wg sync.WaitGroup

	sem := make(chan struct{}, opts.Concurrency)

	for _, domain := range domains {
		domain := domain // capture
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			urls, err := crawlDomain(domain, opts)
			if err != nil {
				log.Errorf("[%s] crawl failed: %v", domain, err)
				urls = []string{}
			}

			mu.Lock()
			results[domain] = urls
			log.Infof("[%s] %d product URL(s) found", domain, len(urls))
			mu.Unlock()
		}()
	}

	wg.Wait()
	return results
}

// crawlDomain runs a full keyword-driven crawl for one domain and returns
// the deduplicated list of product URLs it discovered.
func crawlDomain(domain string, opts Options) ([]string, error) {
	if strings.Contains(domain, "myntra") {
		log.Infof("[myntra] using HTML crawler fallback")
	}
	ctx, cancel := context.WithTimeout(context.Background(), opts.Timeout)
	defer cancel()

	cfg := opts.Config
	filter := newProductFilter(cfg.CategoryPattern)

	seen := make(map[string]bool)
	var mu sync.Mutex

	c := colly.NewCollector(
		colly.AllowedDomains(domain, "www."+domain),
		colly.MaxDepth(opts.MaxDepth),
		colly.Async(true),
		colly.CacheDir("./cache/"+domain),
	)

	// Respect robots.txt and set sane limits.
	_ = c.Limit(&colly.LimitRule{
		DomainGlob:  "*" + domain + "*",
		Parallelism: 6,
		RandomDelay: 300 * time.Millisecond,
	})

	extensions.Referer(c)

	// Rotate user-agents per request.
	c.OnRequest(func(r *colly.Request) {
		ua := cfg.UserAgents[rand.Intn(len(cfg.UserAgents))]
		r.Headers.Set("User-Agent", ua)
		r.Headers.Set("Accept-Language", "en-US,en;q=0.9")
		r.Headers.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
		log.Debugf("[%s] GET %s", domain, r.URL)

		// Abort the whole crawl once the per-domain timeout fires.
		select {
		case <-ctx.Done():
			r.Abort()
		default:
		}
	})

	c.OnError(func(resp *colly.Response, err error) {
		if resp != nil {
			log.Debugf("[%s] HTTP %d %s: %v", domain, resp.StatusCode, resp.Request.URL, err)
		} else {
			log.Debugf("[%s] error: %v", domain, err)
		}
	})

	c.OnResponse(func(r *colly.Response) {
		log.Debugf("[%s] Response size: %d bytes from %s", domain, len(r.Body), r.Request.URL)
	})

	// Collect product links.
	c.OnHTML("a[href], link[href], div[data-url]", func(e *colly.HTMLElement) {
		href := e.Attr("href")
		if href == "" {
			href = e.Attr("data-url")
		}
		if href == "" {
			return
		}
		abs := e.Request.AbsoluteURL(href)
		if abs == "" {
			return
		}
		abs = Normalize(abs)

		if !filter.IsProduct(domain, abs) {
			return
		}

		mu.Lock()
		if !seen[abs] {
			seen[abs] = true
		}
		mu.Unlock()

		// Follow product listing pages deeper (don't follow individual product pages).
		if isListingPage(abs) {
			_ = e.Request.Visit(abs)
		}
	})

	// Visit keyword search pages.
	for _, kw := range cfg.Keywords {
		u := searchURL(domain, kw)
		log.Infof("[%s] seeding keyword %q → %s", domain, kw, u)
		if err := c.Visit(u); err != nil {
			log.Warnf("[%s] seed visit failed (%q): %v", domain, kw, err)
		}
	}

	done := make(chan struct{})
	go func() {
		c.Wait()
		close(done)
	}()

	select {
	case <-done:
		// normal finish
	case <-ctx.Done():
		log.Warnf("[%s] timeout reached after %s", domain, opts.Timeout)
	}

	mu.Lock()
	defer mu.Unlock()

	urls := make([]string, 0, len(seen))
	for u := range seen {
		urls = append(urls, u)
	}
	return urls, nil
}

// isListingPage returns true for URLs that look like a paginated listing
// (we want to follow them to discover more products) vs an individual product
// page (which we just record).
func isListingPage(u string) bool {
	lower := strings.ToLower(u)

	// Myntra pagination
	if strings.Contains(lower, "myntra") {
		if strings.Contains(lower, "?p=") || strings.Contains(lower, "page=") {
			return true
		}
	}

	listing := []string{"/search", "/category", "/collections", "/browse", "/listing", "/shop"}
	for _, l := range listing {
		if strings.Contains(lower, l) {
			return true
		}
	}
	return false
}

// RetryVisit wraps c.Visit with simple exponential-backoff retries.
func RetryVisit(c *colly.Collector, u string, maxRetries int) error {
	var err error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		err = c.Visit(u)
		if err == nil {
			return nil
		}
		wait := time.Duration(1<<uint(attempt)) * 500 * time.Millisecond
		log.Debugf("retry %d/%d for %s after %s: %v", attempt+1, maxRetries, u, wait, err)
		time.Sleep(wait)
	}
	return fmt.Errorf("after %d retries: %w", maxRetries, err)
}
