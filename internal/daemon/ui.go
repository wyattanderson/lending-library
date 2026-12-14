package daemon

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

func loadQueries(files fs.FS, production bool) (map[string]string, error) {
	data, err := fs.ReadFile(files, "dist/queries.json")
	if !production && errors.Is(err, fs.ErrNotExist) {
		// Allow Go-only development before the first UI build.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var queries map[string]string
	if err := json.Unmarshal(data, &queries); err != nil {
		return nil, err
	}
	if production && len(queries) == 0 {
		return nil, errors.New("empty query map, run mise run ui:build before compiling")
	}
	return queries, nil
}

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
