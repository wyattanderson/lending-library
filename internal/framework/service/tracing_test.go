package service

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx/fxtest"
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
	tp := testApp.viewerTracerProvider(lc, transport)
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
	tp := testApp.newTracerProvider(fxtest.NewLifecycle(t), Config{})
	_, span := tp.Tracer("test").Start(t.Context(), "test")
	defer span.End()
	assert.False(t, span.IsRecording())
}
