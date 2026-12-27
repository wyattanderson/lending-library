package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/playground"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/framework/gqlserver"
)

// Handler serves the application schema, bundled assets and health endpoint.
func (a App) Handler(
	cfg Config,
	tp trace.TracerProvider,
	schema graphql.ExecutableSchema,
) (http.Handler, error) {
	documents, err := a.Assets.LoadQueries(cfg.Production)
	if err != nil {
		return nil, fmt.Errorf("load persisted queries: %w", err)
	}
	queries := gqlserver.PersistedQueries{Documents: documents, Production: cfg.Production}
	site, err := a.Assets.frontend()
	if err != nil {
		return nil, fmt.Errorf("open site: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", site)
	mux.Handle("/graphql", http.MaxBytesHandler(gqlserver.NewHandler(tp, queries, schema), 1<<20))
	if cfg.Production {
		mux.Handle("GET /playground", http.NotFoundHandler())
	} else {
		mux.Handle("GET /playground", playground.Handler(a.Title, "/graphql"))
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return otelhttp.NewHandler(mux, "http",
		otelhttp.WithTracerProvider(tp),
		otelhttp.WithPropagators(propagation.TraceContext{}),
		// GET /graphql can carry the entire document and variables in the URL.
		otelhttp.WithSpanOptions(trace.WithAttributes(semconv.URLQuery("[redacted]"))),
	), nil
}

func newHTTPServer(cfg Config, mux http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              cfg.HTTP.Listen,
		Handler:           mux,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func registerHTTP(
	lc fx.Lifecycle,
	shutdown fx.Shutdowner,
	server *http.Server,
	logger *slog.Logger,
) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			var listenConfig net.ListenConfig
			listener, err := listenConfig.Listen(ctx, "tcp", server.Addr)
			if err != nil {
				return fmt.Errorf("listen for HTTP: %w", err)
			}
			server.Addr = listener.Addr().String()
			logger.InfoContext(ctx, "HTTP server listening", "address", server.Addr)
			go func() {
				if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
					logger.Error("HTTP server failed", "error", err)
					if err := shutdown.Shutdown(fx.ExitCode(1)); err != nil {
						logger.Error("request shutdown", "error", err)
					}
				}
			}()
			return nil
		},
		OnStop: server.Shutdown,
	})
}
