// Command generate binds gqlgen's Relay nodes to sqlc's typed IDs.
package main

import (
	"errors"
	"fmt"
	"go/types"
	"log"
	"slices"

	"github.com/99designs/gqlgen/api"
	"github.com/99designs/gqlgen/codegen/config"
	"github.com/99designs/gqlgen/plugin/modelgen"
	"github.com/vektah/gqlparser/v2/ast"
)

const internal = "github.com/wyattanderson/lending-library/internal/"

func main() {
	cfg, err := config.LoadConfigFromDefaultLocations()
	if err != nil {
		log.Fatal(err)
	}
	nodes := nodeModels{cfg: cfg, keys: make(map[string][]*modelgen.Field)}
	plugin := &modelgen.Plugin{FieldHook: nodes.field, MutateHook: nodes.build}
	if err := api.Generate(cfg, api.ReplacePlugin(plugin)); err != nil {
		log.Fatal(err)
	}
}

type nodeModels struct {
	cfg *config.Config
	// Only models with an embedded RelayNode have an entry, even if they have no foreign keys.
	keys map[string][]*modelgen.Field
}

func (n nodeModels) field(
	td *ast.Definition, fd *ast.FieldDefinition, f *modelgen.Field,
) (*modelgen.Field, error) {
	if td.Kind != ast.Object || fd.Name != "id" || !slices.Contains(td.Interfaces, "Node") {
		return modelgen.DefaultFieldMutateHook(td, fd, f)
	}

	binder := n.cfg.NewBinder()
	row, err := binder.FindType(internal+"store", td.Name)
	if errors.Is(err, config.ErrTypeNotFound) {
		// Synthetic nodes like WorkshopOverview keep a regular identity.NodeID field.
		return modelgen.DefaultFieldMutateHook(td, fd, f)
	}
	if err != nil {
		return nil, err
	}
	kind, keys, err := rowIDs(row)
	if err != nil {
		return nil, fmt.Errorf("store.%s: %w", td.Name, err)
	}
	base, err := binder.FindType(n.cfg.Model.ImportPath(), "RelayNode")
	if err != nil {
		return nil, err
	}
	embedded, err := binder.InstantiateType(base, []types.Type{kind})
	if err != nil {
		return nil, err
	}
	n.keys[td.Name] = keys
	// An empty GoName makes the field anonymous in gqlgen's stock template.
	return &modelgen.Field{Type: embedded, Tag: `json:"-"`}, nil
}

func (n nodeModels) build(b *modelgen.ModelBuild) *modelgen.ModelBuild {
	for _, m := range b.Models {
		if keys, ok := n.keys[m.Name]; ok {
			m.Fields = append(m.Fields, keys...)
			// RelayNode supplies IsNode and GetID. Suppress only the redundant Go
			// methods, leaving GraphQL interface dispatch intact.
			m.Implements = slices.DeleteFunc(
				m.Implements,
				func(name string) bool { return name == "Node" },
			)
		}
	}
	return b
}

func rowIDs(row types.Type) (types.Type, []*modelgen.Field, error) {
	fields, ok := row.Underlying().(*types.Struct)
	if !ok {
		return nil, nil, errors.New("expected a sqlc struct")
	}
	var kind types.Type
	var keys []*modelgen.Field
	for field := range fields.Fields() {
		if field.Name() == "ID" {
			kind = idKind(field.Type())
			continue
		}
		t := field.Type()
		if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
			t = ptr.Elem()
		}
		if field.Exported() && idKind(t) != nil {
			keys = append(keys, &modelgen.Field{
				Name: field.Name(), GoName: field.Name(), Type: field.Type(), Tag: `json:"-"`,
			})
		}
	}
	if kind == nil {
		return nil, nil, errors.New("expected an ID field of type identity.ID[K]")
	}
	return kind, keys, nil
}

// Unwrap aliases such as identity.LoanID to find the phantom type argument.
func idKind(t types.Type) types.Type {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Name() != "ID" || n.Obj().Pkg().Path() != internal+"identity" ||
		n.TypeArgs().Len() != 1 {
		return nil
	}
	return n.TypeArgs().At(0)
}
