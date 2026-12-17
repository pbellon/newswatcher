package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"newswatcher/internal/config"
	"newswatcher/internal/db"
	"newswatcher/internal/llm"
)

// Runner orchestrates daily edition collection, URL resolution, editorial synthesis, and persistence.
type Runner struct {
	cfg      *config.Config
	profile  string
	store    *db.Store
	provider llm.Provider
	resolver *URLResolver
	logger   *slog.Logger
	nowFunc  func() time.Time
}

// RunnerOptions wires dependencies into Runner.
type RunnerOptions struct {
	Config   *config.Config
	Profile  string
	Store    *db.Store
	Provider llm.Provider
	Resolver *URLResolver
	Logger   *slog.Logger
	Now      func() time.Time
}

// NewRunner constructs a Runner with sensible defaults.
func NewRunner(opts RunnerOptions) (*Runner, error) {
	if opts.Config == nil {
		return nil, errors.New("pipeline: config is required")
	}
	if opts.Provider == nil {
		return nil, errors.New("pipeline: LLM provider is required")
	}
	resolver := opts.Resolver
	if resolver == nil {
		resolver = NewURLResolver(time.Duration(opts.Config.Pipeline.URLResolveTimeoutSeconds) * time.Second)
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Runner{
		cfg:      opts.Config,
		profile:  opts.Profile,
		store:    opts.Store,
		provider: opts.Provider,
		resolver: resolver,
		logger:   logger,
		nowFunc:  nowFn,
	}, nil
}

// RunOptions controls a single pipeline execution.
type RunOptions struct {
	Domain string
	Date   string   // YYYY-MM-DD; defaults to today in configured timezone
	Topics []string // optional subset of topic IDs
	DryRun bool
}

// RunResult summarizes the outcome of a pipeline run.
type RunResult struct {
	Domain           string          `json:"domain"`
	Date             string          `json:"date"`
	Status           string          `json:"status"`
	DryRun           bool            `json:"dry_run"`
	EditionID        int64           `json:"edition_id,omitempty"`
	ModelUsed        string          `json:"model_used"`
	RawItemsCount    int             `json:"raw_items_count"`
	URLResolveErrors int             `json:"url_resolve_errors"`
	Stories          []db.StoryInput `json:"stories"`
	Usage            llm.TokenUsage  `json:"usage"`
	Duration         time.Duration   `json:"duration"`
	Errors           []string        `json:"errors,omitempty"`
}

// Run executes the full daily briefing pipeline for one domain and date.
func (r *Runner) Run(ctx context.Context, opts RunOptions) (*RunResult, error) {
	startedAt := r.nowFunc().UTC()

	domainID, domCfg, err := r.cfg.Domain(opts.Domain)
	if err != nil {
		return nil, err
	}

	loc, err := r.cfg.Location()
	if err != nil {
		return nil, err
	}
	editionDate := strings.TrimSpace(opts.Date)
	if editionDate == "" {
		editionDate = startedAt.In(loc).Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", editionDate); err != nil {
		return nil, fmt.Errorf("invalid date %q (expected YYYY-MM-DD): %w", editionDate, err)
	}

	topics, err := selectTopics(domCfg.Topics, opts.Topics)
	if err != nil {
		return nil, err
	}

	var recentTitles []db.RecentStory
	if r.store != nil {
		recentTitles, err = r.store.RecentStoryTitles(ctx, domainID, editionDate, r.cfg.Pipeline.DedupLookbackDays)
		if err != nil {
			return nil, fmt.Errorf("load recent story titles: %w", err)
		}
	}

	r.logger.Info("starting newswatcher run",
		"domain", domainID,
		"date", editionDate,
		"topics", len(topics),
		"recent_titles", len(recentTitles),
		"dry_run", opts.DryRun,
	)

	// Pass 1: Grounded search per topic (bounded concurrency, deterministic output order).
	type topicOutcome struct {
		topic config.TopicConfig
		resp  *llm.TopicSearchResponse
		err   error
	}
	outcomes := make([]topicOutcome, len(topics))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 3)

	for i, topic := range topics {
		i, topic := i, topic
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			r.logger.Info("searching topic", "topic", topic.ID, "model", r.cfg.LLM.Model)
			resp, err := r.provider.SearchTopic(ctx, llm.TopicSearchRequest{
				DomainName:       domCfg.Name,
				TopicID:          topic.ID,
				TopicName:        topic.Name,
				TopicDescription: topic.Description,
				TopicGuidelines:  topic.Guidelines,
				Date:             editionDate,
				Language:         domCfg.Language,
				EditorialProfile: r.profile,
				RecentTitles:     recentTitles,
				MaxStories:       topic.EffectiveMaxStories(r.cfg.Pipeline.MaxStoriesPerTopic),
				Model:            r.cfg.LLM.Model,
			})
			outcomes[i] = topicOutcome{topic: topic, resp: resp, err: err}
		}()
	}
	wg.Wait()

	var totalUsage llm.TokenUsage
	var runErrors []string
	var rawURIs []string
	succeededTopics := 0
	modelUsed := r.cfg.LLM.Model

	for _, oc := range outcomes {
		if oc.err != nil {
			msg := fmt.Sprintf("topic %s: %v", oc.topic.ID, oc.err)
			r.logger.Error("topic search failed", "topic", oc.topic.ID, "err", oc.err)
			runErrors = append(runErrors, msg)
			continue
		}
		succeededTopics++
		totalUsage.Add(oc.resp.Usage)
		if oc.resp.ModelUsed != "" {
			modelUsed = oc.resp.ModelUsed
		}
		for _, src := range oc.resp.RawSources {
			if src.URI != "" {
				rawURIs = append(rawURIs, src.URI)
			}
		}
		r.logger.Info("topic search complete",
			"topic", oc.topic.ID,
			"candidates", len(oc.resp.Candidates),
			"raw_sources", len(oc.resp.RawSources),
			"queries", len(oc.resp.SearchQueries),
		)
	}

	if succeededTopics == 0 {
		errSummary := strings.Join(runErrors, "; ")
		r.recordErrorLog(ctx, opts.DryRun, domainID, startedAt, modelUsed, totalUsage, errSummary)
		return nil, fmt.Errorf("all topic searches failed: %s", errSummary)
	}

	// Pass 2: Resolve all grounding redirect URIs to clean canonical URLs (1-hop Location header).
	resolvedByURI, resolveFailures := r.resolver.ResolveBatch(ctx, rawURIs, r.cfg.Pipeline.URLResolveConcurrency)
	if resolveFailures > 0 {
		r.logger.Warn("some grounding URLs failed to resolve", "failures", resolveFailures)
	}

	// Deduplicate resolved grounding source URLs and build indexed candidates with verified sources.
	seenGroundingURLs := make(map[string]struct{})
	var candidates []enrichedCandidate
	candByID := make(map[int]enrichedCandidate)

	nextCandID := 1

	for _, oc := range outcomes {
		if oc.err != nil || oc.resp == nil {
			continue
		}

		resolvedChunks := make([]db.Source, len(oc.resp.RawSources))
		for idx, src := range oc.resp.RawSources {
			if src.URI == "" {
				continue
			}
			cleanURL := resolvedByURI[src.URI]
			if cleanURL == "" {
				cleanURL = CanonicalizeURL(src.URI)
			}
			dom := ExtractDomain(cleanURL)
			title := src.Title
			if title == "" {
				title = dom
			}
			resolvedChunks[idx] = db.Source{
				Title:  title,
				URL:    cleanURL,
				Domain: dom,
			}
			seenGroundingURLs[cleanURL] = struct{}{}
		}

		for _, c := range oc.resp.Candidates {
			if strings.TrimSpace(c.Title) == "" {
				continue
			}
			var srcs []db.Source
			var domains []string
			seenURL := make(map[string]struct{})
			seenDom := make(map[string]struct{})

			for _, chunkIdx := range c.SourceIndices {
				if chunkIdx < 0 || chunkIdx >= len(resolvedChunks) {
					continue
				}
				rs := resolvedChunks[chunkIdx]
				if rs.URL == "" {
					continue
				}
				if _, dup := seenURL[rs.URL]; dup {
					continue
				}
				seenURL[rs.URL] = struct{}{}
				srcs = append(srcs, rs)
				if rs.Domain != "" {
					if _, dup := seenDom[rs.Domain]; !dup {
						seenDom[rs.Domain] = struct{}{}
						domains = append(domains, rs.Domain)
					}
				}
			}

			ec := enrichedCandidate{
				indexed: llm.IndexedCandidate{
					ID:            nextCandID,
					Topic:         oc.topic.ID,
					Title:         c.Title,
					Hook:          c.Hook,
					Summary:       c.Summary,
					WhyItMatters:  c.WhyItMatters,
					Tags:          c.Tags,
					SourceDomains: domains,
				},
				sources: srcs,
			}
			candidates = append(candidates, ec)
			candByID[nextCandID] = ec
			nextCandID++
		}
	}

	if len(candidates) == 0 {
		msg := "no candidate stories returned across all topics"
		runErrors = append(runErrors, msg)
		r.recordErrorLog(ctx, opts.DryRun, domainID, startedAt, modelUsed, totalUsage, strings.Join(runErrors, "; "))
		return nil, errors.New(msg)
	}

	// Pass 3: Editorial synthesis (cross-topic dedup, Top N selection, importance ranking).
	validTopics := make([]string, 0, len(topics))
	validTopicSet := make(map[string]struct{}, len(topics))
	var excludedTopIDs []string
	excludedTopSet := make(map[string]struct{})
	topicPriorities := make(map[string]int)
	var eligibleTopics []config.TopicConfig
	hasNonExcludedPriority := false
	for _, t := range topics {
		validTopics = append(validTopics, t.ID)
		validTopicSet[t.ID] = struct{}{}
		if t.Priority > 0 {
			topicPriorities[t.ID] = t.Priority
		}
		if t.ExcludeFromTop {
			excludedTopIDs = append(excludedTopIDs, t.ID)
			excludedTopSet[t.ID] = struct{}{}
		} else {
			eligibleTopics = append(eligibleTopics, t)
			if t.Priority > 0 {
				hasNonExcludedPriority = true
			}
		}
	}

	var topicPriorityOrder []string
	if hasNonExcludedPriority {
		sort.SliceStable(eligibleTopics, func(i, j int) bool {
			return topicPriorityRank(eligibleTopics[i].Priority) < topicPriorityRank(eligibleTopics[j].Priority)
		})
		topicPriorityOrder = make([]string, 0, len(eligibleTopics))
		for _, t := range eligibleTopics {
			topicPriorityOrder = append(topicPriorityOrder, t.ID)
		}
	}

	indexedInputs := make([]llm.IndexedCandidate, len(candidates))
	for i, c := range candidates {
		indexedInputs[i] = c.indexed
	}

	topCount := r.cfg.Pipeline.TopStoriesCount
	if topCount > len(indexedInputs) {
		topCount = len(indexedInputs)
	}

	synthModel := r.cfg.EffectiveSynthesisModel()
	r.logger.Info("synthesizing edition",
		"candidates", len(indexedInputs),
		"top_count", topCount,
		"model", synthModel,
	)

	var finalStories []db.StoryInput
	synthResp, synthErr := r.provider.SynthesizeEdition(ctx, llm.SynthesisRequest{
		DomainName:          domCfg.Name,
		Date:                editionDate,
		Language:            domCfg.Language,
		EditorialProfile:    r.profile,
		ValidTopicIDs:       validTopics,
		ExcludedTopTopicIDs: excludedTopIDs,
		TopicPriorityOrder:  topicPriorityOrder,
		RecentTitles:        recentTitles,
		Candidates:          indexedInputs,
		TopCount:            topCount,
		Model:               synthModel,
	})
	if synthErr != nil {
		msg := fmt.Sprintf("synthesis pass failed (falling back to raw candidates): %v", synthErr)
		r.logger.Warn(msg)
		runErrors = append(runErrors, msg)
		finalStories = fallbackStoriesFromCandidates(candidates, topCount)
	} else {
		totalUsage.Add(synthResp.Usage)
		for _, s := range synthResp.Stories {
			if strings.TrimSpace(s.Title) == "" {
				continue
			}
			var mergedSources []db.Source
			seenURL := make(map[string]struct{})
			fallbackTopic := ""

			for _, cid := range s.CandidateIDs {
				ec, ok := candByID[cid]
				if !ok {
					continue
				}
				if fallbackTopic == "" {
					fallbackTopic = ec.indexed.Topic
				}
				for _, src := range ec.sources {
					if _, dup := seenURL[src.URL]; dup {
						continue
					}
					seenURL[src.URL] = struct{}{}
					mergedSources = append(mergedSources, src)
				}
			}

			topicID := s.Topic
			if _, ok := validTopicSet[topicID]; !ok {
				if fallbackTopic != "" {
					topicID = fallbackTopic
				} else {
					topicID = topics[0].ID
				}
			}

			imp := normalizeImportance(s.Importance)
			finalStories = append(finalStories, db.StoryInput{
				Topic:        topicID,
				Importance:   imp,
				Rank:         s.Rank,
				Title:        s.Title,
				Hook:         s.Hook,
				Summary:      s.Summary,
				WhyItMatters: s.WhyItMatters,
				Sources:      mergedSources,
				Tags:         s.Tags,
			})
		}

		if len(finalStories) == 0 {
			msg := "synthesis returned 0 stories (falling back to raw candidates)"
			r.logger.Warn(msg)
			runErrors = append(runErrors, msg)
			finalStories = fallbackStoriesFromCandidates(candidates, topCount)
		}
	}

	enforceTopExclusions(finalStories, excludedTopSet, topicPriorities, topCount)

	status := "ok"
	if len(runErrors) > 0 {
		status = "partial"
	}

	rawCount := len(seenGroundingURLs)
	finishedAt := r.nowFunc().UTC()
	var editionID int64

	if !opts.DryRun && r.store != nil {
		saveRes, err := r.store.SaveEdition(ctx, db.SaveEditionInput{
			Domain:      domainID,
			Date:        editionDate,
			GeneratedAt: finishedAt,
			Status:      status,
			ModelUsed:   modelUsed,
			RawCount:    rawCount,
			Stories:     finalStories,
		})
		if err != nil {
			return nil, fmt.Errorf("persist edition: %w", err)
		}
		editionID = saveRes.EditionID

		usageJSON, _ := json.Marshal(totalUsage)
		if _, err := r.store.InsertRunLog(ctx, db.RunLog{
			Domain:         domainID,
			StartedAt:      startedAt,
			FinishedAt:     finishedAt,
			Status:         status,
			ItemsFetched:   rawCount,
			StoriesCreated: len(finalStories),
			ModelUsed:      modelUsed,
			TokenUsageJSON: string(usageJSON),
			ErrorText:      strings.Join(runErrors, "; "),
		}); err != nil {
			return nil, fmt.Errorf("persist run log: %w", err)
		}
	}

	return &RunResult{
		Domain:           domainID,
		Date:             editionDate,
		Status:           status,
		DryRun:           opts.DryRun,
		EditionID:        editionID,
		ModelUsed:        modelUsed,
		RawItemsCount:    rawCount,
		URLResolveErrors: resolveFailures,
		Stories:          finalStories,
		Usage:            totalUsage,
		Duration:         finishedAt.Sub(startedAt),
		Errors:           runErrors,
	}, nil
}

