package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

// GeminiOptions configures the direct Gemini API provider.
type GeminiOptions struct {
	APIKey        string
	BaseURL       string
	ThinkingLevel string
	HTTPClient    *http.Client
}

// GeminiProvider calls the Google Gemini generateContent REST API directly with
// native Google Search Grounding and strict JSON response schemas.
type GeminiProvider struct {
	apiKey        string
	baseURL       string
	thinkingLevel string
	httpClient    *http.Client
}

// NewGeminiProvider builds a validated GeminiProvider.
func NewGeminiProvider(opts GeminiOptions) (*GeminiProvider, error) {
	key := strings.TrimSpace(opts.APIKey)
	if key == "" {
		return nil, errors.New("gemini provider: API key is required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}
	return &GeminiProvider{
		apiKey:        key,
		baseURL:       baseURL,
		thinkingLevel: strings.ToUpper(strings.TrimSpace(opts.ThinkingLevel)),
		httpClient:    client,
	}, nil
}

// Name returns the provider identifier.
func (g *GeminiProvider) Name() string {
	return "gemini"
}

// --- Wire payloads ---

type geminiRequest struct {
	SystemInstruction *geminiContent          `json:"systemInstruction,omitempty"`
	Contents          []geminiContent         `json:"contents"`
	Tools             []geminiTool            `json:"tools,omitempty"`
	GenerationConfig  *geminiGenerationConfig `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text    string `json:"text,omitempty"`
	Thought bool   `json:"thought,omitempty"`
}

type geminiTool struct {
	GoogleSearch *struct{} `json:"google_search,omitempty"`
}

type geminiGenerationConfig struct {
	ResponseMimeType string                `json:"responseMimeType,omitempty"`
	ResponseSchema   map[string]any        `json:"responseSchema,omitempty"`
	ThinkingConfig   *geminiThinkingConfig `json:"thinkingConfig,omitempty"`
}

type geminiThinkingConfig struct {
	ThinkingLevel string `json:"thinkingLevel,omitempty"`
}

type geminiResponse struct {
	Candidates    []geminiCandidate `json:"candidates"`
	UsageMetadata geminiUsage       `json:"usageMetadata"`
	ModelVersion  string            `json:"modelVersion"`
	Error         *geminiAPIError   `json:"error,omitempty"`
}

type geminiAPIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

type geminiCandidate struct {
	Content           geminiContent        `json:"content"`
	FinishReason      string               `json:"finishReason"`
	GroundingMetadata *geminiGroundingMeta `json:"groundingMetadata,omitempty"`
}

type geminiGroundingMeta struct {
	WebSearchQueries  []string                 `json:"webSearchQueries"`
	GroundingChunks   []geminiGroundingChunk   `json:"groundingChunks"`
	GroundingSupports []geminiGroundingSupport `json:"groundingSupports"`
}

type geminiGroundingChunk struct {
	Web *struct {
		URI   string `json:"uri"`
		Title string `json:"title"`
	} `json:"web,omitempty"`
}

type geminiGroundingSupport struct {
	Segment               geminiSegment `json:"segment"`
	GroundingChunkIndices []int         `json:"groundingChunkIndices"`
}

type geminiSegment struct {
	PartIndex  *int   `json:"partIndex,omitempty"`
	StartIndex int    `json:"startIndex"`
	EndIndex   int    `json:"endIndex"`
	Text       string `json:"text"`
}

type geminiUsage struct {
	PromptTokenCount        int `json:"promptTokenCount"`
	ToolUsePromptTokenCount int `json:"toolUsePromptTokenCount"`
	CandidatesTokenCount    int `json:"candidatesTokenCount"`
	ThoughtsTokenCount      int `json:"thoughtsTokenCount"`
	TotalTokenCount         int `json:"totalTokenCount"`
}

// SearchTopic runs a grounded Google Search pass in plain text (without structured-output
// schema constraints, which can suppress groundingMetadata in Gemini) and returns the raw
// research notes alongside UTF-8 grounding supports and redirect source URIs.
func (g *GeminiProvider) SearchTopic(ctx context.Context, req TopicSearchRequest) (*TopicSearchResponse, error) {
	if req.Model == "" {
		return nil, errors.New("gemini SearchTopic: model is required")
	}
	maxStories := req.MaxStories
	if maxStories <= 0 {
		maxStories = 6
	}

	baseUserPrompt := buildTopicUserPrompt(req, maxStories)
	payload := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: buildTopicSystemPrompt(req.EditorialProfile, req.Language)}},
		},
		Contents: []geminiContent{{
			Role:  "user",
			Parts: []geminiPart{{Text: baseUserPrompt}},
		}},
		Tools: []geminiTool{{GoogleSearch: &struct{}{}}},
	}
	if g.thinkingLevel != "" {
		payload.GenerationConfig = &geminiGenerationConfig{
			ThinkingConfig: &geminiThinkingConfig{
				ThinkingLevel: g.thinkingLevel,
			},
		}
	}

	var totalUsage TokenUsage
	var out *TopicSearchResponse
	retrySuffix := ""

	for attempt := 1; attempt <= 2; attempt++ {
		if attempt == 2 {
			payload.Contents[0].Parts[0].Text = baseUserPrompt + retrySuffix
		}

		resp, err := g.generateContent(ctx, req.Model, payload)
		if err != nil {
			return nil, fmt.Errorf("gemini SearchTopic(%s): %w", req.TopicID, err)
		}

		rawText, partOffsets, cand, err := extractPrimaryCandidateText(resp)
		if err != nil {
			return nil, fmt.Errorf("gemini SearchTopic(%s): %w", req.TopicID, err)
		}

		var rawSources []GroundedSource
		var supports []GroundingSupport
		var queries []string
		validSourceCount := 0
		if cand.GroundingMetadata != nil {
			queries = cand.GroundingMetadata.WebSearchQueries
			for _, ch := range cand.GroundingMetadata.GroundingChunks {
				if ch.Web != nil && strings.TrimSpace(ch.Web.URI) != "" {
					validSourceCount++
					rawSources = append(rawSources, GroundedSource{
						Title: strings.TrimSpace(ch.Web.Title),
						URI:   strings.TrimSpace(ch.Web.URI),
					})
				} else {
					// Preserve index alignment with groundingChunkIndices.
					rawSources = append(rawSources, GroundedSource{})
				}
			}
			supports = extractGroundingSupports(rawText, partOffsets, cand.GroundingMetadata.GroundingSupports, len(rawSources))
		}

		notes := rawText
		if isNoStoriesNotes(notes) {
			notes = ""
			supports = nil
		}

		modelUsed := resp.ModelVersion
		if modelUsed == "" {
			modelUsed = req.Model
		}
		totalUsage.Add(TokenUsage{
			PromptTokens:    resp.UsageMetadata.PromptTokenCount,
			CandidateTokens: resp.UsageMetadata.CandidatesTokenCount,
			ThoughtTokens:   resp.UsageMetadata.ThoughtsTokenCount,
			TotalTokens:     resp.UsageMetadata.TotalTokenCount,
			SearchQueries:   len(queries),
		})

		out = &TopicSearchResponse{
			Notes:         notes,
			Supports:      supports,
			RawSources:    rawSources,
			SearchQueries: queries,
			Usage:         totalUsage,
			ModelUsed:     modelUsed,
		}

		if notes == "" {
			if validSourceCount > 0 || len(queries) > 0 {
				return out, nil
			}
			retrySuffix = "\n\nIMPORTANT: You ran zero web searches on the first attempt. You MUST use the google_search tool to verify whether notable recent developments exist before concluding NONE."
			continue
		}
		if validSourceCount > 0 {
			return out, nil
		}
		retrySuffix = "\n\nIMPORTANT: Your previous response returned zero grounded web sources. You MUST use the google_search tool and directly ground every reported story in live web search results."
	}
	return out, nil
}

// SynthesizeEdition runs the cross-topic deduplication, editorial formatting, and ranking pass.
func (g *GeminiProvider) SynthesizeEdition(ctx context.Context, req SynthesisRequest) (*SynthesisResponse, error) {
	if req.Model == "" {
		return nil, errors.New("gemini SynthesizeEdition: model is required")
	}
	if len(req.TopicNotes) == 0 {
		return &SynthesisResponse{ModelUsed: req.Model}, nil
	}

	payload := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: buildSynthesisSystemPrompt(req.EditorialProfile, req.Language, req.TopCount)}},
		},
		Contents: []geminiContent{{
			Role:  "user",
			Parts: []geminiPart{{Text: buildSynthesisUserPrompt(req)}},
		}},
		GenerationConfig: &geminiGenerationConfig{
			ResponseMimeType: "application/json",
			ResponseSchema:   synthesisSchema(req.ValidTopicIDs),
		},
	}
	if g.thinkingLevel != "" {
		payload.GenerationConfig.ThinkingConfig = &geminiThinkingConfig{
			ThinkingLevel: "LOW",
		}
	}

	resp, err := g.generateContent(ctx, req.Model, payload)
	if err != nil {
		return nil, fmt.Errorf("gemini SynthesizeEdition: %w", err)
	}

	rawText, _, _, err := extractPrimaryCandidateText(resp)
	if err != nil {
		return nil, fmt.Errorf("gemini SynthesizeEdition: %w", err)
	}

	var parsed struct {
		Stories []struct {
			SourceIDs    []int    `json:"source_ids"`
			Topic        string   `json:"topic"`
			Importance   string   `json:"importance"`
			Rank         int      `json:"rank"`
			Title        string   `json:"title"`
			Hook         string   `json:"hook"`
			Summary      string   `json:"summary"`
			WhyItMatters string   `json:"why_it_matters"`
			Tags         []string `json:"tags"`
		} `json:"stories"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(rawText)), &parsed); err != nil {
		return nil, fmt.Errorf("gemini SynthesizeEdition parse JSON: %w", err)
	}

	stories := make([]SynthesizedStory, 0, len(parsed.Stories))
	for _, s := range parsed.Stories {
		stories = append(stories, SynthesizedStory{
			SourceIDs:    s.SourceIDs,
			Topic:        strings.TrimSpace(s.Topic),
			Importance:   strings.TrimSpace(s.Importance),
			Rank:         s.Rank,
			Title:        strings.TrimSpace(s.Title),
			Hook:         strings.TrimSpace(s.Hook),
			Summary:      strings.TrimSpace(s.Summary),
			WhyItMatters: strings.TrimSpace(s.WhyItMatters),
			Tags:         cleanTags(s.Tags),
		})
	}

	modelUsed := resp.ModelVersion
	if modelUsed == "" {
		modelUsed = req.Model
	}

	return &SynthesisResponse{
		Stories: stories,
		Usage: TokenUsage{
			PromptTokens:    resp.UsageMetadata.PromptTokenCount,
			CandidateTokens: resp.UsageMetadata.CandidatesTokenCount,
			ThoughtTokens:   resp.UsageMetadata.ThoughtsTokenCount,
			TotalTokens:     resp.UsageMetadata.TotalTokenCount,
		},
		ModelUsed: modelUsed,
	}, nil
}

