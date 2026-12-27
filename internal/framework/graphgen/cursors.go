package graphgen

import (
	"fmt"
	"go/types"
	"strings"

	"github.com/99designs/gqlgen/codegen"
	"github.com/99designs/gqlgen/codegen/config"
)

// cursorArgs runs after gqlgen binds schema types, before it emits Go.
// A root list query supplies the cursor for every use of its connection.
type cursorArgs struct{ storePath string }

func (cursorArgs) Name() string { return "cursorArgs" }

func (c cursorArgs) GenerateCode(data *codegen.Data) error {
	binder := data.Config.NewBinder()
	cursors := make(map[string]*config.TypeReference)
	for _, field := range data.QueryRoot.Fields {
		after := afterArg(field)
		if after == nil {
			continue
		}
		connection := field.Type.Name()
		cursor, err := binder.FindObject(c.storePath, "List"+field.GoFieldName+"Cursor")
		if err != nil {
			return fmt.Errorf("binding Query.%s after: %w", field.Name, err)
		}
		if prev := cursors[connection]; prev != nil &&
			!types.Identical(prev.Target, cursor.Type()) {
			return fmt.Errorf("incompatible cursor types for %s", connection)
		}

		// gqlgen omits generic type arguments from its helper names. Rename
		// a private copy for codegen only, leaving the schema's String intact.
		def := *after.TypeReference.Definition
		def.Name = connection + "After"
		ref := &config.TypeReference{
			Definition:  &def,
			GQL:         after.Type,
			GO:          types.NewPointer(cursor.Type()),
			Target:      cursor.Type(),
			IsMarshaler: true,
			IsContext:   true,
		}
		cursors[connection] = ref
		data.ReferencedTypes[ref.UniquenessKey()] = ref
	}

	for _, obj := range data.Objects {
		for _, field := range obj.Fields {
			if ref := cursors[field.Type.Name()]; ref != nil {
				if after := afterArg(field); after != nil {
					after.TypeReference = ref
				}
			}
		}
	}
	return nil
}

func afterArg(field *codegen.Field) *codegen.FieldArgument {
	if !field.IsResolver || !strings.HasSuffix(field.Type.Name(), "Connection") {
		return nil
	}
	for _, arg := range field.Args {
		if arg.Name == "after" && arg.Type.String() == "String" {
			return arg
		}
	}
	return nil
}
