package web

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

func acceptsGzip(value string) bool {
	wildcard := false
	for _, entry := range strings.Split(value, ",") {
		parts := strings.Split(entry, ";")
		coding := strings.TrimSpace(parts[0])
		quality := 1.0
		for _, parameter := range parts[1:] {
			key, value, ok := strings.Cut(strings.TrimSpace(parameter), "=")
			if ok && strings.EqualFold(key, "q") {
				parsed, err := strconv.ParseFloat(value, 64)
				if err != nil || !(parsed >= 0 && parsed <= 1) {
					quality = 0
				} else {
					quality = parsed
				}
			}
		}
		if strings.EqualFold(coding, "gzip") {
			return quality > 0
		}
		if coding == "*" {
			wildcard = quality > 0
		}
	}
	return wildcard
}

func compressedHandler(root fs.FS) http.Handler {
	files := http.FS(root)
	fallback := http.FileServer(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasSuffix(name, ".gz") {
			http.NotFound(w, r)
			return
		}
		if (r.Method == "GET" || r.Method == "HEAD") && fs.ValidPath(name) {
			if compressed, err := files.Open(name + ".gz"); err == nil {
				defer compressed.Close() //nolint:errcheck // Embedded files are read-only.
				w.Header().Add("Vary", "Accept-Encoding")
				// Range offsets describe the original file when the client requests a range.
				if r.Header.Get("Range") == "" && acceptsGzip(strings.Join(r.Header.Values("Accept-Encoding"), ",")) {
					contentType := mime.TypeByExtension(path.Ext(name))
					if path.Ext(name) == ".glb" {
						contentType = "model/gltf-binary"
					}
					if contentType == "" {
						contentType = "application/octet-stream"
					}
					w.Header().Set("Content-Type", contentType)
					w.Header().Set("Content-Encoding", "gzip")
					http.ServeContent(w, r, name, time.Time{}, compressed)
					return
				}
			}
		}
		fallback.ServeHTTP(w, r)
	})
}
