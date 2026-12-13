package daemon

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Serve client-side routes from the SPA entry point, but keep missing
// asset requests as 404s so browsers never try to run HTML as JavaScript.
func frontend(files fs.FS) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := "index.html"
		if strings.HasPrefix(r.URL.Path, "/assets/") || path.Ext(r.URL.Path) != "" {
			name = strings.TrimPrefix(r.URL.Path, "/")
		}
		http.ServeFileFS(w, r, files, "dist/site/"+name)
	})
	return mux
}
