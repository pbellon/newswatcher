package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"newswatcher/internal/config"
	"newswatcher/internal/db"
)

// Options configures a Newswatcher HTTP Server.
type Options struct {
	Config   *config.Config
	Store    *db.Store
	StaticFS fs.FS
	Logger   *slog.Logger
	NowFunc  func() time.Time
}

// Server serves the Newswatcher JSON API and optional SPA static assets.
type Server struct {
	cfg      *config.Config
	store    *db.Store
	staticFS fs.FS
	logger   *slog.Logger
	nowFunc  func() time.Time
	handler  http.Handler
}

// New validates options and builds a ready-to-serve HTTP Server.
func New(opts Options) (*Server, error) {
	if opts.Config == nil {
		return nil, errors.New("server: Config is required")
	}
	if opts.Store == nil {
		return nil, errors.New("server: Store is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	nowFn := opts.NowFunc
	if nowFn == nil {
		nowFn = time.Now
	}

	s := &Server{
		cfg:      opts.Config,
		store:    opts.Store,
		staticFS: opts.StaticFS,
		logger:   logger,
		nowFunc:  nowFn,
	}
	s.handler = s.buildHandler()
	return s, nil
}

// Handler returns the root http.Handler (with routing, recovery, and request logging).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe starts the HTTP server on addr and gracefully shuts down when ctx is canceled.
func (s *Server) ListenAndServe(ctx context.Context, addr string) error {
	if strings.TrimSpace(addr) == "" {
		addr = s.cfg.Server.ListenAddr
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve accepts connections on ln and shuts down gracefully when ctx is canceled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	httpSrv := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("http server listening", "addr", ln.Addr().String(), "has_static", s.staticFS != nil)
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		s.logger.Info("shutting down http server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			_ = httpSrv.Close()
			return fmt.Errorf("shutdown http server: %w", err)
		}
		return <-errCh
	}
}

func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()

	// JSON API routes (path-registered with explicit method enforcement so wrong methods
	// consistently return JSON 405 and unmatched /api/* routes always return JSON 404).
	mux.Handle("/api/meta", allowMethods(s.handleMeta, http.MethodGet, http.MethodHead))
	mux.Handle("/api/status", allowMethods(s.handleStatus, http.MethodGet, http.MethodHead))
	mux.Handle("/api/editions", allowMethods(s.handleListEditions, http.MethodGet, http.MethodHead))
	mux.Handle("/api/editions/latest", allowMethods(s.handleLatestEdition, http.MethodGet, http.MethodHead))
	mux.Handle("/api/editions/{date}", allowMethods(s.handleEditionByDate, http.MethodGet, http.MethodHead))
	mux.Handle("/api/editions/{id}/read", allowMethods(s.handleEditionRead, http.MethodPost))
	mux.Handle("/api/stories", allowMethods(s.handleListStories, http.MethodGet, http.MethodHead))
	mux.Handle("/api/stories/{id}", allowMethods(s.handleStoryByID, http.MethodGet, http.MethodHead))
	mux.Handle("/api/stories/{id}/state", allowMethods(s.handlePatchStoryState, http.MethodPatch))
	mux.Handle("/api/items", allowMethods(s.handleListItems, http.MethodGet, http.MethodHead))
	mux.Handle("/api/runs", allowMethods(s.handleListRuns, http.MethodGet, http.MethodHead))

	// Catch-all for unmatched /api and /api/* paths — MUST return JSON 404, never SPA HTML.
	mux.HandleFunc("/api", s.handleAPINotFound)
	mux.HandleFunc("/api/", s.handleAPINotFound)

	// Static files & SPA fallback for everything outside /api/*.
	mux.HandleFunc("/", s.handleStaticOrSPA)

	return s.loggingMiddleware(s.recoverMiddleware(s.securityHeadersMiddleware(mux)))
}

func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) now() time.Time {
	return s.nowFunc().UTC()
}

func allowMethods(next http.HandlerFunc, methods ...string) http.Handler {
	allowed := make(map[string]struct{}, len(methods))
	for _, m := range methods {
		allowed[m] = struct{}{}
	}
	allowHeader := strings.Join(methods, ", ")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := allowed[r.Method]; !ok {
			w.Header().Set("Allow", allowHeader)
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		next(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.status = code
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(p []byte) (int, error) {
	if sr.status == 0 {
		sr.status = http.StatusOK
	}
	n, err := sr.ResponseWriter.Write(p)
	sr.bytes += n
	return n, err
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.logger.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"query", r.URL.RawQuery,
			"status", rec.status,
			"bytes", rec.bytes,
			"duration_ms", time.Since(start).Milliseconds(),
			"remote", r.RemoteAddr,
		)
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("http handler panic", "panic", rec, "method", r.Method, "path", r.URL.Path)
				if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
					writeError(w, http.StatusInternalServerError, "internal server error")
					return
				}
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}
