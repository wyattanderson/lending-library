// Package daemon composes the Lending Library service.
package daemon

import (
	"database/sql"

	"github.com/urfave/cli/v3"
	"go.uber.org/fx"

	"github.com/wyattanderson/lending-library/internal/framework/service"
	"github.com/wyattanderson/lending-library/internal/graph"
	"github.com/wyattanderson/lending-library/internal/store"
	"github.com/wyattanderson/lending-library/ui"
)

var application = service.App{
	Name:  "lending-library",
	Title: "Lending Library",
	Assets: service.Assets{
		Files:     ui.Assets,
		SiteDir:   "dist/site",
		QueryFile: "dist/queries.json",
	},
	Module: fx.Module("lending",
		graph.Module,
		fx.Provide(
			func(db *sql.DB) *store.Queries { return store.New(db) },
			store.NewLoanWriter,
		),
	),
}

// Command returns the Lending Library serve command.
func Command() *cli.Command { return application.Command() }
