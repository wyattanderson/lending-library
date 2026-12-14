package graph

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/wyattanderson/lending-library/internal/store"
)

func TestPersistedQueries(t *testing.T) {
	queries := PersistedQueries{
		Documents: map[string]string{
			"known": `query Kind($show: Boolean!) { __typename @include(if: $show) }`,
		},
	}
	const body = `{"operationName":"Kind","variables":{"show":true},
		"extensions":{"persistedQuery":{"version":1,"sha256Hash":"known"}}}`
	for _, production := range []bool{false, true} {
		queries.Production = production
		h := NewHandler(&store.Store{}, noop.NewTracerProvider(), queries)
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
	h := NewHandler(&store.Store{}, noop.NewTracerProvider(), PersistedQueries{
		Production: true,
		Documents:  map[string]string{"known": "{ __typename }"},
	})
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
		{"stream", `{"query":"{ __typename }"}`, "text/event-stream"},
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
			if tt.accept != "text/event-stream" {
				assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
			}
		})
	}
}
