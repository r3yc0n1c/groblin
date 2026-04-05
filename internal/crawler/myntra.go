package crawler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/charmbracelet/log"
)

type myntraResp struct {
	Products []struct {
		LandingPageURL string `json:"landingPageUrl"`
	} `json:"products"`
}

func crawlMyntraAPI(domain string, opts Options) ([]string, error) {
	cfg := opts.Config
	results := make(map[string]bool)

	client := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			ForceAttemptHTTP2: false, // critical
		},
	}

	for _, kw := range cfg.Keywords {
		apiURL := fmt.Sprintf(
			"https://www.myntra.com/gateway/v2/search/%s",
			url.QueryEscape(kw),
		)

		log.Infof("[myntra] API fetch: %s", apiURL)

		req, err := http.NewRequest("GET", apiURL, bytes.NewBuffer([]byte("{}")))
		if err != nil {
			log.Errorf("request build error: %v", err)
			continue
		}

		// REQUIRED HEADERS
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/120 Safari/537.36")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Referer", "https://www.myntra.com/")
		req.Header.Set("Cookie", "x-myntraweb=1")

		resp, err := client.Do(req)
		if err != nil {
			log.Errorf("API error: %v", err)
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != 200 {
			log.Errorf("bad status: %d", resp.StatusCode)
			continue
		}

		var data myntraResp
		if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
			log.Errorf("decode error: %v", err)
			continue
		}

		for _, p := range data.Products {
			full := "https://www.myntra.com/" + p.LandingPageURL
			results[Normalize(full)] = true
		}
	}

	out := make([]string, 0, len(results))
	for u := range results {
		out = append(out, u)
	}

	log.Infof("[myntra] %d product URL(s) collected via API", len(out))
	return out, nil
}