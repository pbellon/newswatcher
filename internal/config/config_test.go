package config

import (
	"path/filepath"
	"testing"
)

func TestStripJSONCPreservesURLsAndRemovesCommentsAndTrailingCommas(t *testing.T) {
	input := `{
		// leading comment
		"default_domain": "tech",
		"llm": {
			"model": "gemini-4-hydrogen", /* inline comment */
			"thinking_level": "medium",
		},
		/* multi-line
		   comment */
		"domains": {
			"tech": {
				"name": "Veille Tech https://example.com//path",
				"topics": [
					{
						"id": "ia",
						"name": "IA /* not a comment */",
						"description": "Tests",
					},
				],
			},
		},
	}`

	cfg, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	dom, ok := cfg.Domains["tech"]
	if !ok {
		t.Fatalf("expected tech domain")
	}
	if dom.Name != "Veille Tech https://example.com//path" {
		t.Fatalf("URL mangled in string literal: got %q", dom.Name)
	}
	if dom.Topics[0].Name != "IA /* not a comment */" {
		t.Fatalf("block comment syntax mangled in string literal: got %q", dom.Topics[0].Name)
	}
	if cfg.Pipeline.Timezone != "Europe/Paris" {
		t.Fatalf("expected default timezone Europe/Paris, got %q", cfg.Pipeline.Timezone)
	}
	if cfg.EffectiveSynthesisModel() != "gemini-4-hydrogen" {
		t.Fatalf("expected fallback synthesis model, got %q", cfg.EffectiveSynthesisModel())
	}
}

func TestLoadRepoConfigAndProfile(t *testing.T) {
	cfgPath := filepath.Join("..", "..", "config", "config.jsonc")
	cfg, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load(%q) failed: %v", cfgPath, err)
	}
	id, dom, err := cfg.Domain("")
	if err != nil {
		t.Fatalf("Domain('') failed: %v", err)
	}
	if id != "tech" || len(dom.Topics) != 3 {
		t.Fatalf("unexpected domain %q with %d topics", id, len(dom.Topics))
	}

	profilePath := filepath.Join("..", "..", "config", "profile.md")
	profile, err := LoadProfile(profilePath)
	if err != nil {
		t.Fatalf("LoadProfile(%q) failed: %v", profilePath, err)
	}
	if len(profile) < 100 {
		t.Fatalf("expected non-empty profile.md, got len %d", len(profile))
	}
}

func TestValidateRejectsUnknownFieldsAndMissingDefaultDomain(t *testing.T) {
	_, err := Parse([]byte(`{
		"default_domain": "missing",
		"llm": {"model": "gemini-4-hydrogen"},
		"domains": {"tech": {"name": "Tech", "topics": [{"id": "ia", "name": "IA"}]}}
	}`))
	if err == nil {
		t.Fatal("expected error for unknown default_domain")
	}

	_, err = Parse([]byte(`{
		"default_domain": "tech",
		"unknown_key": true,
		"llm": {"model": "gemini-4-hydrogen"},
		"domains": {"tech": {"name": "Tech", "topics": [{"id": "ia", "name": "IA"}]}}
	}`))
	if err == nil {
		t.Fatal("expected error for unknown_key")
	}
}
