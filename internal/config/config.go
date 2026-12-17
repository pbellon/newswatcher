package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds the full application configuration loaded from config.jsonc.
type Config struct {
	DefaultDomain string                  `json:"default_domain"`
	LLM           LLMConfig               `json:"llm"`
	Pipeline      PipelineConfig          `json:"pipeline"`
	Server        ServerConfig            `json:"server"`
	Domains       map[string]DomainConfig `json:"domains"`
}

// LLMConfig controls the LLM provider and model parameters.
type LLMConfig struct {
	Provider       string `json:"provider"`
	Model          string `json:"model"`
	SynthesisModel string `json:"synthesis_model"`
	ThinkingLevel  string `json:"thinking_level"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

// PipelineConfig controls edition generation cadence, limits, and URL resolution.
type PipelineConfig struct {
	Timezone                 string `json:"timezone"`
	DedupLookbackDays        int    `json:"dedup_lookback_days"`
	TopStoriesCount          int    `json:"top_stories_count"`
	MaxStoriesPerTopic       int    `json:"max_stories_per_topic"`
	URLResolveTimeoutSeconds int    `json:"url_resolve_timeout_seconds"`
	URLResolveConcurrency    int    `json:"url_resolve_concurrency"`
}

// ServerConfig controls the HTTP API and SPA server.
type ServerConfig struct {
	ListenAddr string `json:"listen_addr"`
}

// DomainConfig defines a news vertical (e.g. "tech", "geopolitics").
type DomainConfig struct {
	Name     string        `json:"name"`
	Language string        `json:"language"`
	Topics   []TopicConfig `json:"topics"`
}

// TopicConfig defines a single thematic axis inside a domain.
type TopicConfig struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	MaxStories     int      `json:"max_stories,omitempty"`
	Priority       int      `json:"priority,omitempty"`
	ExcludeFromTop bool     `json:"exclude_from_top,omitempty"`
	Guidelines     []string `json:"guidelines,omitempty"`
}

// EffectiveMaxStories returns the per-topic max_stories override when > 0, otherwise defaultMax.
func (t TopicConfig) EffectiveMaxStories(defaultMax int) int {
	if t.MaxStories > 0 {
		return t.MaxStories
	}
	return defaultMax
}

// Load reads, parses, applies defaults to, and validates a JSONC config file.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	return Parse(raw)
}

// Parse parses JSONC bytes into a validated Config.
func Parse(raw []byte) (*Config, error) {
	clean := StripJSONC(raw)
	dec := json.NewDecoder(bytes.NewReader(clean))
	dec.DisallowUnknownFields()

	var cfg Config
	if err := dec.Decode(&cfg); err != nil {
		return nil, fmt.Errorf("parse config JSONC: %w", err)
	}
	cfg.applyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// LoadProfile reads the Markdown editorial profile file.
func LoadProfile(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read editorial profile %q: %w", path, err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func (c *Config) applyDefaults() {
	if c.LLM.Provider == "" {
		c.LLM.Provider = "gemini"
	}
	if c.LLM.TimeoutSeconds <= 0 {
		c.LLM.TimeoutSeconds = 120
	}
	if c.Pipeline.Timezone == "" {
		c.Pipeline.Timezone = "UTC"
	}
	if c.Pipeline.DedupLookbackDays <= 0 {
		c.Pipeline.DedupLookbackDays = 3
	}
	if c.Pipeline.TopStoriesCount <= 0 {
		c.Pipeline.TopStoriesCount = 3
	}
	if c.Pipeline.MaxStoriesPerTopic <= 0 {
		c.Pipeline.MaxStoriesPerTopic = 6
	}
	if c.Pipeline.URLResolveTimeoutSeconds <= 0 {
		c.Pipeline.URLResolveTimeoutSeconds = 8
	}
	if c.Pipeline.URLResolveConcurrency <= 0 {
		c.Pipeline.URLResolveConcurrency = 6
	}
	if c.Server.ListenAddr == "" {
		c.Server.ListenAddr = "127.0.0.1:8080"
	}
}

// Validate checks required fields and cross-field invariants.
func (c *Config) Validate() error {
	if c.DefaultDomain == "" {
		return errors.New("config: default_domain is required")
	}
	if len(c.Domains) == 0 {
		return errors.New("config: at least one domain is required")
	}
	if _, ok := c.Domains[c.DefaultDomain]; !ok {
		return fmt.Errorf("config: default_domain %q is not defined in domains", c.DefaultDomain)
	}
	if c.LLM.Model == "" {
		return errors.New("config: llm.model is required")
	}
	switch strings.ToLower(strings.TrimSpace(c.LLM.ThinkingLevel)) {
	case "", "minimal", "low", "medium", "high":
	default:
		return fmt.Errorf("config: invalid llm.thinking_level %q (expected minimal, low, medium, high, or empty)", c.LLM.ThinkingLevel)
	}
	if _, err := time.LoadLocation(c.Pipeline.Timezone); err != nil {
		return fmt.Errorf("config: invalid pipeline.timezone %q: %w", c.Pipeline.Timezone, err)
	}
	for domainID, dom := range c.Domains {
		if strings.TrimSpace(dom.Name) == "" {
			return fmt.Errorf("config: domain %q must have a name", domainID)
		}
		if len(dom.Topics) == 0 {
			return fmt.Errorf("config: domain %q must define at least one topic", domainID)
		}
		seen := make(map[string]struct{}, len(dom.Topics))
		for _, t := range dom.Topics {
			if strings.TrimSpace(t.ID) == "" || strings.TrimSpace(t.Name) == "" {
				return fmt.Errorf("config: domain %q has a topic with empty id or name", domainID)
			}
			if t.MaxStories < 0 {
				return fmt.Errorf("config: domain %q topic %q max_stories must be >= 0", domainID, t.ID)
			}
			if t.Priority < 0 {
				return fmt.Errorf("config: domain %q topic %q priority must be >= 0", domainID, t.ID)
			}
			if _, dup := seen[t.ID]; dup {
				return fmt.Errorf("config: domain %q has duplicate topic id %q", domainID, t.ID)
			}
			seen[t.ID] = struct{}{}
		}
	}
	return nil
}

// Domain returns the resolved domain ID and config, falling back to DefaultDomain when name is empty.
func (c *Config) Domain(name string) (string, DomainConfig, error) {
	if name == "" {
		name = c.DefaultDomain
	}
	dom, ok := c.Domains[name]
	if !ok {
		return "", DomainConfig{}, fmt.Errorf("unknown domain %q", name)
	}
	if dom.Language == "" {
		dom.Language = "en"
	}
	return name, dom, nil
}

// EffectiveSynthesisModel returns the synthesis model override or falls back to LLM.Model.
func (c *Config) EffectiveSynthesisModel() string {
	if strings.TrimSpace(c.LLM.SynthesisModel) != "" {
		return strings.TrimSpace(c.LLM.SynthesisModel)
	}
	return c.LLM.Model
}

// Location returns the configured pipeline timezone.
func (c *Config) Location() (*time.Location, error) {
	return time.LoadLocation(c.Pipeline.Timezone)
}

// StripJSONC removes // and /* */ comments and trailing commas outside string literals.
func StripJSONC(src []byte) []byte {
	noComments := stripComments(src)
	return stripTrailingCommas(noComments)
}

func stripComments(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inString := false
	escaped := false

	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			out = append(out, ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}

		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}

		if ch == '/' && i+1 < len(src) {
			next := src[i+1]
			if next == '/' {
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				if i < len(src) && src[i] == '\n' {
					out = append(out, '\n')
				}
				continue
			}
			if next == '*' {
				i += 2
				for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
					if src[i] == '\n' {
						out = append(out, '\n')
					}
					i++
				}
				if i+1 < len(src) {
					i++ // skip closing '/'
				}
				continue
			}
		}

		out = append(out, ch)
	}
	return out
}

func stripTrailingCommas(src []byte) []byte {
	out := make([]byte, 0, len(src))
	inString := false
	escaped := false

	for i := 0; i < len(src); i++ {
		ch := src[i]
		if inString {
			out = append(out, ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}

		if ch == '"' {
			inString = true
			out = append(out, ch)
			continue
		}

		if ch == ',' {
			j := i + 1
			for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '\n' || src[j] == '\r') {
				j++
			}
			if j < len(src) && (src[j] == '}' || src[j] == ']') {
				continue
			}
		}

		out = append(out, ch)
	}
	return out
}
