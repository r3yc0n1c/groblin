package config

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Config holds all runtime configuration loaded from the config/ directory.
type Config struct {
	UserAgents      []string
	Categories      []string
	CategoryPattern string // pipe-joined for regex use
	Keywords        []string
}

// Load reads all config files from the config/ directory.
func Load() (*Config, error) {
	uas, err := loadUserAgents()
	if err != nil {
		return nil, fmt.Errorf("user_agent.json: %w", err)
	}

	cats, err := loadCategories()
	if err != nil {
		return nil, fmt.Errorf("category.json: %w", err)
	}

	kws, err := loadKeywords()
	if err != nil {
		return nil, fmt.Errorf("keywords.json: %w", err)
	}

	return &Config{
		UserAgents:      uas,
		Categories:      cats,
		CategoryPattern: strings.Join(cats, "|"),
		Keywords:        kws,
	}, nil
}

// LoadDomains reads a .json or .csv file and returns the list of domains.
func LoadDomains(filePath string) ([]string, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".csv":
		r := csv.NewReader(strings.NewReader(string(data)))
		records, err := r.ReadAll()
		if err != nil {
			return nil, err
		}
		if len(records) < 2 {
			return nil, fmt.Errorf("CSV has no data rows")
		}
		// Flatten all columns from every row after the header.
		flat := slices.Concat(records[1:]...)
		return sanitize(flat), nil

	case ".json":
		var v struct {
			Domains []string `json:"domains"`
		}
		if err := json.Unmarshal(data, &v); err != nil {
			return nil, err
		}
		return sanitize(v.Domains), nil

	default:
		return nil, fmt.Errorf("unsupported extension %q (want .json or .csv)", filepath.Ext(filePath))
	}
}

// sanitize strips blanks and trims whitespace / trailing slashes from domain strings.
func sanitize(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		s = strings.TrimPrefix(s, "https://")
		s = strings.TrimPrefix(s, "http://")
		s = strings.TrimRight(s, "/")
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func loadUserAgents() ([]string, error) {
	data, err := os.ReadFile("config/user_agent.json")
	if err != nil {
		return nil, err
	}
	var v struct {
		UserAgents []string `json:"userAgents"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	if len(v.UserAgents) == 0 {
		return nil, fmt.Errorf("no user agents defined")
	}
	return v.UserAgents, nil
}

func loadCategories() ([]string, error) {
	data, err := os.ReadFile("config/category.json")
	if err != nil {
		return nil, err
	}
	var v struct {
		Categories []string `json:"categories"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	return v.Categories, nil
}

func loadKeywords() ([]string, error) {
	data, err := os.ReadFile("config/keywords.json")
	if err != nil {
		return nil, err
	}
	var v struct {
		Keywords []string `json:"keywords"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, err
	}
	if len(v.Keywords) == 0 {
		return nil, fmt.Errorf("no keywords defined")
	}
	return v.Keywords, nil
}