func (g *GeminiProvider) generateContent(ctx context.Context, model string, payload geminiRequest) (*geminiResponse, error) {
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/models/%s:generateContent", g.baseURL, url.PathEscape(model))
	var lastErr error
	const maxAttempts = 3

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("build HTTP request: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", g.apiKey)

		httpResp, err := g.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("HTTP request failed: %w", err)
			if attempt < maxAttempts && ctx.Err() == nil {
				sleepWithContext(ctx, time.Duration(attempt)*2*time.Second)
				continue
			}
			return nil, lastErr
		}

		respBytes, readErr := io.ReadAll(io.LimitReader(httpResp.Body, 8<<20))
		_ = httpResp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("read response body: %w", readErr)
			if attempt < maxAttempts && ctx.Err() == nil {
				sleepWithContext(ctx, time.Duration(attempt)*2*time.Second)
				continue
			}
			return nil, lastErr
		}

		if httpResp.StatusCode == http.StatusTooManyRequests || httpResp.StatusCode >= 500 {
			lastErr = fmt.Errorf("HTTP %d from Gemini API: %s", httpResp.StatusCode, truncateForErr(respBytes))
			if attempt < maxAttempts && ctx.Err() == nil {
				sleepWithContext(ctx, time.Duration(attempt*attempt)*2*time.Second)
				continue
			}
			return nil, lastErr
		}

		if httpResp.StatusCode < 200 || httpResp.StatusCode >= 300 {
			return nil, fmt.Errorf("HTTP %d from Gemini API: %s", httpResp.StatusCode, truncateForErr(respBytes))
		}

		var decoded geminiResponse
		if err := json.Unmarshal(respBytes, &decoded); err != nil {
			return nil, fmt.Errorf("decode Gemini API response: %w", err)
		}
		if decoded.Error != nil {
			return nil, fmt.Errorf("Gemini API error (%d %s): %s", decoded.Error.Code, decoded.Error.Status, decoded.Error.Message)
		}
		return &decoded, nil
	}
	return nil, lastErr
}

