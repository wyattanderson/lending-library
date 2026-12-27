// Command seed populates an Atlas-migrated development database.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/urfave/cli/v3"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/wyattanderson/lending-library/internal/framework/sqlite"
)

func main() {
	cmd := &cli.Command{
		Name:  "seed",
		Usage: "Populate a local workshop with synthetic lending history",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "database-path", Required: true, Usage: "migrated SQLite file"},
			&cli.BoolFlag{Name: "reset", Usage: "replace all workshop data"},
			&cli.TimestampFlag{
				Name: "as-of", Usage: "reference time in RFC3339 format (defaults to now)",
				Config: cli.TimestampConfig{Layouts: []string{time.RFC3339}},
			},
		},
		Action: run,
	}
	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return fmt.Errorf("unexpected argument %q", cmd.Args().First())
	}
	path := cmd.String("database-path")
	db, err := sqlite.Open(path, noop.NewTracerProvider())
	if err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	if cmd.IsSet("as-of") {
		now = cmd.Timestamp("as-of").UTC()
	}
	err = seed(ctx, db, now, cmd.Bool("reset"))
	if err := errors.Join(err, db.Close()); err != nil {
		return fmt.Errorf("seed %s: %w", path, err)
	}
	fmt.Printf("Seeded %s as of %s\n", path, now.Format(time.RFC3339Nano))
	return nil
}
