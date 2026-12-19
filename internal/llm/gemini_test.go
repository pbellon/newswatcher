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

func TestGeminiSearchTopicPlainTextAndUTF8GroundingSupports(t *testing.T) {
	// Emulate multi-byte French UTF-8 prose split across two non-thought parts after a thought part,
	// with leading whitespace preserved so byte offsets remain exact.
	part1 := "\n1. Faille critique été & sécurité : résumé précis sur NemesIIS.\n"
	part2 := "2. Attaques par agents IA en Suisse : exploitation Citrix NetScaler."
	part1End := strings.Index(part1, "NemesIIS.") + len("NemesIIS.")
	part2End := strings.Index(part2, "Citrix NetScaler.") + len("Citrix NetScaler.")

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
							map[string]any{"text": part1},
							map[string]any{"text": part2},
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
								"segment":               map[string]any{"partIndex": 1, "startIndex": 1, "endIndex": part1End},
								"groundingChunkIndices": []int{0, 1},
							},
							map[string]any{
								"segment":               map[string]any{"partIndex": 2, "startIndex": 0, "endIndex": part2End},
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
		Date:       "2026-12-19",
		Language:   "fr",
		MaxStories: 2,
		Model:      "gemini-4-hydrogen",
	})
	require.NoError(t, err)

	assert.Equal(t, "test-secret-key", capturedAPIKey, "expected x-goog-api-key header")
	assert.Empty(t, capturedQuery, "API key must not be sent in query string")
	require.Len(t, capturedReq.Tools, 1)
	assert.NotNil(t, capturedReq.Tools[0].GoogleSearch)
	// Hard invariant: SearchTopic must NEVER combine google_search with structured JSON schema.
	require.NotNil(t, capturedReq.GenerationConfig)
	assert.Empty(t, capturedReq.GenerationConfig.ResponseMimeType)
	assert.Nil(t, capturedReq.GenerationConfig.ResponseSchema)
	require.NotNil(t, capturedReq.GenerationConfig.ThinkingConfig)
	assert.Equal(t, "MEDIUM", capturedReq.GenerationConfig.ThinkingConfig.ThinkingLevel)

	require.Len(t, capturedReq.Contents, 1)
	require.Len(t, capturedReq.Contents[0].Parts, 1)
	userPrompt := capturedReq.Contents[0].Parts[0].Text
	assert.Contains(t, userPrompt, "Topic-specific editorial guidelines:")
	assert.Contains(t, userPrompt, "- Exclude enterprise appliances.")
	assert.Contains(t, userPrompt, "- Returning 0 stories on quiet days is expected.")
	assert.Contains(t, userPrompt, "report up to 2 distinct")

	assert.Equal(t, part1+part2, out.Notes)
	require.Len(t, out.RawSources, 4)
	require.Len(t, out.Supports, 2)
	assert.Equal(t, part1End, out.Supports[0].EndIndex)
	assert.Equal(t, []int{0, 1}, out.Supports[0].SourceIndices)
	assert.Equal(t, len(part1)+part2End, out.Supports[1].EndIndex)
	assert.Equal(t, []int{2, 3}, out.Supports[1].SourceIndices)
	assert.Equal(t, 1600, out.Usage.TotalTokens)
	assert.Equal(t, 2, out.Usage.SearchQueries)
}

