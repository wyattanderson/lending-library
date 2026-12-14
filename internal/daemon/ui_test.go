package daemon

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
	_, err := loadQueries(files, false)
	require.NoError(t, err)
	_, err = loadQueries(files, true)
	require.Error(t, err)
	for _, invalid := range []string{"{", "null", "{}"} {
		files["dist/queries.json"] = &fstest.MapFile{Data: []byte(invalid)}
		_, err = loadQueries(files, true)
		require.Error(t, err)
	}
	files["dist/queries.json"] = &fstest.MapFile{Data: []byte(`{"known":"{ __typename }"}`)}
	queries, err := loadQueries(files, true)
	require.NoError(t, err)
	assert.Equal(t, "{ __typename }", queries["known"])
}

func TestFrontend(t *testing.T) {
	handler := frontend(fstest.MapFS{
		"dist/queries.json":       {Data: []byte("{}")},
		"dist/site/index.html":    {Data: []byte("<html>Library</html>")},
		"dist/site/assets/app.js": {Data: []byte("main()")},
	})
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
