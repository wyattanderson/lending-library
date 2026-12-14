// Package daemon wires the service dependency graph and lifecycle using Fx.
package daemon

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/config"
	"github.com/wyattanderson/lending-library/internal/store"
)

// Module wires the service constructors and lifecycle hooks.
var Module = fx.Module("daemon",
	fx.Provide(newLogger, newTracerProvider, newDatabase, store.NewStore, newMux, newHTTPServer),
	fx.Invoke(registerDatabase, registerHTTP),
)

func newDatabase(cfg config.Config, tp trace.TracerProvider) (*sql.DB, error) {
	return store.Open(cfg.Database.Path, tp)
}

func registerDatabase(lc fx.Lifecycle, pool *sql.DB) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := pool.PingContext(ctx); err != nil {
				_ = pool.Close()
				return fmt.Errorf("open SQLite database (run Atlas migrations first): %w", err)
			}
			return nil
		},
		OnStop: func(context.Context) error { return pool.Close() },
	})
}

func newLogger(cfg config.Config) (*slog.Logger, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Logging.Level)); err != nil {
		return nil, fmt.Errorf("parse log level: %w", err)
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})), nil
}
