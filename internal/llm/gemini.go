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

	"newswatcher/internal/db"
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
	SystemInstruction *geminiContent         `json:"systemInstruction,omitempty"`
	Contents          []geminiContent        `json:"contents"`
	Tools             []geminiTool           `json:"tools,omitempty"`
	GenerationConfig  geminiGenerationConfig `json:"generationConfig"`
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
	Temperature      *float64              `json:"temperature,omitempty"`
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
	StartIndex int    `json:"startIndex"`
	EndIndex   int    `json:"endIndex"`
	Text       string `json:"text"`
}

type geminiUsage struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

// SearchTopic runs a grounded Google Search pass for a single topic and maps
// groundingMetadata.groundingSupports back to each extracted candidate story.
func (g *GeminiProvider) SearchTopic(ctx context.Context, req TopicSearchRequest) (*TopicSearchResponse, error) {
	if req.Model == "" {
		return nil, errors.New("gemini SearchTopic: model is required")
	}
	maxStories := req.MaxStories
	if maxStories <= 0 {
		maxStories = 6
	}

	payload := geminiRequest{
		SystemInstruction: &geminiContent{
			Parts: []geminiPart{{Text: buildTopicSystemPrompt(req.EditorialProfile, req.Language)}},
		},
		Contents: []geminiContent{{
			Role:  "user",
			Parts: []geminiPart{{Text: buildTopicUserPrompt(req, maxStories)}},
		}},
		Tools: []geminiTool{{GoogleSearch: &struct{}{}}},
		GenerationConfig: geminiGenerationConfig{
			ResponseMimeType: "application/json",
			ResponseSchema:   topicSearchSchema(),
		},
	}
	if g.thinkingLevel != "" {
		payload.GenerationConfig.ThinkingConfig = &geminiThinkingConfig{
			ThinkingLevel: g.thinkingLevel,
		}
	}

	var totalUsage TokenUsage
	var out *TopicSearchResponse
	for attempt := 1; attempt <= 2; attempt++ {
		if attempt == 2 {
			payload.Contents[0].Parts[0].Text += "\n\nIMPORTANT: You ran zero web searches on the first attempt. You MUST use the google_search tool to source and verify every news item."
		}

		resp, err := g.generateContent(ctx, req.Model, payload)
		if err != nil {
			return nil, fmt.Errorf("gemini SearchTopic(%s): %w", req.TopicID, err)
		}

		rawJSON, cand, err := extractPrimaryCandidateJSON(resp)
		if err != nil {
			return nil, fmt.Errorf("gemini SearchTopic(%s): %w", req.TopicID, err)
		}

		stories, spans, err := parseCandidateStoriesWithSpans([]byte(rawJSON))
		if err != nil {
			return nil, fmt.Errorf("gemini SearchTopic(%s) parse JSON: %w", req.TopicID, err)
		}

		var rawSources []GroundedSource
		var queries []string
		if cand.GroundingMetadata != nil {
			queries = cand.GroundingMetadata.WebSearchQueries
			for _, ch := range cand.GroundingMetadata.GroundingChunks {
				if ch.Web != nil && strings.TrimSpace(ch.Web.URI) != "" {
					rawSources = append(rawSources, GroundedSource{
						Title: strings.TrimSpace(ch.Web.Title),
						URI:   strings.TrimSpace(ch.Web.URI),
					})
				} else {
					// Preserve index alignment with groundingChunkIndices.
					rawSources = append(rawSources, GroundedSource{})
				}
			}
			assignGroundingSources(stories, spans, []byte(rawJSON), cand.GroundingMetadata.GroundingSupports, len(rawSources))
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
			Candidates:    stories,
			RawSources:    rawSources,
			SearchQueries: queries,
			Usage:         totalUsage,
			ModelUsed:     modelUsed,
		}
		if len(rawSources) > 0 || len(queries) > 0 {
			return out, nil
		}
	}
	return out, nil
}

