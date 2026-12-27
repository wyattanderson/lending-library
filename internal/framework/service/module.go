// Package service hosts gqlgen applications with SQLite, HTTP, tracing and Fx.
package service

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/framework/sqlite"
)

// App supplies the application-specific inputs to the service. Name identifies
// the service in traces and determines the environment prefix and database filename.
type App struct {
	Name   string
	Title  string
	Assets Assets
	// Module must provide graphql.ExecutableSchema. It can consume *sql.DB.
	Module fx.Option
}

// Options wires the application and server. Supply Config alongside these
// options when constructing an Fx app outside Command.
func (a App) Options() fx.Option {
	return fx.Module("service",
		a.Module,
		fx.Provide(newLogger, a.newTracerProvider, newDatabase, a.Handler, newHTTPServer),
		fx.Invoke(registerHTTP),
	)
}

func newDatabase(
	lc fx.Lifecycle,
	cfg Config,
	tp trace.TracerProvider,
) (*sql.DB, error) {
	db, err := sqlite.Open(cfg.Database.Path, tp)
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
	return db, nil
}

func newLogger(cfg Config) (*slog.Logger, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Logging.Level)); err != nil {
		return nil, fmt.Errorf("parse log level: %w", err)
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})), nil
}
