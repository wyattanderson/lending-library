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
	"go.uber.org/fx/fxtest"

	"github.com/wyattanderson/lending-library/internal/config"
)

type traceTransport struct {
	requests []*http.Request
}

func (rt *traceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.requests = append(rt.requests, req)
	return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
}

func TestViewerExport(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://example.org")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "https://example.org/other")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=secret")
	lc := fxtest.NewLifecycle(t)
	transport := &traceTransport{}
	tp := viewerTracerProvider(lc, transport)
	lc.RequireStart()
	_, span := tp.Tracer("test").Start(t.Context(), "test")
	span.End()
	lc.RequireStop()

	require.Len(t, transport.requests, 1)
	req := transport.requests[0]
	assert.Equal(t, "http://127.0.0.1:4318/v1/traces", req.URL.String())
	assert.Empty(t, req.Header.Get("Authorization"))
}

func TestTracingDisabled(t *testing.T) {
	tp := newTracerProvider(fxtest.NewLifecycle(t), config.Config{})
	_, span := tp.Tracer("test").Start(t.Context(), "test")
	defer span.End()
	assert.False(t, span.IsRecording())
}

func TestGraphQLTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	defer func() { require.NoError(t, tp.Shutdown(t.Context())) }()
	database, _ := workshop(t)
	lc := fxtest.NewLifecycle(t)
	db, err := newDatabase(lc, config.Config{Database: database}, tp)
	require.NoError(t, err)
	lc.RequireStart()
	defer lc.RequireStop()
	recorder.Reset()
	mux, err := newMux(config.Config{}, tp, testResolvers(t, db))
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
