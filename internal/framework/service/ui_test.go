package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadQueries(t *testing.T) {
	files := fstest.MapFS{}
	assets := Assets{Files: files, QueryFile: "bundle/documents.json"}
	_, err := assets.LoadQueries(false)
	require.NoError(t, err)
	_, err = assets.LoadQueries(true)
	require.Error(t, err)
	for _, invalid := range []string{"{", "null", "{}"} {
		files[assets.QueryFile] = &fstest.MapFile{Data: []byte(invalid)}
		_, err = assets.LoadQueries(true)
		require.Error(t, err)
	}
	files[assets.QueryFile] = &fstest.MapFile{Data: []byte(`{"known":"{ __typename }"}`)}
	queries, err := assets.LoadQueries(true)
	require.NoError(t, err)
	assert.Equal(t, "{ __typename }", queries["known"])
}

func TestFrontend(t *testing.T) {
	assets := Assets{SiteDir: "public", Files: fstest.MapFS{
		"queries.json":         {Data: []byte("{}")},
		"public/index.html":    {Data: []byte("<html>Library</html>")},
		"public/assets/app.js": {Data: []byte("main()")},
	}}
	handler, err := assets.frontend()
	require.NoError(t, err)
	for _, tt := range []struct {
		path   string
		status int
		body   string
	}{
		{"/", http.StatusOK, "Library"},
		{"/loans?filter=ACTIVE", http.StatusOK, "Library"},
		{"/assets/app.js", http.StatusOK, "main()"},
		{"/assets/unknown.js", http.StatusNotFound, "404"},
		{"/queries.json", http.StatusNotFound, "404"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(
			w,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil),
		)
		assert.Equal(t, tt.status, w.Code, tt.path)
		assert.Contains(t, w.Body.String(), tt.body, tt.path)
	}
}
