package crawler

// Run all benchmarks and print a resume-ready summary:
//
//	go test ./internal/crawler/ -bench=. -benchtime=10s -benchmem -count=3 | tee bench.txt
//	python3 scripts/bench_summary.py bench.txt
//
// Headline metric for your resume:
//
//	go test ./internal/crawler/ -bench=BenchmarkThroughput -benchtime=30s -v

import (
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"groblin/config"
)

// ── Shared fixtures ────────────────────────────────────────────────────────────

var testCfg = &config.Config{
	UserAgents:      []string{"BenchmarkBot/1.0"},
	Categories:      []string{"product", "item", "tshirts"},
	CategoryPattern: "product|item|tshirts",
	Keywords:        []string{"men tshirts", "polo shirts"},
}

// productPageHTML returns a realistic search-results page with n product links
// and optional next-page link, all pointing at the given host.
func productPageHTML(host string, n int, page, totalPages int) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><body>`)

	for i := 0; i < n; i++ {
		id := rand.Intn(9_000_000) + 1_000_000
		slug := fmt.Sprintf("mens-graphic-tee-%d", i)
		fmt.Fprintf(&b,
			`<a href="https://%s/product/%s/%d">Product %d</a>`, host, slug, id, i)
	}

	// Pagination — lets the crawler follow deeper pages.
	if page < totalPages {
		fmt.Fprintf(&b,
			`<a href="https://%s/search?q=tshirts&page=%d">Next</a>`, host, page+1)
	}

	// Noise links that should be filtered out.
	fmt.Fprintf(&b,
		`<a href="https://%s/cart">Cart</a>`+
			`<a href="https://%s/help">Help</a>`+
			`<a href="https://%s/about">About</a>`, host, host, host)

	b.WriteString(`</body></html>`)
	return b.String()
}

// newBenchServer spins up an httptest server that serves realistic product-page
// HTML.  pageCount is incremented atomically on every request — use it to
// compute pages/min after the benchmark.
func newBenchServer(t testing.TB, linksPerPage, totalPages int, pageCount *atomic.Int64) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()

	var srv *httptest.Server // forward ref so handlers can use its URL

	handler := func(w http.ResponseWriter, r *http.Request) {
		pageCount.Add(1)
		page := 1
		if p := r.URL.Query().Get("page"); p != "" {
			fmt.Sscanf(p, "%d", &page)
		}
		host := strings.TrimPrefix(srv.URL, "http://")
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, productPageHTML(host, linksPerPage, page, totalPages))
	}

	mux.HandleFunc("/search", handler)
	mux.HandleFunc("/product/", handler)

	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// opts builds an Options struct pointing at a local test server.
func opts(host string, concurrency, depth int, timeout time.Duration) Options {
	return Options{
		Concurrency: concurrency,
		MaxDepth:    depth,
		Timeout:     timeout,
		Config:      testCfg,
	}
}

// domain strips the http:// prefix from an httptest URL.
func domain(srv *httptest.Server) string {
	return strings.TrimPrefix(srv.URL, "http://")
}

// ── Unit-style correctness checks (run with -bench to confirm no regressions) ─

func TestFilterIsProduct(t *testing.T) {
	f := newProductFilter("product|item|tshirts")
	cases := []struct {
		url  string
		want bool
	}{
		{"https://example.com/product/cool-tee/12345678", true},
		{"https://example.com/item/polo/99999999", true},
		{"https://example.com/tshirts/red/11111111", true},
		{"https://example.com/cart", false},
		{"https://example.com/checkout/step1", false},
		{"https://example.com/help/faq", false},
		{"https://other.com/product/tee/12345678", false}, // wrong domain
	}
	for _, c := range cases {
		got := f.IsProduct("example.com", c.url)
		if got != c.want {
			t.Errorf("IsProduct(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	cases := []struct{ in, want string }{
		{
			"https://EXAMPLE.COM/product/tee?utm_source=email&utm_medium=cpc#section",
			"https://example.com/product/tee",
		},
		{
			"https://example.com/product/tee?ref=homepage&color=red",
			"https://example.com/product/tee?color=red",
		},
	}
	for _, c := range cases {
		got := Normalize(c.in)
		if got != c.want {
			t.Errorf("Normalize(%q)\n got  %q\n want %q", c.in, got, c.want)
		}
	}
}

// ── Micro-benchmarks ──────────────────────────────────────────────────────────

// BenchmarkFilter measures the hot-path: IsProduct called for every <a> tag.
func BenchmarkFilter(b *testing.B) {
	f := newProductFilter("product|item|tshirts")
	urls := []string{
		"https://www.snapdeal.com/product/men-graphic-tee/12345678",
		"https://www.snapdeal.com/cart",
		"https://www.snapdeal.com/item/polo-shirt/87654321",
		"https://www.snapdeal.com/help/returns",
		"https://www.snapdeal.com/tshirts/blue-round-neck/99999999",
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		f.IsProduct("www.snapdeal.com", urls[i%len(urls)])
	}
}

// BenchmarkNormalize measures URL canonicalization cost.
func BenchmarkNormalize(b *testing.B) {
	raw := "https://WWW.SNAPDEAL.COM/product/tee/12345678?utm_source=email&utm_medium=cpc&ref=hp#top"
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Normalize(raw)
	}
}

// BenchmarkFilterParallel shows filter throughput with GOMAXPROCS goroutines.
func BenchmarkFilterParallel(b *testing.B) {
	f := newProductFilter("product|item|tshirts")
	url := "https://www.snapdeal.com/product/tee/12345678"
	b.ResetTimer()
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			f.IsProduct("www.snapdeal.com", url)
		}
	})
}

// ── End-to-end throughput benchmarks (pages/min headline stat) ────────────────

// BenchmarkThroughput is the PRIMARY benchmark for your resume.
//
// It crawls a local HTTP server, counts pages served, then reports:
//   - pages/min  (printed in the summary line)
//   - product URLs discovered
//   - memory allocations
//
// Run with -benchtime=30s for a stable number:
//
//	go test ./internal/crawler/ -bench=BenchmarkThroughput -benchtime=30s -v
func BenchmarkThroughput(b *testing.B) {
	const (
		linksPerPage = 40
		totalPages   = 10
		concurrency  = 4
		depth        = 3
	)

	var pageCount atomic.Int64
	srv := newBenchServer(b, linksPerPage, totalPages, &pageCount)
	host := domain(srv)
	o := opts(host, concurrency, depth, 30*time.Second)

	b.ResetTimer()
	b.ReportAllocs()

	start := time.Now()
	for i := 0; i < b.N; i++ {
		pageCount.Store(0)
		RunAll([]string{host}, o)
	}
	elapsed := time.Since(start)

	total := pageCount.Load()
	pagesPerMin := float64(total) / elapsed.Minutes()

	b.ReportMetric(pagesPerMin, "pages/min")
	b.ReportMetric(float64(total)/float64(b.N), "pages/op")
}

// BenchmarkConcurrency sweeps the concurrency knob so you can quote the
// optimal setting on your resume ("achieved X pages/min at N=8 goroutines").
func BenchmarkConcurrency(b *testing.B) {
	for _, n := range []int{1, 2, 4, 8, 16} {
		n := n
		b.Run(fmt.Sprintf("workers=%d", n), func(b *testing.B) {
			var pageCount atomic.Int64
			srv := newBenchServer(b, 30, 5, &pageCount)
			host := domain(srv)
			o := opts(host, n, 2, 20*time.Second)

			b.ResetTimer()
			b.ReportAllocs()

			start := time.Now()
			for i := 0; i < b.N; i++ {
				pageCount.Store(0)
				RunAll([]string{host}, o)
			}

			elapsed := time.Since(start)
			ppm := float64(pageCount.Load()) / elapsed.Minutes()
			b.ReportMetric(ppm, "pages/min")
		})
	}
}

// BenchmarkMultiDomain measures RunAll with multiple domains in parallel —
// the scenario closest to production use.
func BenchmarkMultiDomain(b *testing.B) {
	for _, nd := range []int{1, 5, 10, 20} {
		nd := nd
		b.Run(fmt.Sprintf("domains=%d", nd), func(b *testing.B) {
			var pageCount atomic.Int64
			var servers []*httptest.Server
			var domains []string

			for i := 0; i < nd; i++ {
				srv := newBenchServer(b, 20, 3, &pageCount)
				servers = append(servers, srv)
				domains = append(domains, domain(srv))
			}

			o := Options{
				Concurrency: nd, // one goroutine per domain
				MaxDepth:    2,
				Timeout:     20 * time.Second,
				Config:      testCfg,
			}

			b.ResetTimer()
			b.ReportAllocs()

			start := time.Now()
			for i := 0; i < b.N; i++ {
				pageCount.Store(0)
				RunAll(domains, o)
			}

			elapsed := time.Since(start)
			ppm := float64(pageCount.Load()) / elapsed.Minutes()
			b.ReportMetric(ppm, "pages/min")
			b.ReportMetric(float64(nd), "domains/op")
		})
	}
}

// BenchmarkDeduplication stresses the seen-URL map under high concurrency.
func BenchmarkDeduplication(b *testing.B) {
	const goroutines = 32
	const urlsEach = 1000

	urls := make([]string, urlsEach)
	for i := range urls {
		urls[i] = fmt.Sprintf("https://example.com/product/tee/%d", i)
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		seen := make(map[string]bool, urlsEach)
		var mu sync.Mutex
		var wg sync.WaitGroup

		for g := 0; g < goroutines; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for _, u := range urls {
					mu.Lock()
					seen[u] = true
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		_ = len(seen)
	}
}

// BenchmarkHTMLParsing measures link-extraction speed against a realistic page.
// (Proxy via the test server — measures the full round-trip parse, not just regex.)
func BenchmarkHTMLParsing(b *testing.B) {
	var pageCount atomic.Int64
	srv := newBenchServer(b, 100, 1, &pageCount) // 100 links, single page
	host := domain(srv)
	o := opts(host, 1, 1, 10*time.Second)

	b.ResetTimer()
	b.ReportAllocs()

	start := time.Now()
	for i := 0; i < b.N; i++ {
		pageCount.Store(0)
		RunAll([]string{host}, o)
	}

	elapsed := time.Since(start)
	ppm := float64(pageCount.Load()) / elapsed.Minutes()
	b.ReportMetric(ppm, "pages/min")
}