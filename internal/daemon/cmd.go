package daemon

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/urfave/cli/v3"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"

	"github.com/wyattanderson/go-service-template/internal/config"
)

// Command returns the long-running service command.
func Command() *cli.Command {
	return &cli.Command{
		Name:  "serve",
		Usage: "Run the service until SIGINT or SIGTERM",
		Flags: config.Flags(),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Present() {
				return cli.Exit("serve does not accept positional arguments", 2)
			}
			cfg, err := config.Load(cmd)
			if err != nil {
				return err
			}
			return run(ctx, fx.New(
				fx.Supply(cfg), Module,
				fx.WithLogger(func(logger *slog.Logger) fxevent.Logger {
					return &fxevent.SlogLogger{Logger: logger}
				}),
			))
		},
	}
}

func run(ctx context.Context, app *fx.App) error {
	if err := app.Err(); err != nil {
		return fmt.Errorf("construct service: %w", err)
	}
	shutdown := app.Wait()
	startCtx, cancelStart := context.WithTimeout(ctx, app.StartTimeout())
	defer cancelStart()
	if err := app.Start(startCtx); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	var exitCode int
	select {
	case signal := <-shutdown:
		exitCode = signal.ExitCode
	case <-ctx.Done():
	}
	// Cleanup needs a fresh context even when the caller has canceled.
	stopCtx, cancelStop := context.WithTimeout(context.Background(), app.StopTimeout())
	defer cancelStop()
	if err := app.Stop(stopCtx); err != nil {
		return fmt.Errorf("stop service: %w", err)
	}
	if exitCode != 0 {
		return cli.Exit("", exitCode)
	}
	return nil
}
