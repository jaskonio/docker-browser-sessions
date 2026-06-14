package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type BrowserVersion struct {
	Image   string `json:"image"`
	Port    string `json:"port"`
	VNCPort string `json:"vnc_port,omitempty"`
}

type BrowserEntry struct {
	Default  string                    `json:"default"`
	Versions map[string]BrowserVersion `json:"versions"`
}

type PlaywrightVersion struct {
	Image   string   `json:"image"`
	Command []string `json:"command"`
	Port    string   `json:"port"`
	VNCPort string   `json:"vnc_port,omitempty"`
}

type Config struct {
	Browsers   map[string]BrowserEntry      `json:"browsers"`
	Playwright map[string]PlaywrightVersion `json:"playwright"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	return &cfg, nil
}

func (c *Config) FindBrowser(name, version string) (BrowserVersion, bool) {
	entry, ok := c.Browsers[name]
	if !ok {
		return BrowserVersion{}, false
	}
	v, ok := entry.Versions[version]
	return v, ok
}

func (c *Config) FindPlaywright(version string) (PlaywrightVersion, bool) {
	v, ok := c.Playwright[version]
	return v, ok
}

// AllImages returns the deduplicated list of all Docker images referenced in the config.
func (c *Config) AllImages() []string {
	seen := make(map[string]struct{})
	var images []string
	add := func(img string) {
		if img != "" {
			if _, ok := seen[img]; !ok {
				seen[img] = struct{}{}
				images = append(images, img)
			}
		}
	}
	for _, entry := range c.Browsers {
		for _, v := range entry.Versions {
			add(v.Image)
		}
	}
	for _, pw := range c.Playwright {
		add(pw.Image)
	}
	return images
}
