// Package daemon wires the service dependency graph and lifecycle using Fx.
package daemon

import (
	"fmt"
	"log/slog"
	"os"

	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/config"
)

// Module wires the service constructors and lifecycle hooks.
var Module = fx.Module("daemon",
	fx.Provide(newLogger, newTracerProvider, newMux, newHTTPServer),
	fx.Invoke(registerHTTP),
)

func newLogger(cfg config.Config) (*slog.Logger, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Logging.Level)); err != nil {
		return nil, fmt.Errorf("parse log level: %w", err)
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})), nil
}