func (r *Runner) recordErrorLog(
	ctx context.Context,
	dryRun bool,
	domainID string,
	startedAt time.Time,
	modelUsed string,
	usage llm.TokenUsage,
	errText string,
) {
	if dryRun || r.store == nil {
		return
	}
	usageJSON, _ := json.Marshal(usage)
	_, _ = r.store.InsertRunLog(ctx, db.RunLog{
		Domain:         domainID,
		StartedAt:      startedAt,
		FinishedAt:     r.nowFunc().UTC(),
		Status:         "error",
		ModelUsed:      modelUsed,
		TokenUsageJSON: string(usageJSON),
		ErrorText:      errText,
	})
}

func selectTopics(all []config.TopicConfig, filter []string) ([]config.TopicConfig, error) {
	if len(filter) == 0 {
		return all, nil
	}
	byID := make(map[string]config.TopicConfig, len(all))
	for _, t := range all {
		byID[t.ID] = t
	}
	var selected []config.TopicConfig
	seen := make(map[string]struct{}, len(filter))
	for _, raw := range filter {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		t, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("unknown topic %q", id)
		}
		seen[id] = struct{}{}
		selected = append(selected, t)
	}
	if len(selected) == 0 {
		return all, nil
	}
	return selected, nil
}

func normalizeImportance(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "top":
		return "top"
	case "brief":
		return "brief"
	default:
		return "standard"
	}
}

