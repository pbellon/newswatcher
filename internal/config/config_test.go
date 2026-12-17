package config

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
				"name": "Tech Briefing https://example.com//path",
				"topics": [
					{
						"id": "ia",
						"name": "AI /* not a comment */",
						"description": "Tests",
					},
				],
			},
		},
	}`

	cfg, err := Parse([]byte(input))
	require.NoError(t, err)

	id, dom, err := cfg.Domain("")
	require.NoError(t, err)
	assert.Equal(t, "tech", id)
	assert.Equal(t, "en", dom.Language, "expected default domain language to be en")
	assert.Equal(t, "Tech Briefing https://example.com//path", dom.Name)
	require.Len(t, dom.Topics, 1)
	assert.Equal(t, "AI /* not a comment */", dom.Topics[0].Name)
	assert.Equal(t, "UTC", cfg.Pipeline.Timezone)
	assert.Equal(t, "gemini-4-hydrogen", cfg.EffectiveSynthesisModel())
}

func TestLoadRepoConfigAndProfile(t *testing.T) {
	cfgPath := filepath.Join("..", "..", "config", "config.jsonc")
	cfg, err := Load(cfgPath)
	require.NoError(t, err)

	id, dom, err := cfg.Domain("")
	require.NoError(t, err)
	assert.Equal(t, "tech", id)
	assert.Equal(t, "en", dom.Language)
	assert.Equal(t, "UTC", cfg.Pipeline.Timezone)
	assert.Equal(t, 5, cfg.Pipeline.MaxStoriesPerTopic)
	require.Len(t, dom.Topics, 4)
	assert.Equal(t, []string{"ia", "dev", "sys", "secu"}, []string{
		dom.Topics[0].ID, dom.Topics[1].ID, dom.Topics[2].ID, dom.Topics[3].ID,
	})
	assert.Equal(t, 5, dom.Topics[0].EffectiveMaxStories(cfg.Pipeline.MaxStoriesPerTopic))
	assert.Equal(t, 1, dom.Topics[0].Priority)
	assert.Equal(t, 2, dom.Topics[1].Priority)
	assert.Equal(t, 3, dom.Topics[2].Priority)
	assert.Equal(t, 0, dom.Topics[3].Priority)
	assert.False(t, dom.Topics[0].ExcludeFromTop)
	assert.False(t, dom.Topics[1].ExcludeFromTop)
	assert.False(t, dom.Topics[2].ExcludeFromTop)
	assert.Equal(t, 2, dom.Topics[3].MaxStories)
	assert.Equal(t, 2, dom.Topics[3].EffectiveMaxStories(cfg.Pipeline.MaxStoriesPerTopic))
	assert.True(t, dom.Topics[3].ExcludeFromTop)
	for _, topic := range dom.Topics {
		assert.NotEmpty(t, topic.Guidelines, "topic %s should define guidelines", topic.ID)
	}

	profilePath := filepath.Join("..", "..", "config", "profile.md")
	profile, err := LoadProfile(profilePath)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, len(profile), 100, "expected non-empty profile.md")
}

func TestValidateRejectsUnknownFieldsAndMissingDefaultDomain(t *testing.T) {
	_, err := Parse([]byte(`{
		"default_domain": "missing",
		"llm": {"model": "gemini-4-hydrogen"},
		"domains": {"tech": {"name": "Tech", "topics": [{"id": "ia", "name": "AI"}]}}
	}`))
	assert.Error(t, err, "expected error for unknown default_domain")

	_, err = Parse([]byte(`{
		"default_domain": "tech",
		"unknown_key": true,
		"llm": {"model": "gemini-4-hydrogen"},
		"domains": {"tech": {"name": "Tech", "topics": [{"id": "ia", "name": "AI"}]}}
	}`))
	assert.Error(t, err, "expected error for unknown_key")

	_, err = Parse([]byte(`{
		"default_domain": "tech",
		"llm": {"model": "gemini-4-hydrogen"},
		"domains": {"tech": {"name": "Tech", "topics": [{"id": "secu", "name": "Security", "max_stories": -1}]}}
	}`))
	assert.Error(t, err, "expected error for negative max_stories")

	_, err = Parse([]byte(`{
		"default_domain": "tech",
		"llm": {"model": "gemini-4-hydrogen"},
		"domains": {"tech": {"name": "Tech", "topics": [{"id": "ia", "name": "AI", "priority": -1}]}}
	}`))
	assert.Error(t, err, "expected error for negative priority")

	assert.Equal(t, 5, (TopicConfig{ID: "dev"}).EffectiveMaxStories(5))
	assert.Equal(t, 2, (TopicConfig{ID: "secu", MaxStories: 2}).EffectiveMaxStories(5))
}
