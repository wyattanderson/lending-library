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
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/config"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/ui"
)

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.Handle("/", frontend(ui.Assets))
	mux.Handle("/graphql", http.MaxBytesHandler(graph.NewHandler(), 1<<20))
	mux.Handle("GET /playground", playground.Handler("Lending Library", "/graphql"))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func newHTTPServer(cfg config.Config, mux *http.ServeMux, logger *slog.Logger) *http.Server {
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
