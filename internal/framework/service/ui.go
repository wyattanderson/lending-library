package service

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Assets locates the public site and the private Relay query map in the build output.
type Assets struct {
	Files     fs.FS
	SiteDir   string
	QueryFile string
}

// LoadQueries reads the compiler's persisted documents. Development builds can
// serve query text before the first asset build.
func (a Assets) LoadQueries(production bool) (map[string]string, error) {
	data, err := fs.ReadFile(a.Files, a.QueryFile)
	if !production && errors.Is(err, fs.ErrNotExist) {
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
		return nil, errors.New("empty query map, build the frontend before compiling")
	}
	return queries, nil
}

// Serve client-side routes from the SPA entry point, but keep missing
// asset requests as 404s so browsers never try to run HTML as JavaScript.
func (a Assets) frontend() (http.Handler, error) {
	files, err := fs.Sub(a.Files, a.SiteDir)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		name := "index.html"
		if strings.HasPrefix(r.URL.Path, "/assets/") || path.Ext(r.URL.Path) != "" {
			name = strings.TrimPrefix(r.URL.Path, "/")
		}
		http.ServeFileFS(w, r, files, name)
	})
	return mux, nil
}
