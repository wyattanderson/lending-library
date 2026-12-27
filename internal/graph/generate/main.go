// Command generate binds the lending schema to the workshop store.
package main

import (
	"log"

	"github.com/99designs/gqlgen/codegen/config"

	"github.com/wyattanderson/lending-library/internal/framework/graphgen"
)

func main() {
	cfg, err := config.LoadConfigFromDefaultLocations()
	if err != nil {
		log.Fatal(err)
	}
	if err := graphgen.Generate(
		cfg,
		"github.com/wyattanderson/lending-library/internal/store",
	); err != nil {
		log.Fatal(err)
	}
}
