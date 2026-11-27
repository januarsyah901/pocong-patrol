package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var uploadFilename = regexp.MustCompile(`^[a-f0-9-]{36}\.(jpg|png|webp)$`)

func serveUpload(directory string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filename := strings.TrimPrefix(r.URL.Path, "/uploads/")
		if !uploadFilename.MatchString(filename) {
			http.NotFound(w, r)
			return
		}

		path := filepath.Join(directory, filename)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		file, err := os.Open(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()

		contentTypes := map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}
		w.Header().Set("Content-Type", contentTypes[filepath.Ext(filename)])
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeContent(w, r, filename, info.ModTime(), file)
	}
}
