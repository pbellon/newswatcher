package llm

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"newswatcher/internal/db"
)

// Provider abstracts LLM search and editorial synthesis so additional backends
// (OpenRouter, local models, hybrid RSS curators) can be added without changing
// the pipeline, database, or API.
type Provider interface {
	Name() string
	SearchTopic(ctx context.Context, req TopicSearchRequest) (*TopicSearchResponse, error)
	SynthesizeEdition(ctx context.Context, req SynthesisRequest) (*SynthesisResponse, error)
}

// TokenUsage tracks aggregate LLM token and search query consumption.
type TokenUsage struct {
	PromptTokens    int `json:"prompt_tokens"`
	CandidateTokens int `json:"candidate_tokens"`
	ThoughtTokens   int `json:"thought_tokens"`
	TotalTokens     int `json:"total_tokens"`
	SearchQueries   int `json:"search_queries"`
}

// Add accumulates another TokenUsage into u.
func (u *TokenUsage) Add(other TokenUsage) {
	u.PromptTokens += other.PromptTokens
	u.CandidateTokens += other.CandidateTokens
	u.ThoughtTokens += other.ThoughtTokens
	u.TotalTokens += other.TotalTokens
	u.SearchQueries += other.SearchQueries
}

// GroundedSource is a raw web reference returned by a provider's grounding metadata.
type GroundedSource struct {
	Title string
	URI   string
}

// GroundingSupport links a UTF-8 byte segment of topic research notes to indices in RawSources.
type GroundingSupport struct {
	StartIndex    int
	EndIndex      int
	Text          string
	SourceIndices []int
}

// TopicSearchRequest configures a grounded search pass for one topic.
type TopicSearchRequest struct {
	DomainName       string
	TopicID          string
	TopicName        string
	TopicDescription string
	TopicGuidelines  []string
	Date             string
	Language         string
	EditorialProfile string
	RecentTitles     []db.RecentStory
	MaxStories       int
	Model            string
}

// TopicSearchResponse holds free-form grounded research notes and raw grounding metadata for one topic.
type TopicSearchResponse struct {
	Notes         string
	Supports      []GroundingSupport
	RawSources    []GroundedSource
	SearchQueries []string
	Usage         TokenUsage
	ModelUsed     string
}

// TopicNotes bundles one topic's citation-annotated research notes for the synthesis pass.
type TopicNotes struct {
	TopicID    string
	TopicName  string
	MaxStories int
	Notes      string
	SourceIDs  []int
}

// IndexedSource is a compact source legend entry passed to synthesis (never includes raw URLs).
type IndexedSource struct {
	ID     int
	Domain string
	Title  string
}

// SynthesizedStory is one final curated story linked back to verified global source IDs.
type SynthesizedStory struct {
	SourceIDs    []int
	Topic        string
	Importance   string
	Rank         int
	Title        string
	Hook         string
	Summary      string
	WhyItMatters string
	Tags         []string
}

// SynthesisRequest configures the final cross-topic deduplication, formatting, and ranking pass.
type SynthesisRequest struct {
	DomainName          string
	Date                string
	Language            string
	EditorialProfile    string
	ValidTopicIDs       []string
	ExcludedTopTopicIDs []string
	TopicPriorityOrder  []string
	RecentTitles        []db.RecentStory
	TopicNotes          []TopicNotes
	Sources             []IndexedSource
	TopCount            int
	Model               string
}

// SynthesisResponse holds the final ordered stories for an edition.
type SynthesisResponse struct {
	Stories   []SynthesizedStory
	Usage     TokenUsage
	ModelUsed string
}

// ResolveGeminiAPIKey resolves the Gemini API key following Newswatcher's precedence:
//  1. GEMINI_API_KEY_FILE
//  2. $CREDENTIALS_DIRECTORY/gemini-api-key (systemd LoadCredential)
//  3. GEMINI_API_KEY
func ResolveGeminiAPIKey() (string, error) {
	return ResolveAPIKey("GEMINI_API_KEY", "GEMINI_API_KEY_FILE", "gemini-api-key")
}

// ResolveAPIKey reads an API key from a configured secret file, systemd credential, or env var.
// Error messages never contain secret values.
func ResolveAPIKey(envVar, fileEnvVar, credentialName string) (string, error) {
	if path := strings.TrimSpace(os.Getenv(fileEnvVar)); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s (%q): %w", fileEnvVar, path, err)
		}
		key := strings.TrimSpace(string(raw))
		if key == "" {
			return "", fmt.Errorf("%s (%q) is empty", fileEnvVar, path)
		}
		return key, nil
	}

	if credDir := strings.TrimSpace(os.Getenv("CREDENTIALS_DIRECTORY")); credDir != "" && credentialName != "" {
		credPath := filepath.Join(credDir, credentialName)
		raw, err := os.ReadFile(credPath)
		if err == nil {
			key := strings.TrimSpace(string(raw))
			if key == "" {
				return "", fmt.Errorf("systemd credential %q is empty", credPath)
			}
			return key, nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("read systemd credential %q: %w", credPath, err)
		}
	}

	if key := strings.TrimSpace(os.Getenv(envVar)); key != "" {
		return key, nil
	}

	return "", fmt.Errorf(
		"API key not configured: set %s, systemd LoadCredential %q, or %s",
		fileEnvVar, credentialName, envVar,
	)
}
