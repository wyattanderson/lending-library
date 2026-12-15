package daemon

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/wyattanderson/lending-library/internal/config"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
)

func workshop(t *testing.T) (config.Database, *sql.DB) {
	t.Helper()
	cfg := config.Database{Path: filepath.Join(t.TempDir(), "workshop.db")}
	db, err := sql.Open("sqlite", cfg.Path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	files, err := filepath.Glob("../store/migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		migration, err := os.ReadFile(file)
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), string(migration))
		require.NoError(t, err, file)
	}
	return cfg, db
}

func TestHTTPServer(t *testing.T) {
	database, _ := workshop(t)
	cfg := config.Config{
		Database: database,
		HTTP:     config.HTTP{Listen: "127.0.0.1:0"},
		Logging:  config.Logging{Level: "info"},
	}
	var server *http.Server
	app := fxtest.New(t, fx.Supply(cfg), Module, fx.Populate(&server))
	app.RequireStart()
	t.Cleanup(func() { app.RequireStop() })

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"http://"+server.Addr+"/graphql", strings.NewReader(`{
			"query": "query Schema($name: String!) { categories { id } __schema { queryType { name } mutationType { name } subscriptionType { name } } __type(name: $name) { kind } }",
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
		"categories": [],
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
	mux, err := newMux(config.Config{}, noop.NewTracerProvider(), nil)
	require.NoError(t, err)
	for _, path := range []string{"/healthz", "/playground"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, rec.Code, path)
	}
}

func TestDatabaseRequiresExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	lc := fxtest.NewLifecycle(t)
	_, err := newQueries(
		lc,
		config.Config{Database: config.Database{Path: path}},
		noop.NewTracerProvider(),
	)
	require.NoError(t, err)
	require.ErrorContains(t, lc.Start(t.Context()), "run Atlas migrations first")
	assert.NoFileExists(t, path)
}

func testResolvers(t *testing.T, db *store.Queries) graph.ResolverRoot {
	t.Helper()
	var root graph.ResolverRoot
	fxtest.New(t, graph.Module, fx.Supply(db), fx.Populate(&root))
	return root
}

func TestCategories(t *testing.T) {
	_, db := workshop(t)
	power := identity.CategoryID(ulid.MustParse("01ARZ3NDEKTSV4RRFFQ69G5FAV"))
	hand := identity.CategoryID(ulid.MustParse("01ARZ3NDEKTSV4RRFFQ69G5FAW"))
	_, err := db.ExecContext(t.Context(),
		"INSERT INTO categories (id, name) VALUES (?, 'Power'), (?, 'Hand')", power, hand)
	require.NoError(t, err)
	mux, err := newMux(config.Config{}, noop.NewTracerProvider(), testResolvers(t, store.New(db)))
	require.NoError(t, err)
	query := func(document string) string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
			"/graphql?query="+url.QueryEscape(document), nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		return rec.Body.String()
	}
	require.JSONEq(t, `{"data":{"categories":[
		{"id":"cat_01ARZ3NDEKTSV4RRFFQ69G5FAW","name":"Hand"},
		{"id":"cat_01ARZ3NDEKTSV4RRFFQ69G5FAV","name":"Power"}
	]}}`, query("{ categories { id name } }"))

	require.JSONEq(t, `{"data":{
		"hand":{"__typename":"Category","id":"cat_01ARZ3NDEKTSV4RRFFQ69G5FAW","name":"Hand"},
		"missing":null, "otherKind":null, "power":{"name":"Power"}, "again":{"name":"Hand"}
	}}`, query(`{
		hand: node(id:"cat_01ARZ3NDEKTSV4RRFFQ69G5FAW") { __typename id ... on Category { name } }
		missing: node(id:"cat_01ARZ3NDEKTSV4RRFFQ69G5FAX") { id }
		otherKind: node(id:"mem_01ARZ3NDEKTSV4RRFFQ69G5FAW") { id }
		power: node(id:"cat_01ARZ3NDEKTSV4RRFFQ69G5FAV") { ... on Category { name } }
		again: node(id:"cat_01ARZ3NDEKTSV4RRFFQ69G5FAW") { ... on Category { name } }
	}`))

	// A later operation must not reuse the previous operation's loader cache.
	_, err = db.ExecContext(t.Context(), "DELETE FROM categories WHERE id = ?", hand)
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"node":null}}`,
		query(`{ node(id:"cat_01ARZ3NDEKTSV4RRFFQ69G5FAW") { id } }`))
}
