package daemon

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/wyattanderson/lending-library/internal/config"
	"github.com/wyattanderson/lending-library/internal/store"
)

func TestHTTPServer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "library.db")
	require.NoError(t, os.WriteFile(path, nil, 0o600))
	cfg := config.Config{
		Database: config.Database{Path: path},
		HTTP:     config.HTTP{Listen: "127.0.0.1:0"},
		Logging:  config.Logging{Level: "info"},
	}
	var server *http.Server
	app := fxtest.New(t, fx.Supply(cfg), Module, fx.Populate(&server))
	app.RequireStart()
	t.Cleanup(func() { app.RequireStop() })

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://"+server.Addr+"/graphql", strings.NewReader(`{
			"query": "query Schema($name: String!) { __schema { queryType { name } mutationType { name } subscriptionType { name } } __type(name: $name) { kind } }",
			"operationName": "Schema",
			"variables": {"name": "Time"}
		}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, resp.Body.Close())
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.JSONEq(t, `{"data": {
		"__schema": {
			"queryType": {"name": "Query"},
			"mutationType": {"name": "Mutation"},
			"subscriptionType": {"name": "Subscription"}
		},
		"__type": {"kind": "SCALAR"}
	}}`, string(body))

	cfg.HTTP.Listen = server.Addr
	var otherStore *store.Store
	other := fxtest.New(t, fx.Supply(cfg), Module, fx.Populate(&otherStore))
	require.ErrorContains(t, other.Start(t.Context()), "listen for HTTP")
	_, err = otherStore.CountMembers(t.Context(), store.CountMembersParams{})
	require.ErrorContains(t, err, "database is closed")
}

func TestMissingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	cfg := config.Config{
		Database: config.Database{Path: path},
		HTTP:     config.HTTP{Listen: "127.0.0.1:0"},
		Logging:  config.Logging{Level: "info"},
	}
	app := fxtest.New(t, fx.Supply(cfg), Module)
	require.ErrorContains(t, app.Start(t.Context()), "open SQLite database")
	assert.NoFileExists(t, path)
}

func TestHTTPRoutes(t *testing.T) {
	mux, err := newMux(config.Config{}, &store.Store{}, noop.NewTracerProvider())
	require.NoError(t, err)
	for _, path := range []string{"/healthz", "/playground"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, rec.Code, path)
	}
}
