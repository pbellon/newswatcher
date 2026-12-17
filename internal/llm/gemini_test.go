package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveAPIKeyPrecedence(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "file-key")
	require.NoError(t, os.WriteFile(keyFile, []byte("  key-from-file\n"), 0o600))
	credDir := filepath.Join(dir, "creds")
	require.NoError(t, os.MkdirAll(credDir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(credDir, "gemini-api-key"), []byte("key-from-cred\n"), 0o600))

	// 1. File env var takes highest precedence.
	t.Setenv("GEMINI_API_KEY_FILE", keyFile)
	t.Setenv("CREDENTIALS_DIRECTORY", credDir)
	t.Setenv("GEMINI_API_KEY", "key-from-env")
	got, err := ResolveGeminiAPIKey()
	require.NoError(t, err)
	assert.Equal(t, "key-from-file", got)

	// 2. Systemd credential directory comes second.
	t.Setenv("GEMINI_API_KEY_FILE", "")
	got, err = ResolveGeminiAPIKey()
	require.NoError(t, err)
	assert.Equal(t, "key-from-cred", got)

	// 3. Plain env var comes third.
	t.Setenv("CREDENTIALS_DIRECTORY", "")
	got, err = ResolveGeminiAPIKey()
	require.NoError(t, err)
	assert.Equal(t, "key-from-env", got)

	// 4. Error when none is set.
	t.Setenv("GEMINI_API_KEY", "")
	_, err = ResolveGeminiAPIKey()
	assert.Error(t, err, "expected error when no key source is configured")
}

