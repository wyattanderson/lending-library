// Command sqlc-cursors generates keyset cursor adapters alongside sqlc's Go queries.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"go/format"
	"reflect"
	"strings"
	"text/template"

	"github.com/sqlc-dev/plugin-sdk-go/codegen"
	"github.com/sqlc-dev/plugin-sdk-go/plugin"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
	"github.com/wyattanderson/lending-library/internal/framework/pagination"
)

//go:embed cursors.go.tmpl
var source string

func main() { codegen.Run(generate) }

type options struct {
	Package string `json:"package"`
	Kinds   string `json:"kinds"`
}

type adapter struct {
	Query string
	Model string
	Keys  []key
}

type key struct {
	Field string
	Param string
	Type  string
}

func generate(
	_ context.Context,
	request *plugin.GenerateRequest,
) (*plugin.GenerateResponse, error) {
	var opts options
	if err := json.Unmarshal(request.PluginOptions, &opts); err != nil {
		return nil, fmt.Errorf("decode sqlc-cursors options: %w", err)
	}
	var adapters []adapter
	for _, q := range request.Queries {
		var id *plugin.Column
		params := make(map[string]*plugin.Column)
		for _, p := range q.Params {
			params[fmt.Sprintf("?%d", p.Number)] = p.Column
			if p.Column.Name == "after_id" {
				id = p.Column
			}
		}
		if id == nil {
			continue
		}
		a, err := analyze(q, params, id)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", q.Filename, q.Name, err)
		}
		adapters = append(adapters, a)
	}

	var buf bytes.Buffer
	t := template.Must(template.New("cursors").Parse(source))
	data := struct {
		options
		Pagination string
		Adapters   []adapter
	}{opts, reflect.TypeFor[pagination.Cursor[identity.Kind, string]]().PkgPath(), adapters}
	if err := t.Execute(&buf, data); err != nil {
		return nil, err
	}
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return nil, err
	}
	return &plugin.GenerateResponse{Files: []*plugin.File{
		{Name: "cursors_gen.go", Contents: formatted},
	}}, nil
}

// Match sqlc's default spelling of snake_case fields, including the ID initialism.
func goName(name string) string {
	var out strings.Builder
	for part := range strings.SplitSeq(name, "_") {
		if part == "id" {
			out.WriteString("ID")
		} else if part != "" {
			out.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}
	return out.String()
}
