package daemon

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"
	"go.uber.org/fx/fxtest"

	"github.com/wyattanderson/go-service-template/internal/config"
)

func TestModule(t *testing.T) {
	app := fxtest.New(t, fx.Supply(config.Config{Logging: config.Logging{Level: "info"}}), Module)
	app.RequireStart().RequireStop()
}

func TestInvalidLogLevel(t *testing.T) {
	_, err := newLogger(config.Config{Logging: config.Logging{Level: "not-a-level"}})
	require.ErrorContains(t, err, "parse log level")
}

func TestRunCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopped := false
	app := fx.New(
		fx.WithLogger(func() fxevent.Logger { return cancelOnStarted{cancel} }),
		fx.Invoke(func(lc fx.Lifecycle) {
			lc.Append(fx.Hook{
				OnStart: func(context.Context) error { return nil },
				OnStop: func(ctx context.Context) error {
					stopped = true
					return ctx.Err()
				},
			})
		}),
	)
	require.NoError(t, run(ctx, app))
	assert.True(t, stopped)
}

// Cancel after Start has completed, rather than racing cancellation against a hook.
type cancelOnStarted struct{ cancel context.CancelFunc }

func (l cancelOnStarted) LogEvent(event fxevent.Event) {
	if _, ok := event.(*fxevent.Started); ok {
		l.cancel()
	}
}

func TestRunShutdownExitCode(t *testing.T) {
	stopped := false
	app := fx.New(fx.NopLogger, fx.Invoke(func(lc fx.Lifecycle, shutdown fx.Shutdowner) {
		lc.Append(fx.Hook{
			OnStart: func(context.Context) error { return shutdown.Shutdown(fx.ExitCode(3)) },
			OnStop:  func(context.Context) error { stopped = true; return nil },
		})
	}))
	err := run(t.Context(), app)
	var exitErr cli.ExitCoder
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.ExitCode())
	assert.True(t, stopped)
}

func TestRunLifecycleErrors(t *testing.T) {
	failure := errors.New("lifecycle failure")
	t.Run("construction", func(t *testing.T) {
		app := fx.New(fx.NopLogger, fx.Error(failure))
		require.ErrorIs(t, run(t.Context(), app), failure)
	})
	t.Run("start rollback", func(t *testing.T) {
		stopped := false
		app := fx.New(fx.NopLogger, fx.Invoke(func(lc fx.Lifecycle) {
			lc.Append(
				fx.Hook{
					OnStart: func(context.Context) error { return nil },
					OnStop: func(context.Context) error {
						stopped = true
						return nil
					},
				},
			)
			lc.Append(fx.Hook{OnStart: func(context.Context) error { return failure }})
		}))
		require.ErrorIs(t, run(t.Context(), app), failure)
		assert.True(t, stopped)
	})
	t.Run("stop", func(t *testing.T) {
		app := fx.New(fx.NopLogger, fx.Invoke(func(lc fx.Lifecycle, shutdown fx.Shutdowner) {
			lc.Append(fx.Hook{
				OnStart: func(context.Context) error { return shutdown.Shutdown() },
				OnStop:  func(context.Context) error { return failure },
			})
		}))
		require.ErrorIs(t, run(t.Context(), app), failure)
	})
}
