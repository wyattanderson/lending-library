// Package daemon wires the service dependency graph and lifecycle using Fx.
package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"go.uber.org/fx"

	"github.com/wyattanderson/go-service-template/internal/config"
)

// Module is the extension point for service constructors and lifecycle hooks.
var Module = fx.Module("daemon",
	fx.Provide(newLogger),
	fx.Invoke(registerLifecycle),
)

func newLogger(cfg config.Config) (*slog.Logger, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Logging.Level)); err != nil {
		return nil, fmt.Errorf("parse log level: %w", err)
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})), nil
}

func registerLifecycle(lifecycle fx.Lifecycle, logger *slog.Logger) {
	lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			logger.InfoContext(ctx, "service started")
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.InfoContext(ctx, "service stopped")
			return nil
		},
	})
}