// SynthesizeEdition runs the cross-topic deduplication and editorial ranking pass.
func (g *GeminiProvider) SynthesizeEdition(ctx context.Context, req SynthesisRequest) (*SynthesisResponse, error) {
	if req.Model == "" {
		return nil, errors.New("gemini SynthesizeEdition: model is required")
	}
	if len(req.Candidates) == 0 {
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
		GenerationConfig: geminiGenerationConfig{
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

	rawJSON, _, err := extractPrimaryCandidateJSON(resp)
	if err != nil {
		return nil, fmt.Errorf("gemini SynthesizeEdition: %w", err)
	}

	var parsed struct {
		Stories []struct {
			CandidateIDs []int    `json:"candidate_ids"`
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
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		return nil, fmt.Errorf("gemini SynthesizeEdition parse JSON: %w", err)
	}

	stories := make([]SynthesizedStory, 0, len(parsed.Stories))
	for _, s := range parsed.Stories {
		stories = append(stories, SynthesizedStory{
			CandidateIDs: s.CandidateIDs,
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

func extractPrimaryCandidateJSON(resp *geminiResponse) (string, *geminiCandidate, error) {
	if len(resp.Candidates) == 0 {
		return "", nil, errors.New("empty candidates list")
	}
	cand := &resp.Candidates[0]
	var parts []string
	for _, p := range cand.Content.Parts {
		if p.Thought {
			continue
		}
		if strings.TrimSpace(p.Text) != "" {
			parts = append(parts, p.Text)
		}
	}
	text := strings.TrimSpace(strings.Join(parts, ""))
	if text == "" {
		return "", nil, fmt.Errorf("empty candidate text (finishReason=%q)", cand.FinishReason)
	}
	return text, cand, nil
}

type byteSpan struct {
	start int
	end   int
}

// parseCandidateStoriesWithSpans parses {"stories":[...]} while recording the exact
// UTF-8 byte offsets [start, end] of each story JSON object inside rawJSON.
func parseCandidateStoriesWithSpans(rawJSON []byte) ([]CandidateStory, []byteSpan, error) {
	dec := json.NewDecoder(bytes.NewReader(rawJSON))

	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, nil, fmt.Errorf("expected top-level JSON object, got %v", tok)
	}

	var stories []CandidateStory
	var spans []byteSpan

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, _ := keyTok.(string)
		if key != "stories" {
			var skip json.RawMessage
			if err := dec.Decode(&skip); err != nil {
				return nil, nil, err
			}
			continue
		}

		arrTok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		if delim, ok := arrTok.(json.Delim); !ok || delim != '[' {
			return nil, nil, fmt.Errorf("expected stories array, got %v", arrTok)
		}

		for dec.More() {
			start := skipWSAndComma(rawJSON, int(dec.InputOffset()))
			var item struct {
				Title        string   `json:"title"`
				Hook         string   `json:"hook"`
				Summary      string   `json:"summary"`
				WhyItMatters string   `json:"why_it_matters"`
				Tags         []string `json:"tags"`
			}
			if err := dec.Decode(&item); err != nil {
				return nil, nil, err
			}
			end := int(dec.InputOffset())
			stories = append(stories, CandidateStory{
				Title:        strings.TrimSpace(item.Title),
				Hook:         strings.TrimSpace(item.Hook),
				Summary:      strings.TrimSpace(item.Summary),
				WhyItMatters: strings.TrimSpace(item.WhyItMatters),
				Tags:         cleanTags(item.Tags),
			})
			spans = append(spans, byteSpan{start: start, end: end})
		}

		if _, err := dec.Token(); err != nil { // closing ']'
			return nil, nil, err
		}
	}

	return stories, spans, nil
}

func skipWSAndComma(b []byte, pos int) int {
	for pos < len(b) && (b[pos] == ' ' || b[pos] == '\t' || b[pos] == '\n' || b[pos] == '\r' || b[pos] == ',') {
		pos++
	}
	return pos
}

// assignGroundingSources maps Gemini's groundingSupports to each story using
// UTF-8 byte EndIndex. Empirically, Gemini's sentence splitter can leave StartIndex
// in a prior JSON element when minified JSON separates objects without periods,
// while EndIndex reliably anchors at the end of the grounded claim.
func assignGroundingSources(
	stories []CandidateStory,
	spans []byteSpan,
	rawJSON []byte,
	supports []geminiGroundingSupport,
	chunkCount int,
) {
	if len(stories) == 0 || len(supports) == 0 || chunkCount == 0 {
		return
	}

	seenPerStory := make([]map[int]struct{}, len(stories))
	for i := range stories {
		seenPerStory[i] = make(map[int]struct{})
	}

	for _, sup := range supports {
		endIdx := sup.Segment.EndIndex
		if endIdx <= 0 && sup.Segment.Text != "" {
			if pos := bytes.Index(rawJSON, []byte(sup.Segment.Text)); pos >= 0 {
				endIdx = pos + len(sup.Segment.Text)
			}
		}
		if endIdx <= 0 {
			continue
		}

		targetIdx := -1
		for i, sp := range spans {
			if endIdx > sp.start && endIdx <= sp.end {
				targetIdx = i
				break
			}
		}
		// Handle edge case where endIndex lands on the closing brace/comma immediately after a story.
		if targetIdx < 0 {
			for i, sp := range spans {
				if endIdx >= sp.start && endIdx <= sp.end+2 {
					targetIdx = i
					break
				}
			}
		}
		if targetIdx < 0 {
			continue
		}

		for _, chunkIdx := range sup.GroundingChunkIndices {
			if chunkIdx < 0 || chunkIdx >= chunkCount {
				continue
			}
			if _, dup := seenPerStory[targetIdx][chunkIdx]; dup {
				continue
			}
			seenPerStory[targetIdx][chunkIdx] = struct{}{}
			stories[targetIdx].SourceIndices = append(stories[targetIdx].SourceIndices, chunkIdx)
		}
	}
}

func buildTopicSystemPrompt(profile, language string) string {
	var b strings.Builder
	b.WriteString("You are the news collection and editorial extraction engine for Newswatcher.\n")
	if language != "" {
		fmt.Fprintf(&b, "Mandatory output language: %s.\n", language)
	}
	b.WriteString("You MUST use the Google Search tool to research and verify every recent news item (never answer solely from memory).\n")
	b.WriteString("Do NOT include any URLs in text fields (sources are attributed automatically via grounding metadata).\n")
	b.WriteString("Respond exclusively with valid JSON strictly matching the provided schema.\n")
	if strings.TrimSpace(profile) != "" {
		b.WriteString("\n--- EDITORIAL PROFILE ---\n")
		b.WriteString(profile)
		b.WriteString("\n")
	}
	return b.String()
}

func buildTopicUserPrompt(req TopicSearchRequest, maxStories int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Edition date: %s\n", req.Date)
	fmt.Fprintf(&b, "Domain: %s\n", req.DomainName)
	fmt.Fprintf(&b, "Target topic: %s (id: %s)\n", req.TopicName, req.TopicID)
	if req.TopicDescription != "" {
		fmt.Fprintf(&b, "Scope: %s\n", req.TopicDescription)
	}
	if len(req.TopicGuidelines) > 0 {
		b.WriteString("\nTopic-specific editorial guidelines:\n")
		for _, g := range req.TopicGuidelines {
			if trimmed := strings.TrimSpace(g); trimmed != "" {
				fmt.Fprintf(&b, "- %s\n", trimmed)
			}
		}
	}
	fmt.Fprintf(&b, "\nRun multiple targeted Google searches for notable developments from the last 24 to 48 hours on this topic, then extract up to %d distinct, verified, high-signal stories.\n", maxStories)
	b.WriteString("If fewer solid stories exist today, return only the ones genuinely worth reading (never pad with noise).\n")

	if len(req.RecentTitles) > 0 {
		b.WriteString("\nStories already covered in recent editions (skip unless there is a major new factual development):\n")
		for _, r := range req.RecentTitles {
			fmt.Fprintf(&b, "- [%s | %s] %s\n", r.Date, r.Topic, r.Title)
		}
	}
	return b.String()
}

func buildSynthesisSystemPrompt(profile, language string, topCount int) string {
	if topCount <= 0 {
		topCount = 3
	}
	var b strings.Builder
	b.WriteString("You are the managing editor of Newswatcher.\n")
	if language != "" {
		fmt.Fprintf(&b, "Mandatory output language: %s.\n", language)
	}
	fmt.Fprintf(&b, "Your mission: consolidate the per-topic candidate list into a cohesive, deduplicated daily edition with exactly %d stories ranked \"top\" (or fewer if total unique stories is smaller), and the remaining stories ranked \"standard\" or \"brief\".\n", topCount)
	b.WriteString("Strict rules:\n")
	b.WriteString("- Never invent any story absent from the provided candidates.\n")
	b.WriteString("- Each output story MUST reference the exact numeric IDs of its source candidate(s) in `candidate_ids` (for cross-topic duplicates, merge them and list all merged IDs).\n")
	b.WriteString("- Do NOT include any URLs in text fields.\n")
	b.WriteString("- Assign ascending integer `rank` values starting at 1 within each importance tier.\n")
	if strings.TrimSpace(profile) != "" {
		b.WriteString("\n--- EDITORIAL PROFILE ---\n")
		b.WriteString(profile)
		b.WriteString("\n")
	}
	return b.String()
}

func buildSynthesisUserPrompt(req SynthesisRequest) string {
	candJSON, _ := json.MarshalIndent(req.Candidates, "", "  ")
	var b strings.Builder
	fmt.Fprintf(&b, "Edition date: %s\n", req.Date)
	fmt.Fprintf(&b, "Domain: %s\n", req.DomainName)
	fmt.Fprintf(&b, "Valid topic IDs: %s\n", strings.Join(req.ValidTopicIDs, ", "))
	fmt.Fprintf(&b, "Target \"top\" story count: %d\n", req.TopCount)
	if len(req.ExcludedTopTopicIDs) > 0 {
		fmt.Fprintf(&b, "Topics excluded from \"top\" tier (MUST NEVER be ranked \"top\"; assign \"standard\" or \"brief\" only): %s\n", strings.Join(req.ExcludedTopTopicIDs, ", "))
	}
	if len(req.TopicPriorityOrder) > 0 {
		fmt.Fprintf(&b, "Topic priority for \"top\" selection (highest to lowest — strongly prefer higher-priority topics for \"top\"; lower-priority topics should only enter \"top\" for an exceptionally major event): %s\n", strings.Join(req.TopicPriorityOrder, " > "))
	}

	if len(req.RecentTitles) > 0 {
		b.WriteString("\nStories already covered recently (drop simple repeats with no major new development):\n")
		for _, r := range req.RecentTitles {
			fmt.Fprintf(&b, "- [%s | %s] %s\n", r.Date, r.Topic, r.Title)
		}
	}

	b.WriteString("\nCollected candidates (JSON):\n")
	b.Write(candJSON)
	b.WriteString("\n")
	return b.String()
}

func topicSearchSchema() map[string]any {
	return map[string]any{
		"type": "OBJECT",
		"properties": map[string]any{
			"stories": map[string]any{
				"type": "ARRAY",
				"items": map[string]any{
					"type": "OBJECT",
					"properties": map[string]any{
						"title":          map[string]any{"type": "STRING"},
						"hook":           map[string]any{"type": "STRING"},
						"summary":        map[string]any{"type": "STRING"},
						"why_it_matters": map[string]any{"type": "STRING"},
						"tags": map[string]any{
							"type":  "ARRAY",
							"items": map[string]any{"type": "STRING"},
						},
					},
					"required": []string{"title", "hook", "summary", "why_it_matters", "tags"},
				},
			},
		},
		"required": []string{"stories"},
	}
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
						"candidate_ids": map[string]any{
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
						"candidate_ids", "topic", "importance", "rank",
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

// Keep unused import check satisfied cleanly when db.RecentStory is referenced only via types.
var _ = db.RecentStory{}