func importanceOrder(imp string) int {
	switch imp {
	case "top":
		return 0
	case "standard":
		return 1
	default:
		return 2
	}
}

func normalizeStoryOrdering(stories []db.StoryInput) {
	sort.SliceStable(stories, func(i, j int) bool {
		oi, oj := importanceOrder(stories[i].Importance), importanceOrder(stories[j].Importance)
		if oi != oj {
			return oi < oj
		}
		return stories[i].Rank < stories[j].Rank
	})
	assignTierRanks(stories)
}

func assignTierRanks(stories []db.StoryInput) {
	rankPerTier := map[string]int{}
	for i := range stories {
		tier := stories[i].Importance
		rankPerTier[tier]++
		stories[i].Rank = rankPerTier[tier]
	}
}

func topicPriorityRank(priority int) int {
	if priority > 0 {
		return priority
	}
	return math.MaxInt
}

// enforceTopExclusions deterministically ensures topics marked exclude_from_top never remain
// in the "top" tier (both after synthesis and after candidate fallback), demoting any excluded
// "top" stories to "standard" and backfilling "top" up to topCount from eligible stories
// ordered by configured topic priority (smallest positive priority first, preserving order on ties).
func enforceTopExclusions(stories []db.StoryInput, excluded map[string]struct{}, priorities map[string]int, topCount int) {
	normalizeStoryOrdering(stories)
	if len(excluded) == 0 {
		return
	}

	var keptTop, demoted, standard, brief []db.StoryInput
	for _, st := range stories {
		switch st.Importance {
		case "top":
			if _, isExcluded := excluded[st.Topic]; isExcluded {
				st.Importance = "standard"
				demoted = append(demoted, st)
			} else {
				keptTop = append(keptTop, st)
			}
		case "standard":
			standard = append(standard, st)
		default:
			brief = append(brief, st)
		}
	}

	popEligible := func(src []db.StoryInput) (db.StoryInput, []db.StoryInput, bool) {
		bestIdx := -1
		bestRank := math.MaxInt
		for i, st := range src {
			if _, isExcluded := excluded[st.Topic]; isExcluded {
				continue
			}
			rank := topicPriorityRank(priorities[st.Topic])
			if bestIdx < 0 || rank < bestRank {
				bestIdx = i
				bestRank = rank
			}
		}
		if bestIdx < 0 {
			return db.StoryInput{}, src, false
		}
		picked := src[bestIdx]
		rest := make([]db.StoryInput, 0, len(src)-1)
		rest = append(rest, src[:bestIdx]...)
		rest = append(rest, src[bestIdx+1:]...)
		return picked, rest, true
	}

	for len(keptTop) < topCount {
		if st, rest, ok := popEligible(standard); ok {
			st.Importance = "top"
			keptTop = append(keptTop, st)
			standard = rest
			continue
		}
		if st, rest, ok := popEligible(brief); ok {
			st.Importance = "top"
			keptTop = append(keptTop, st)
			brief = rest
			continue
		}
		break
	}

	idx := 0
	idx += copy(stories[idx:], keptTop)
	idx += copy(stories[idx:], demoted)
	idx += copy(stories[idx:], standard)
	copy(stories[idx:], brief)

	assignTierRanks(stories)
}

type enrichedCandidate struct {
	indexed llm.IndexedCandidate
	sources []db.Source
}

func fallbackStoriesFromCandidates(cands []enrichedCandidate, topCount int) []db.StoryInput {
	out := make([]db.StoryInput, 0, len(cands))
	for i, c := range cands {
		imp := "standard"
		if i < topCount {
			imp = "top"
		}
		out = append(out, db.StoryInput{
			Topic:        c.indexed.Topic,
			Importance:   imp,
			Rank:         i + 1,
			Title:        c.indexed.Title,
			Hook:         c.indexed.Hook,
			Summary:      c.indexed.Summary,
			WhyItMatters: c.indexed.WhyItMatters,
			Sources:      c.sources,
			Tags:         c.indexed.Tags,
		})
	}
	return out
}
