package graph

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestInvalidOperation(t *testing.T) {
	h := NewHandler(noop.NewTracerProvider(), PersistedQueries{}, nil)
	query := url.QueryEscape("{ unknownField }")
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/graphql?query="+query, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "unknownField")
}

func TestUnwiredRootFields(t *testing.T) {
	h := NewHandler(
		noop.NewTracerProvider(),
		PersistedQueries{},
		&resolverRoot{},
	)
	query := url.QueryEscape("{ summary: overview { loanCount } }")
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/graphql?query="+query, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	assert.Contains(t, rec.Body.String(), "Query.overview is not implemented")
}
