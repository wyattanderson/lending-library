// Package daemon wires the service dependency graph and lifecycle using Fx.
package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/config"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/internal/store"
)

// Module wires the service constructors and lifecycle hooks.
var Module = fx.Module("daemon",
	graph.Module,
	fx.Provide(newLogger, newTracerProvider, newQueries, newMux, newHTTPServer),
	fx.Invoke(registerHTTP),
)

func newQueries(
	lc fx.Lifecycle,
	cfg config.Config,
	tp trace.TracerProvider,
) (*store.Queries, error) {
	db, err := store.Open(cfg.Database.Path, tp)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				_ = db.Close()
				return fmt.Errorf("open SQLite database (run Atlas migrations first): %w", err)
			}
			return nil
		},
		OnStop: func(context.Context) error { return db.Close() },
	})
	return store.New(db), nil
}

func newLogger(cfg config.Config) (*slog.Logger, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Logging.Level)); err != nil {
		return nil, fmt.Errorf("parse log level: %w", err)
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})), nil
}
