package gqlserver

import (
	"context"
	"encoding/json"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/errcode"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// PersistedQueries resolves Relay IDs before gqlgen parses a document on any transport.
// Only the compiler populates Documents. Clients cannot register new queries.
type PersistedQueries struct {
	Documents  map[string]string
	Production bool
}

// ExtensionName identifies the extension to gqlgen.
func (PersistedQueries) ExtensionName() string { return "PersistedQueries" }

// Validate has no schema requirements. gqlgen validates the resolved document.
func (PersistedQueries) Validate(graphql.ExecutableSchema) error { return nil }

// MutateOperationParameters accepts the hash-only form of the persistedQuery extension.
func (q PersistedQueries) MutateOperationParameters(
	_ context.Context, params *graphql.RawParams,
) *gqlerror.Error {
	if params.Query != "" && !q.Production {
		return nil
	}
	extension, _ := params.Extensions["persistedQuery"].(map[string]any)
	id, _ := extension["sha256Hash"].(string)
	document, ok := q.Documents[id]
	if params.Query != "" || extension["version"] != json.Number("1") || id == "" || !ok {
		err := gqlerror.Errorf("provide a known persisted query ID without query text")
		errcode.Set(err, errcode.ValidationFailed)
		return err
	}
	params.Query = document
	return nil
}