func TestGeminiSearchTopicMapsUTF8GroundingSupportsWithoutCrossContamination(t *testing.T) {
	// Emulate the real Gemini behavior observed empirically:
	// - French UTF-8 accented characters (bytes != runes)
	// - A groundingSupport whose StartIndex sits in Story 0 while its EndIndex lands inside Story 1.
	story0 := `{"title":"Faille critique été & sécurité","hook":"Accroche éàç.","summary":"Résumé précis sur NemesIIS.","why_it_matters":"Impact élevé.","tags":["CVE","IIS"]}`
	story1 := `{"title":"Attaques par agents IA en Suisse","hook":"Alerte record.","summary":"Exploitation Citrix NetScaler.","why_it_matters":"Défense accélérée.","tags":["ia","citrix"]}`
	rawModelJSON := `{"stories":[` + story0 + `,` + story1 + `]}`

	story0End := strings.Index(rawModelJSON, "NemesIIS.") + len("NemesIIS.")
	story1End := strings.Index(rawModelJSON, "Citrix NetScaler.") + len("Citrix NetScaler.")

	var capturedAPIKey string
	var capturedQuery string
	var capturedReq geminiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAPIKey = r.Header.Get("x-goog-api-key")
		capturedQuery = r.URL.RawQuery
		_ = json.NewDecoder(r.Body).Decode(&capturedReq)
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"modelVersion": "gemini-4-hydrogen",
			"usageMetadata": map[string]any{
				"promptTokenCount":     400,
				"candidatesTokenCount": 900,
				"thoughtsTokenCount":   300,
				"totalTokenCount":      1600,
			},
			"candidates": []any{
				map[string]any{
					"finishReason": "STOP",
					"content": map[string]any{
						"parts": []any{
							map[string]any{"text": "internal thought", "thought": true},
							map[string]any{"text": rawModelJSON},
						},
					},
					"groundingMetadata": map[string]any{
						"webSearchQueries": []string{"NemesIIS", "Citrix NetScaler"},
						"groundingChunks": []any{
							map[string]any{"web": map[string]any{"title": "aviatrix.ai", "uri": "https://vertexaisearch.cloud.google.com/grounding-api-redirect/s0a"}},
							map[string]any{"web": map[string]any{"title": "microsoft.com", "uri": "https://vertexaisearch.cloud.google.com/grounding-api-redirect/s0b"}},
							map[string]any{"web": map[string]any{"title": "admin.ch", "uri": "https://vertexaisearch.cloud.google.com/grounding-api-redirect/s1a"}},
							map[string]any{"web": map[string]any{"title": "thehackernews.com", "uri": "https://vertexaisearch.cloud.google.com/grounding-api-redirect/s1b"}},
						},
						"groundingSupports": []any{
							map[string]any{
								"segment":               map[string]any{"startIndex": 0, "endIndex": story0End},
								"groundingChunkIndices": []int{0, 1},
							},
							// StartIndex intentionally crosses from story 0 into story 1; EndIndex anchors in story 1.
							map[string]any{
								"segment":               map[string]any{"startIndex": story0End - 10, "endIndex": story1End},
								"groundingChunkIndices": []int{2, 3},
							},
						},
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	provider, err := NewGeminiProvider(GeminiOptions{
		APIKey:        "test-secret-key",
		BaseURL:       srv.URL,
		ThinkingLevel: "medium",
	})
	require.NoError(t, err)

	out, err := provider.SearchTopic(context.Background(), TopicSearchRequest{
		DomainName: "Tech Briefing",
		TopicID:    "secu",
		TopicName:  "Security",
		TopicGuidelines: []string{
			"Exclude enterprise appliances.",
			"Returning 0 stories on quiet days is expected.",
		},
		Date:       "2026-12-16",
		Language:   "fr",
		MaxStories: 2,
		Model:      "gemini-4-hydrogen",
	})
	require.NoError(t, err)

	assert.Equal(t, "test-secret-key", capturedAPIKey, "expected x-goog-api-key header")
	assert.Empty(t, capturedQuery, "API key must not be sent in query string")
	require.Len(t, capturedReq.Contents, 1)
	require.Len(t, capturedReq.Contents[0].Parts, 1)
	userPrompt := capturedReq.Contents[0].Parts[0].Text
	assert.Contains(t, userPrompt, "Topic-specific editorial guidelines:")
	assert.Contains(t, userPrompt, "- Exclude enterprise appliances.")
	assert.Contains(t, userPrompt, "- Returning 0 stories on quiet days is expected.")
	assert.Contains(t, userPrompt, "extract up to 2 distinct")
	require.Len(t, out.Candidates, 2)
	assert.Equal(t, []int{0, 1}, out.Candidates[0].SourceIndices)
	assert.Equal(t, []int{2, 3}, out.Candidates[1].SourceIndices)
	assert.Equal(t, []string{"cve", "iis"}, out.Candidates[0].Tags)
	assert.Equal(t, 1600, out.Usage.TotalTokens)
	assert.Equal(t, 2, out.Usage.SearchQueries)
}

func TestBuildSynthesisUserPromptIncludesExcludedTopTopics(t *testing.T) {
	promptWithExcl := buildSynthesisUserPrompt(SynthesisRequest{
		DomainName:          "Tech Briefing",
		Date:                "2026-12-17",
		ValidTopicIDs:       []string{"ia", "dev", "sys", "secu"},
		ExcludedTopTopicIDs: []string{"secu"},
		TopicPriorityOrder:  []string{"ia", "dev", "sys"},
		TopCount:            3,
		Candidates:          []IndexedCandidate{{ID: 1, Topic: "ia", Title: "Model release"}},
	})
	assert.Contains(t, promptWithExcl, `Target "top" story count: 3`)
	assert.Contains(t, promptWithExcl, `Topics excluded from "top" tier (MUST NEVER be ranked "top"; assign "standard" or "brief" only): secu`)
	assert.Contains(t, promptWithExcl, `Topic priority for "top" selection (highest to lowest — strongly prefer higher-priority topics for "top"; lower-priority topics should only enter "top" for an exceptionally major event): ia > dev > sys`)

	promptWithoutExcl := buildSynthesisUserPrompt(SynthesisRequest{
		DomainName:    "Tech Briefing",
		Date:          "2026-12-17",
		ValidTopicIDs: []string{"ia", "dev"},
		TopCount:      3,
		Candidates:    []IndexedCandidate{{ID: 1, Topic: "ia", Title: "Model release"}},
	})
	assert.NotContains(t, promptWithoutExcl, `Topics excluded from "top" tier`)
	assert.NotContains(t, promptWithoutExcl, `Topic priority for "top" selection`)
}