// extractPrimaryCandidateText concatenates all non-thought text parts while preserving exact
// raw byte offsets (without trimming leading whitespace) and recording each part's byte offset
// for groundingSupports.segment.partIndex alignment.
func extractPrimaryCandidateText(resp *geminiResponse) (string, map[int]int, *geminiCandidate, error) {
	if len(resp.Candidates) == 0 {
		return "", nil, nil, errors.New("empty candidates list")
	}
	cand := &resp.Candidates[0]
	var b strings.Builder
	partOffsets := make(map[int]int)
	for idx, p := range cand.Content.Parts {
		if p.Thought || p.Text == "" {
			continue
		}
		partOffsets[idx] = b.Len()
		b.WriteString(p.Text)
	}
	text := b.String()
	if strings.TrimSpace(text) == "" {
		return "", nil, nil, fmt.Errorf("empty candidate text (finishReason=%q)", cand.FinishReason)
	}
	return text, partOffsets, cand, nil
}

// extractGroundingSupports normalizes Gemini's UTF-8 byte-offset groundingSupports into
// provider-level GroundingSupport spans anchored into rawText.
func extractGroundingSupports(
	rawText string,
	partOffsets map[int]int,
	supports []geminiGroundingSupport,
	chunkCount int,
) []GroundingSupport {
	if rawText == "" || len(supports) == 0 || chunkCount == 0 {
		return nil
	}

	out := make([]GroundingSupport, 0, len(supports))
	for _, sup := range supports {
		offset := 0
		if sup.Segment.PartIndex != nil {
			if off, ok := partOffsets[*sup.Segment.PartIndex]; ok {
				offset = off
			}
		}

		startIdx := sup.Segment.StartIndex
		endIdx := sup.Segment.EndIndex
		if endIdx > 0 {
			startIdx += offset
			endIdx += offset
		} else if sup.Segment.Text != "" {
			if pos := strings.Index(rawText, sup.Segment.Text); pos >= 0 {
				startIdx = pos
				endIdx = pos + len(sup.Segment.Text)
			}
		}
		if endIdx <= 0 {
			continue
		}

		var valid []int
		seen := make(map[int]struct{}, len(sup.GroundingChunkIndices))
		for _, chunkIdx := range sup.GroundingChunkIndices {
			if chunkIdx < 0 || chunkIdx >= chunkCount {
				continue
			}
			if _, dup := seen[chunkIdx]; dup {
				continue
			}
			seen[chunkIdx] = struct{}{}
			valid = append(valid, chunkIdx)
		}
		if len(valid) == 0 {
			continue
		}

		out = append(out, GroundingSupport{
			StartIndex:    startIdx,
			EndIndex:      endIdx,
			Text:          sup.Segment.Text,
			SourceIndices: valid,
		})
	}
	return out
}

