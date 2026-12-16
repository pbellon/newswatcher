package pipeline

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const vertexGroundingHost = "vertexaisearch.cloud.google.com"

// URLResolver resolves Google grounding redirect URLs by reading only the 3xx
// Location header without ever contacting the final target website.
type URLResolver struct {
	client       *http.Client
	redirectHost string
}

// NewURLResolver creates a resolver with ErrUseLastResponse redirect blocking.
func NewURLResolver(timeout time.Duration) *URLResolver {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	return &URLResolver{
		redirectHost: vertexGroundingHost,
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// NeedsResolution reports whether rawURL is a grounding redirect URL that should be resolved.
func (r *URLResolver) NeedsResolution(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Hostname(), r.redirectHost)
}

// ResolveOne resolves a single redirect URI via Location header only (1 hop, never hits target site).
func (r *URLResolver) ResolveOne(ctx context.Context, rawURL string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", nil
	}
	if !r.NeedsResolution(trimmed) {
		return CanonicalizeURL(trimmed), nil
	}

	loc, err := r.probeRedirectLocation(ctx, http.MethodHead, trimmed)
	if err != nil || loc == "" {
		// Some redirect endpoints reject HEAD; fallback to GET without following redirects.
		loc2, err2 := r.probeRedirectLocation(ctx, http.MethodGet, trimmed)
		if err2 != nil {
			if err != nil {
				return trimmed, err
			}
			return trimmed, err2
		}
		loc = loc2
	}
	if loc == "" {
		return trimmed, fmt.Errorf("no redirect Location header for %s", trimmed)
	}

	base, err := url.Parse(trimmed)
	if err != nil {
		return trimmed, err
	}
	resolved, err := base.Parse(loc)
	if err != nil {
		return trimmed, fmt.Errorf("invalid Location header %q: %w", loc, err)
	}
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return trimmed, fmt.Errorf("unsupported resolved scheme %q", resolved.Scheme)
	}
	return CanonicalizeURL(resolved.String()), nil
}

func (r *URLResolver) probeRedirectLocation(ctx context.Context, method, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "newswatcher/1.0")

	resp, err := r.client.Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return strings.TrimSpace(resp.Header.Get("Location")), nil
	}
	return "", fmt.Errorf("expected 3xx redirect, got HTTP %d", resp.StatusCode)
}

// ResolveBatch resolves a slice of unique URLs concurrently with a bounded semaphore.
// Failures are non-fatal: unresolved URLs keep their original value and are counted.
func (r *URLResolver) ResolveBatch(ctx context.Context, uris []string, concurrency int) (map[string]string, int) {
	if concurrency <= 0 {
		concurrency = 6
	}
	unique := make([]string, 0, len(uris))
	seen := make(map[string]struct{}, len(uris))
	for _, u := range uris {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		unique = append(unique, u)
	}

	results := make(map[string]string, len(unique))
	var mu sync.Mutex
	var failures int

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, raw := range unique {
		raw := raw
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			resolved, err := r.ResolveOne(ctx, raw)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures++
				results[raw] = raw
				return
			}
			results[raw] = resolved
		}()
	}
	wg.Wait()
	return results, failures
}

var trackingParams = map[string]struct{}{
	"fbclid":  {},
	"gclid":   {},
	"dclid":   {},
	"msclkid": {},
	"mc_cid":  {},
	"mc_eid":  {},
	"igshid":  {},
	"ref_src": {},
	"_hsenc":  {},
	"_hsmi":   {},
}

// CanonicalizeURL normalizes scheme/host casing and strips common tracking query parameters.
func CanonicalizeURL(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimSpace(rawURL)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""

	if u.RawQuery != "" {
		q := u.Query()
		changed := false
		for k := range q {
			kl := strings.ToLower(k)
			if strings.HasPrefix(kl, "utm_") {
				q.Del(k)
				changed = true
				continue
			}
			if _, drop := trackingParams[kl]; drop {
				q.Del(k)
				changed = true
			}
		}
		if changed {
			u.RawQuery = q.Encode()
		}
	}
	return u.String()
}

// ExtractDomain returns the clean lowercase hostname without a leading "www.".
func ExtractDomain(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	return strings.TrimPrefix(host, "www.")
}
