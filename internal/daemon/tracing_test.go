package daemon

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/wyattanderson/lending-library/internal/framework/service"
	"github.com/wyattanderson/lending-library/internal/framework/sqlite"
)

func TestGraphQLTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer func() { require.NoError(t, tp.Shutdown(t.Context())) }()
	database, _ := workshop(t)
	db, err := sqlite.Open(database.Path, tp)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	require.NoError(t, db.PingContext(t.Context()))
	recorder.Reset()
	mux, err := application.Handler(service.Config{}, tp, testSchema(t, db))
	require.NoError(t, err)

	query := url.QueryEscape(`query Inventory {
		categories { id name }
		a: node(id:"cat_01ARZ3NDEKTSV4RRFFQ69G5FAV") { id }
		b: node(id:"cat_01ARZ3NDEKTSV4RRFFQ69G5FAV") { id }
	} # private`)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/graphql?query="+query, nil)
	req.Header.Set("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), "errors")

	spans := make(map[string]sdktrace.ReadOnlySpan)
	lookups := 0
	for _, span := range recorder.Ended() {
		spans[span.Name()] = span
		if span.Name() == "sqlite CategoriesByIDs" {
			lookups++
		}
		assert.Equal(t, "0123456789abcdef0123456789abcdef", span.SpanContext().TraceID().String())
		for _, attr := range span.Attributes() {
			assert.NotContains(t, attr.Value.String(), "private")
		}
	}
	assert.Equal(t, 1, lookups, "duplicate node aliases share a lookup")
	parentID := "0123456789abcdef"
	for _, name := range []string{"GET /graphql", "query Inventory", "Query.categories", "sqlite ListCategories"} {
		require.Contains(t, spans, name)
		assert.Equal(t, parentID, spans[name].Parent().SpanID().String(), name)
		parentID = spans[name].SpanContext().SpanID().String()
	}

	assert.Equal(t, codes.Unset, spans["query Inventory"].Status().Code)
}