func TestGeminiSearchTopicRetriesWhenNotesHaveZeroSourcesEvenWithQueries(t *testing.T) {
	attempts := 0
	var secondPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var req geminiRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if attempts == 2 && len(req.Contents) > 0 && len(req.Contents[0].Parts) > 0 {
			secondPrompt = req.Contents[0].Parts[0].Text
		}
		w.Header().Set("Content-Type", "application/json")
		if attempts == 1 {
			// Queries present, but zero groundingChunks — must still trigger retry.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"modelVersion": "gemini-4-hydrogen",
				"usageMetadata": map[string]any{
					"promptTokenCount":     200,
					"candidatesTokenCount": 300,
					"totalTokenCount":      500,
				},
				"candidates": []any{
					map[string]any{
						"finishReason": "STOP",
						"content": map[string]any{
							"parts": []any{map[string]any{"text": "1. Gemini Helium released on Dec 18."}},
						},
						"groundingMetadata": map[string]any{
							"webSearchQueries": []string{"Gemini Helium release"},
						},
					},
				},
			})
			return
		}
		note := "1. Gemini Helium released on Dec 18."
		_ = json.NewEncoder(w).Encode(map[string]any{
			"modelVersion": "gemini-4-hydrogen",
			"usageMetadata": map[string]any{
				"promptTokenCount":     220,
				"candidatesTokenCount": 310,
				"totalTokenCount":      530,
			},
			"candidates": []any{
				map[string]any{
					"finishReason": "STOP",
					"content": map[string]any{
						"parts": []any{map[string]any{"text": note}},
					},
					"groundingMetadata": map[string]any{
						"webSearchQueries": []string{"Gemini Helium release"},
						"groundingChunks": []any{
							map[string]any{"web": map[string]any{"title": "blog.google", "uri": "https://vertexaisearch.cloud.google.com/grounding-api-redirect/h1"}},
						},
						"groundingSupports": []any{
							map[string]any{
								"segment":               map[string]any{"startIndex": 0, "endIndex": len(note)},
								"groundingChunkIndices": []int{0},
							},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	provider, err := NewGeminiProvider(GeminiOptions{APIKey: "k", BaseURL: srv.URL})
	require.NoError(t, err)

	out, err := provider.SearchTopic(context.Background(), TopicSearchRequest{
		DomainName: "Tech",
		TopicID:    "ia",
		TopicName:  "AI",
		Date:       "2026-12-19",
		Model:      "gemini-4-hydrogen",
	})
	require.NoError(t, err)
	assert.Equal(t, 2, attempts)
	assert.Contains(t, secondPrompt, "zero grounded web sources")
	require.Len(t, out.RawSources, 1)
	require.Len(t, out.Supports, 1)
	assert.Equal(t, 1030, out.Usage.TotalTokens)
	assert.Equal(t, 2, out.Usage.SearchQueries)
}

func TestGeminiSearchTopicQuietTopicNormalizesNoneWithoutWastedRetry(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"modelVersion": "gemini-4-hydrogen",
			"candidates": []any{
				map[string]any{
					"finishReason": "STOP",
					"content": map[string]any{
						"parts": []any{map[string]any{"text": "NONE\n"}},
					},
					"groundingMetadata": map[string]any{
						"webSearchQueries": []string{"critical linux browser cve today"},
					},
				},
			},
		})
	}))
	defer srv.Close()

	provider, err := NewGeminiProvider(GeminiOptions{APIKey: "k", BaseURL: srv.URL})
	require.NoError(t, err)

	out, err := provider.SearchTopic(context.Background(), TopicSearchRequest{
		DomainName: "Tech",
		TopicID:    "secu",
		TopicName:  "Security",
		Date:       "2026-12-19",
		Model:      "gemini-4-hydrogen",
	})
	require.NoError(t, err)
	assert.Equal(t, 1, attempts, "verified quiet topic must not trigger a wasted retry")
	assert.Empty(t, out.Notes)
}

