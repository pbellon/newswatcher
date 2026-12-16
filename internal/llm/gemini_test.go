package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveAPIKeyPrecedence(t *testing.T) {
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "file-key")
	if err := os.WriteFile(keyFile, []byte("  key-from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	credDir := filepath.Join(dir, "creds")
	if err := os.MkdirAll(credDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(credDir, "gemini-api-key"), []byte("key-from-cred\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. File env var takes highest precedence.
	t.Setenv("GEMINI_API_KEY_FILE", keyFile)
	t.Setenv("CREDENTIALS_DIRECTORY", credDir)
	t.Setenv("GEMINI_API_KEY", "key-from-env")
	got, err := ResolveGeminiAPIKey()
	if err != nil || got != "key-from-file" {
		t.Fatalf("expected key-from-file, got %q err=%v", got, err)
	}

	// 2. Systemd credential directory comes second.
	t.Setenv("GEMINI_API_KEY_FILE", "")
	got, err = ResolveGeminiAPIKey()
	if err != nil || got != "key-from-cred" {
		t.Fatalf("expected key-from-cred, got %q err=%v", got, err)
	}

	// 3. Plain env var comes third.
	t.Setenv("CREDENTIALS_DIRECTORY", "")
	got, err = ResolveGeminiAPIKey()
	if err != nil || got != "key-from-env" {
		t.Fatalf("expected key-from-env, got %q err=%v", got, err)
	}

	// 4. Error when none is set.
	t.Setenv("GEMINI_API_KEY", "")
	if _, err := ResolveGeminiAPIKey(); err == nil {
		t.Fatal("expected error when no key source is configured")
	}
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedAPIKey = r.Header.Get("x-goog-api-key")
		capturedQuery = r.URL.RawQuery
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
	if err != nil {
		t.Fatal(err)
	}

	out, err := provider.SearchTopic(context.Background(), TopicSearchRequest{
		DomainName: "Veille Tech",
		TopicID:    "secu",
		TopicName:  "Sécurité informatique",
		Date:       "2026-12-16",
		Language:   "fr",
		MaxStories: 5,
		Model:      "gemini-4-hydrogen",
	})
	if err != nil {
		t.Fatalf("SearchTopic failed: %v", err)
	}

	if capturedAPIKey != "test-secret-key" {
		t.Fatalf("expected x-goog-api-key header, got %q", capturedAPIKey)
	}
	if capturedQuery != "" {
		t.Fatalf("API key must not be sent in query string, got %q", capturedQuery)
	}
	if len(out.Candidates) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(out.Candidates))
	}
	if !reflect.DeepEqual(out.Candidates[0].SourceIndices, []int{0, 1}) {
		t.Fatalf("story 0 source indices mismatch: got %v want [0 1]", out.Candidates[0].SourceIndices)
	}
	if !reflect.DeepEqual(out.Candidates[1].SourceIndices, []int{2, 3}) {
		t.Fatalf("story 1 source indices mismatch: got %v want [2 3]", out.Candidates[1].SourceIndices)
	}
	if !reflect.DeepEqual(out.Candidates[0].Tags, []string{"cve", "iis"}) {
		t.Fatalf("expected lowercased tags, got %v", out.Candidates[0].Tags)
	}
	if out.Usage.TotalTokens != 1600 || out.Usage.SearchQueries != 2 {
		t.Fatalf("unexpected usage: %+v", out.Usage)
	}
}
