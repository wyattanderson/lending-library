package daemon

import (
	"context"
	"net/http"
	"time"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/config"
)

func newTracerProvider(lc fx.Lifecycle, cfg config.Config) trace.TracerProvider {
	if !cfg.Tracing {
		return noop.NewTracerProvider()
	}
	return viewerTracerProvider(lc, &http.Transport{})
}

func viewerTracerProvider(lc fx.Lifecycle, transport http.RoundTripper) trace.TracerProvider {
	// Keep OTLP on loopback even with environment overrides or HTTP redirects.
	client := &http.Client{
		Transport: transport,
		Timeout:   2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithResource(
		resource.NewSchemaless(semconv.ServiceName("lending-library")),
	))
	// Start the batch worker with the service. Fx stops HTTP before flushing spans.
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			exporter, err := otlptracehttp.New(ctx,
				otlptracehttp.WithEndpointURL("http://127.0.0.1:4318/v1/traces"),
				otlptracehttp.WithHeaders(nil),
				otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
				otlptracehttp.WithHTTPClient(client),
			)
			if err != nil {
				return err
			}
			provider.RegisterSpanProcessor(sdktrace.NewBatchSpanProcessor(exporter,
				sdktrace.WithBatchTimeout(time.Second),
			))
			return nil
		},
		OnStop: func(ctx context.Context) error {
			defer client.CloseIdleConnections()
			return provider.Shutdown(ctx)
		},
	})
	return provider
}
