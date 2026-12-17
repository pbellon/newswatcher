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

// CandidateStory is a single story extracted during a per-topic search pass.
// SourceIndices maps into TopicSearchResponse.RawSources without asking the LLM to copy URLs.
type CandidateStory struct {
	Title         string
	Hook          string
	Summary       string
	WhyItMatters  string
	Tags          []string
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

// TopicSearchResponse holds extracted candidates and all raw grounding sources for one topic.
type TopicSearchResponse struct {
	Candidates    []CandidateStory
	RawSources    []GroundedSource
	SearchQueries []string
	Usage         TokenUsage
	ModelUsed     string
}

// IndexedCandidate is passed to the editorial synthesis pass with a stable numeric ID.
type IndexedCandidate struct {
	ID            int      `json:"id"`
	Topic         string   `json:"topic"`
	Title         string   `json:"title"`
	Hook          string   `json:"hook"`
	Summary       string   `json:"summary"`
	WhyItMatters  string   `json:"why_it_matters"`
	Tags          []string `json:"tags"`
	SourceDomains []string `json:"source_domains"`
}

// SynthesizedStory is one final curated story linked back to input candidates by ID.
type SynthesizedStory struct {
	CandidateIDs []int
	Topic        string
	Importance   string
	Rank         int
	Title        string
	Hook         string
	Summary      string
	WhyItMatters string
	Tags         []string
}

// SynthesisRequest configures the final cross-topic deduplication and ranking pass.
type SynthesisRequest struct {
	DomainName          string
	Date                string
	Language            string
	EditorialProfile    string
	ValidTopicIDs       []string
	ExcludedTopTopicIDs []string
	TopicPriorityOrder  []string
	RecentTitles        []db.RecentStory
	Candidates          []IndexedCandidate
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