func TestGeminiSynthesizeEditionUsesStrictSchemaAndSourceIDs(t *testing.T) {
	var capturedReq geminiRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&capturedReq)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"modelVersion": "gemini-4-hydrogen",
			"usageMetadata": map[string]any{
				"promptTokenCount":     500,
				"candidatesTokenCount": 250,
				"thoughtsTokenCount":   100,
				"totalTokenCount":      850,
			},
			"candidates": []any{
				map[string]any{
					"finishReason": "STOP",
					"content": map[string]any{
						"parts": []any{
							map[string]any{"text": `{"stories":[{"source_ids":[1,2],"topic":"ia","importance":"top","rank":1,"title":"Gemini Helium launches","hook":"Faster agentic model.","summary":"Details.","why_it_matters":"Lower token use.","tags":["AI","Google"]}]}`},
						},
					},
				},
			},
		})
	}))
	defer srv.Close()

	provider, err := NewGeminiProvider(GeminiOptions{
		APIKey:        "k",
		BaseURL:       srv.URL,
		ThinkingLevel: "medium",
	})
	require.NoError(t, err)

	out, err := provider.SynthesizeEdition(context.Background(), SynthesisRequest{
		DomainName:    "Tech Briefing",
		Date:          "2026-12-19",
		Language:      "en",
		ValidTopicIDs: []string{"ia", "dev"},
		TopCount:      3,
		Model:         "gemini-4-hydrogen",
		Sources: []IndexedSource{
			{ID: 1, Domain: "blog.google", Title: "blog.google"},
			{ID: 2, Domain: "mlq.ai", Title: "Gemini Helium Launch"},
		},
		TopicNotes: []TopicNotes{
			{
				TopicID:    "ia",
				TopicName:  "Artificial Intelligence",
				MaxStories: 5,
				Notes:      "1. Google launched Gemini Helium on Dec 18. [S1][S2]",
				SourceIDs:  []int{1, 2},
			},
		},
	})
	require.NoError(t, err)

	assert.Empty(t, capturedReq.Tools, "synthesis pass must not enable google_search")
	require.NotNil(t, capturedReq.GenerationConfig)
	assert.Equal(t, "application/json", capturedReq.GenerationConfig.ResponseMimeType)
	assert.NotNil(t, capturedReq.GenerationConfig.ResponseSchema)
	require.NotNil(t, capturedReq.GenerationConfig.ThinkingConfig)
	assert.Equal(t, "LOW", capturedReq.GenerationConfig.ThinkingConfig.ThinkingLevel)

	require.Len(t, out.Stories, 1)
	assert.Equal(t, []int{1, 2}, out.Stories[0].SourceIDs)
	assert.Equal(t, []string{"ai", "google"}, out.Stories[0].Tags)
	assert.Equal(t, 850, out.Usage.TotalTokens)
}

func TestBuildSynthesisUserPromptIncludesExcludedTopTopicsAndLegend(t *testing.T) {
	promptWithExcl := buildSynthesisUserPrompt(SynthesisRequest{
		DomainName:          "Tech Briefing",
		Date:                "2026-12-19",
		ValidTopicIDs:       []string{"ia", "dev", "sys", "secu"},
		ExcludedTopTopicIDs: []string{"secu"},
		TopicPriorityOrder:  []string{"ia", "dev", "sys"},
		TopCount:            3,
		Sources: []IndexedSource{
			{ID: 1, Domain: "blog.google", Title: "blog.google"},
			{ID: 2, Domain: "webkit.org", Title: "Safari 27.3 Notes"},
		},
		TopicNotes: []TopicNotes{
			{
				TopicID:    "ia",
				TopicName:  "AI",
				MaxStories: 5,
				Notes:      "1. Model release. [S1]",
				SourceIDs:  []int{1},
			},
		},
	})
	assert.Contains(t, promptWithExcl, `Target "top" story count: 3`)
	assert.Contains(t, promptWithExcl, `Topics excluded from "top" tier (MUST NEVER be ranked "top"; assign "standard" or "brief" only): secu`)
	assert.Contains(t, promptWithExcl, `Topic priority for "top" selection (highest to lowest — strongly prefer higher-priority topics for "top"; lower-priority topics should only enter "top" for an exceptionally major event): ia > dev > sys`)
	assert.Contains(t, promptWithExcl, "- [S1] blog.google\n")
	assert.Contains(t, promptWithExcl, "- [S2] webkit.org — Safari 27.3 Notes\n")
	assert.Contains(t, promptWithExcl, "=== Topic: ia (AI) | max_stories: 5 ===")
	assert.Contains(t, promptWithExcl, "Topic source IDs: [S1]")

	promptWithoutExcl := buildSynthesisUserPrompt(SynthesisRequest{
		DomainName:    "Tech Briefing",
		Date:          "2026-12-19",
		ValidTopicIDs: []string{"ia", "dev"},
		TopCount:      3,
		TopicNotes:    []TopicNotes{{TopicID: "ia", Notes: "1. Model release."}},
	})
	assert.NotContains(t, promptWithoutExcl, `Topics excluded from "top" tier`)
	assert.NotContains(t, promptWithoutExcl, `Topic priority for "top" selection`)
}