func synthesisSchema(validTopics []string) map[string]any {
	topicProp := map[string]any{"type": "STRING"}
	if len(validTopics) > 0 {
		topicProp["enum"] = validTopics
	}
	return map[string]any{
		"type": "OBJECT",
		"properties": map[string]any{
			"stories": map[string]any{
				"type": "ARRAY",
				"items": map[string]any{
					"type": "OBJECT",
					"properties": map[string]any{
						"source_ids": map[string]any{
							"type":  "ARRAY",
							"items": map[string]any{"type": "INTEGER"},
						},
						"topic": topicProp,
						"importance": map[string]any{
							"type": "STRING",
							"enum": []string{"top", "standard", "brief"},
						},
						"rank":           map[string]any{"type": "INTEGER"},
						"title":          map[string]any{"type": "STRING"},
						"hook":           map[string]any{"type": "STRING"},
						"summary":        map[string]any{"type": "STRING"},
						"why_it_matters": map[string]any{"type": "STRING"},
						"tags": map[string]any{
							"type":  "ARRAY",
							"items": map[string]any{"type": "STRING"},
						},
					},
					"required": []string{
						"source_ids", "topic", "importance", "rank",
						"title", "hook", "summary", "why_it_matters", "tags",
					},
				},
			},
		},
		"required": []string{"stories"},
	}
}

func cleanTags(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, t := range in {
		tag := strings.ToLower(strings.TrimSpace(t))
		if tag == "" {
			continue
		}
		if _, dup := seen[tag]; dup {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func truncateForErr(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 400 {
		return s[:400] + "..."
	}
	return s
}

func sleepWithContext(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
