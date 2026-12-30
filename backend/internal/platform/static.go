package platform

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed all:static
var embeddedStatic embed.FS

var inlineScriptRe = regexp.MustCompile(`(?s)<script[^>]*>(.*?)</script>`)

// InlineScriptHashes computes exact SHA-256 CSP hashes for the compiled Trunk bootstrap
// script(s) in index.html so strict CSP never requires 'unsafe-inline' in script-src.
func InlineScriptHashes(overrideDir string) []string {
	var raw []byte
	if overrideDir != "" {
		if data, err := os.ReadFile(filepath.Join(overrideDir, "index.html")); err == nil {
			raw = data
		}
	}
	if len(raw) == 0 {
		if data, err := embeddedStatic.ReadFile("static/dist/index.html"); err == nil {
			raw = data
		}
	}
	if len(raw) == 0 {
		return nil
	}
	matches := inlineScriptRe.FindAllSubmatch(raw, -1)
	var hashes []string
	for _, m := range matches {
		if len(m) == 2 && len(m[1]) > 0 {
			sum := sha256.Sum256(m[1])
			hashes = append(hashes, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
		}
	}
	return hashes
}

func StaticHandler(overrideDir string) http.Handler {
	_ = mime.AddExtensionType(".wasm", "application/wasm")
	_ = mime.AddExtensionType(".js", "application/javascript; charset=utf-8")
	_ = mime.AddExtensionType(".css", "text/css; charset=utf-8")
	_ = mime.AddExtensionType(".svg", "image/svg+xml")

	var fsys fs.FS
	if overrideDir != "" {
		if info, err := os.Stat(overrideDir); err == nil && info.IsDir() {
			fsys = os.DirFS(overrideDir)
		}
	}
	if fsys == nil {
		if sub, err := fs.Sub(embeddedStatic, "static/dist"); err == nil {
			if _, err := fs.Stat(sub, "index.html"); err == nil {
				fsys = sub
			}
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fsys == nil {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>AXIOM Backend Active</title></head><body style="font-family:-apple-system,sans-serif;padding:40px;color:#101828"><h1>AXIOM Backend Running</h1><p>Frontend WASM bundle has not been compiled yet. Run <code>make build-frontend</code> to generate <code>frontend/dist</code>.</p></body></html>`))
			return
		}

		clean := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if clean == "" {
			clean = "index.html"
		}

		if info, err := fs.Stat(fsys, clean); err == nil && !info.IsDir() {
			setStaticCacheHeaders(w, clean)
			http.FileServer(http.FS(fsys)).ServeHTTP(w, r)
			return
		}

		// SPA fallback to index.html for client-side routes
		if strings.HasPrefix(r.URL.Path, "/api/") {
			WriteError(w, http.StatusNotFound, "not_found", "API route not found")
			return
		}
		data, err := fs.ReadFile(fsys, "index.html")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	})
}

func setStaticCacheHeaders(w http.ResponseWriter, file string) {
	ext := strings.ToLower(filepath.Ext(file))
	switch ext {
	case ".wasm":
		w.Header().Set("Content-Type", "application/wasm")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case ".js", ".css":
		if strings.Contains(file, "-") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
	case ".svg", ".png", ".ico":
		w.Header().Set("Cache-Control", "public, max-age=86400")
	default:
		w.Header().Set("Cache-Control", "no-cache")
	}
}
