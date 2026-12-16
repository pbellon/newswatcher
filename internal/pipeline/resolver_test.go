package pipeline

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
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
	if err != nil {
		t.Fatal(err)
	}
	resolver := NewURLResolver(5 * time.Second)
	resolver.redirectHost = parsedRedirect.Hostname()

	resolvedMap, failures := resolver.ResolveBatch(context.Background(), []string{
		redirectSrv.URL + "/head-ok",
		redirectSrv.URL + "/get-fallback",
		redirectSrv.URL + "/head-ok", // duplicate should be deduped
		"https://Example.COM/direct?utm_medium=rss&v=1",
	}, 4)

	if failures != 0 {
		t.Fatalf("expected 0 failures, got %d", failures)
	}
	if targetHits.Load() != 0 {
		t.Fatalf("target site must never be contacted, got %d hits", targetHits.Load())
	}

	wantHead := CanonicalizeURL(targetSrv.URL + "/article?id=42")
	if got := resolvedMap[redirectSrv.URL+"/head-ok"]; got != wantHead {
		t.Fatalf("head-ok mismatch: got %q want %q", got, wantHead)
	}
	wantFallback := CanonicalizeURL(targetSrv.URL + "/fallback")
	if got := resolvedMap[redirectSrv.URL+"/get-fallback"]; got != wantFallback {
		t.Fatalf("get-fallback mismatch: got %q want %q", got, wantFallback)
	}
	if got := resolvedMap["https://Example.COM/direct?utm_medium=rss&v=1"]; got != "https://example.com/direct?v=1" {
		t.Fatalf("canonicalization mismatch: got %q", got)
	}
}
