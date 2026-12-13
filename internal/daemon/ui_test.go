package daemon

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
)

func TestFrontend(t *testing.T) {
	handler := frontend(fstest.MapFS{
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
