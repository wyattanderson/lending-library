// Command go-service-template runs the service.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/wyattanderson/go-service-template/internal/daemon"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args))
}

func run(args []string) int {
	if err := newCommand().Run(context.Background(), args); err != nil {
		if err.Error() != "" {
			_, _ = fmt.Fprintln(os.Stderr, err)
		}
		if exitErr, ok := errors.AsType[cli.ExitCoder](err); ok {
			return exitErr.ExitCode()
		}
		return 1
	}
	return 0
}

func newCommand() *cli.Command {
	return &cli.Command{
		Name:    "go-service-template",
		Usage:   "Run a Linux Go service",
		Version: version,
		// Return errors so lifecycle cleanup completes before main exits.
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Commands:       []*cli.Command{daemon.Command()},
	}
}
