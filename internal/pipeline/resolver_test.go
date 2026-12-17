package pipeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestURLResolverReadsLocationWithoutContactingTargetSite(t *testing.T) {
	var targetHits atomic.Int32
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer targetSrv.Close()

	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/head-ok" {
			http.Redirect(w, r, targetSrv.URL+"/article?id=42&utm_source=google&fbclid=xyz#top", http.StatusFound)
			return
		}
		if r.URL.Path == "/get-fallback" {
			if r.Method == http.MethodHead {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			http.Redirect(w, r, targetSrv.URL+"/fallback", http.StatusMovedPermanently)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer redirectSrv.Close()

	parsedRedirect, err := url.Parse(redirectSrv.URL)
	require.NoError(t, err)
	resolver := NewURLResolver(5 * time.Second)
	resolver.redirectHost = parsedRedirect.Hostname()

	resolvedMap, failures := resolver.ResolveBatch(context.Background(), []string{
		redirectSrv.URL + "/head-ok",
		redirectSrv.URL + "/get-fallback",
		redirectSrv.URL + "/head-ok", // duplicate should be deduped
		"https://Example.COM/direct?utm_medium=rss&v=1",
	}, 4)

	assert.Zero(t, failures)
	assert.Zero(t, targetHits.Load(), "target site must never be contacted")

	wantHead := CanonicalizeURL(targetSrv.URL + "/article?id=42")
	assert.Equal(t, wantHead, resolvedMap[redirectSrv.URL+"/head-ok"])
	wantFallback := CanonicalizeURL(targetSrv.URL + "/fallback")
	assert.Equal(t, wantFallback, resolvedMap[redirectSrv.URL+"/get-fallback"])
	assert.Equal(t, "https://example.com/direct?v=1", resolvedMap["https://Example.COM/direct?utm_medium=rss&v=1"])
}
