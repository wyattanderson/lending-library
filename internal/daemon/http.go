package daemon

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/99designs/gqlgen/graphql/playground"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/config"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/internal/store"
	"github.com/wyattanderson/lending-library/ui"
)

func newMux(cfg config.Config, s *store.Store, tp trace.TracerProvider) (http.Handler, error) {
	documents, err := loadQueries(ui.Assets, cfg.Production)
	if err != nil {
		return nil, fmt.Errorf("load persisted queries: %w", err)
	}
	queries := graph.PersistedQueries{Documents: documents, Production: cfg.Production}
	mux := http.NewServeMux()
	mux.Handle("/", frontend(ui.Assets))
	mux.Handle("/graphql", http.MaxBytesHandler(graph.NewHandler(s, tp, queries), 1<<20))
	if cfg.Production {
		mux.Handle("GET /playground", http.NotFoundHandler())
	} else {
		mux.Handle("GET /playground", playground.Handler("Lending Library", "/graphql"))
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

func newHTTPServer(cfg config.Config, mux http.Handler, logger *slog.Logger) *http.Server {
	ctx, cancel := context.WithCancel(context.Background())
	server := &http.Server{
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Addr:              cfg.HTTP.Listen,
		Handler:           mux,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	// Let open subscription streams finish during graceful shutdown.
	server.RegisterOnShutdown(cancel)
	return server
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
