package main

import (
	"flag"
	"os"
	"time"

	"github.com/charmbracelet/log"

	"groblin/config"
	"groblin/internal/crawler"
	"groblin/internal/output"
)

func main() {
	fileArg := flag.String("file", "", "Path to domain list file (.json or .csv)")
	n := flag.Int("n", 3, "Max concurrent domain crawls")
	depth := flag.Int("depth", 3, "Max crawl depth per domain")
	timeout := flag.Duration("timeout", 60*time.Second, "Per-domain crawl timeout")
	outFile := flag.String("out", "out/results.json", "Output file path")
	debug := flag.Bool("debug", false, "Enable debug logging")
	flag.Parse()

	if *debug {
		log.SetLevel(log.DebugLevel)
	} else {
		log.SetLevel(log.InfoLevel)
	}

	if *fileArg == "" {
		log.Error("No domain file specified")
		flag.Usage()
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	domains, err := config.LoadDomains(*fileArg)
	if err != nil {
		log.Fatalf("Failed to load domains: %v", err)
	}
	log.Infof("Loaded %d domain(s) from %s", len(domains), *fileArg)

	opts := crawler.Options{
		Concurrency: *n,
		MaxDepth:    *depth,
		Timeout:     *timeout,
		Config:      cfg,
	}

	results := crawler.RunAll(domains, opts)

	total := 0
	for _, urls := range results {
		total += len(urls)
	}
	log.Infof("Crawling complete. %d domain(s) → %d product URL(s) total", len(results), total)

	if err := output.SaveJSON(*outFile, results); err != nil {
		log.Fatalf("Failed to save results: %v", err)
	}
	log.Infof("Results saved to %s", *outFile)
}
