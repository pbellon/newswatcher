package server

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

func (s *Server) handleStaticOrSPA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if s.staticFS == nil {
		if r.URL.Path == "/" {
			writeJSON(w, http.StatusOK, map[string]string{
				"status":  "ok",
				"service": "newswatcher",
				"message": "Newswatcher API is running; static frontend is not attached.",
			})
			return
		}
		http.NotFound(w, r)
		return
	}

	cleanPath := path.Clean("/" + r.URL.Path)
	rel := strings.TrimPrefix(cleanPath, "/")

	if rel != "" && fs.ValidPath(rel) {
		if info, err := fs.Stat(s.staticFS, rel); err == nil && !info.IsDir() {
			if strings.HasPrefix(cleanPath, "/assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if cleanPath == "/index.html" {
				w.Header().Set("Cache-Control", "no-cache")
			}
			s.serveFSFile(w, r, rel, info)
			return
		}
	}

	// Never serve index.html for missing hashed chunks under /assets/*.
	if strings.HasPrefix(cleanPath, "/assets/") {
		http.NotFound(w, r)
		return
	}

	// SPA fallback for any non-/api/* GET/HEAD route without a matching static file.
	info, err := fs.Stat(s.staticFS, "index.html")
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	s.serveFSFile(w, r, "index.html", info)
}

func (s *Server) serveFSFile(w http.ResponseWriter, r *http.Request, name string, info fs.FileInfo) {
	f, err := s.staticFS.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	if rs, ok := f.(io.ReadSeeker); ok {
		http.ServeContent(w, r, path.Base(name), info.ModTime(), rs)
		return
	}

	data, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "failed to read static asset", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, path.Base(name), info.ModTime(), bytes.NewReader(data))
}
