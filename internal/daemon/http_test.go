package daemon

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/wyattanderson/lending-library/internal/config"
)

func TestHTTPServer(t *testing.T) {
	cfg := config.Config{
		HTTP:    config.HTTP{Listen: "127.0.0.1:0"},
		Logging: config.Logging{Level: "info"},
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
			"subscriptionType": null
		},
		"__type": {"kind": "SCALAR"}
	}}`, string(body))

	cfg.HTTP.Listen = server.Addr
	other := fxtest.New(t, fx.Supply(cfg), Module)
	require.ErrorContains(t, other.Start(t.Context()), "listen for HTTP")
}

func TestHTTPRoutes(t *testing.T) {
	mux, err := newMux(config.Config{}, noop.NewTracerProvider())
	require.NoError(t, err)
	for _, path := range []string{"/healthz", "/playground"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, rec.Code, path)
	}
}
