package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Result is the top-level JSON structure written to disk.
type Result struct {
	GeneratedAt string              `json:"generated_at"`
	Summary     Summary             `json:"summary"`
	Domains     map[string][]string `json:"domains"`
}

// Summary holds aggregate statistics for quick inspection.
type Summary struct {
	TotalDomains  int            `json:"total_domains"`
	TotalProducts int            `json:"total_products"`
	PerDomain     map[string]int `json:"per_domain"`
}

// SaveJSON writes the crawl results to outPath as formatted JSON,
// creating any missing parent directories.
func SaveJSON(outPath string, results map[string][]string) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}

	// Sort URLs inside each domain for deterministic output.
	for d := range results {
		sort.Strings(results[d])
	}

	perDomain := make(map[string]int, len(results))
	total := 0
	for d, urls := range results {
		perDomain[d] = len(urls)
		total += len(urls)
	}

	out := Result{
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Summary: Summary{
			TotalDomains:  len(results),
			TotalProducts: total,
			PerDomain:     perDomain,
		},
		Domains: results,
	}

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}
