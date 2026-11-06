package api

import (
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// compressible lists the asset types sent gzip-compressed.
var compressible = map[string]bool{".js": true, ".css": true, ".svg": true, ".json": true, ".map": true, ".txt": true}

// gzipCache holds compressed copies of the (immutable, embedded) assets.
type gzipCache struct{ m sync.Map }

func (c *gzipCache) get(ui fs.FS, name string) ([]byte, bool) {
	if v, ok := c.m.Load(name); ok {
		return v.([]byte), true
	}
	raw, err := fs.ReadFile(ui, name)
	if err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(raw)
	if zw.Close() != nil || buf.Len() >= len(raw) {
		return nil, false
	}
	c.m.Store(name, buf.Bytes())
	return buf.Bytes(), true
}

func acceptsGzip(r *http.Request) bool {
	for part := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		enc, q, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.EqualFold(strings.TrimSpace(enc), "gzip") && strings.ReplaceAll(q, " ", "") != "q=0" {
			return true
		}
	}
	return false
}

const uiNotBuilt = `<!doctype html><meta charset="utf-8"><title>skpanel</title>
<p>The web UI has not been built. Run <code>make web</code> and rebuild the binary.</p>`

// spaHandler serves the built single-page app. Unknown paths fall back to
// index.html so client-side routes work on reload.
func newNonce() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func spaHandler(ui fs.FS) http.Handler {
	files := http.FileServerFS(ui)
	var gz gzipCache
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(ui, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					// Vite fingerprints everything under assets/.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					ext := path.Ext(name)
					if compressible[ext] {
						w.Header().Add("Vary", "Accept-Encoding")
						if body, ok := gz.get(ui, name); ok && acceptsGzip(r) {
							w.Header().Set("Content-Encoding", "gzip")
							w.Header().Set("Content-Type", mime.TypeByExtension(ext))
							http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
							return
						}
					}
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(ui, "index.html")
		if errors.Is(err, fs.ErrNotExist) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(uiNotBuilt))
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		// A fresh nonce lets the code editor add its own <style> element
		// without allowing inline styles in general.
		nonce := newNonce()
		page := strings.Replace(string(index), "</head>", `<meta name="csp-nonce" content="`+nonce+`"></head>`, 1)
		w.Header().Set("Content-Security-Policy", strings.Replace(contentSecurityPolicy, "style-src 'self'", "style-src 'self' 'nonce-"+nonce+"'", 1))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(page))
	})
}
