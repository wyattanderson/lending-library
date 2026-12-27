package graph

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/wyattanderson/lending-library/internal/framework/gqlserver"
)

func TestPersistedQueries(t *testing.T) {
	queries := gqlserver.PersistedQueries{
		Documents: map[string]string{
			"known": `query Kind($show: Boolean!) { __typename @include(if: $show) }`,
		},
	}
	const body = `{"operationName":"Kind","variables":{"show":true},
		"extensions":{"persistedQuery":{"version":1,"sha256Hash":"known"}}}`
	for _, production := range []bool{false, true} {
		queries.Production = production
		h := gqlserver.NewHandler(noop.NewTracerProvider(), queries, newSchema(nil))
		req := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/graphql",
			strings.NewReader(body),
		)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.JSONEq(t, `{"data":{"__typename":"Query"}}`, rec.Body.String())
	}
}

func TestProductionRejectsUnpersistedQueries(t *testing.T) {
	h := gqlserver.NewHandler(noop.NewTracerProvider(), gqlserver.PersistedQueries{
		Production: true,
		Documents:  map[string]string{"known": "{ __typename }"},
	}, newSchema(nil))
	for _, tt := range []struct {
		name, body, accept string
	}{
		{"missing", `{}`, ""},
		{"unknown", `{"extensions":{"persistedQuery":{"version":1,"sha256Hash":"unknown"}}}`, ""},
		{"malformed", `{"extensions":{"persistedQuery":{"version":1,"sha256Hash":[]}}}`, ""},
		{"wrong version", `{"extensions":{"persistedQuery":{"version":2,"sha256Hash":"known"}}}`, ""},
		{"text and ID", `{"query":"{ __typename }","extensions":{"persistedQuery":{"version":1,"sha256Hash":"known"}}}`, ""},
		{"JSON", `{"query":"{ __typename }"}`, "application/json"},
		{"multipart", `{"query":"{ __typename }"}`, "multipart/mixed"},
		{"GET", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(
				t.Context(),
				http.MethodPost,
				"/graphql",
				strings.NewReader(tt.body),
			)
			if tt.body == "" {
				req = httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					"/graphql?query=%7B__typename%7D",
					nil,
				)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", tt.accept)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assert.Contains(t, rec.Body.String(), "persisted query ID")
			assert.NotContains(t, rec.Body.String(), `"__typename"`)
			assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		})
	}
}
