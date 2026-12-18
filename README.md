# Lending Library

Lending Library is a small project for exploring frontend and backend patterns
through a fictional community workshop. A single action, like returning a drill,
changes its availability, the member's loan count, and the workshop overview.

The React and Relay frontend shares a GraphQL schema with the Go service built
with gqlgen. The backend uses SQLite, Atlas migrations, and sqlc.
The [project overview](docs/overview.md) describes the lending
rules, the app, and the scenarios we'll use to exercise that stack.

## Development

Start with mise. It manages Go, Node.js 24, pnpm, and the other project tools.
Frontend tasks install locked dependencies and generate the files they need.

```sh
mise trust
mise install
mise run ui:demo       # run the in-memory workshop with sample data
mise run build         # build the production binary into bin/
mise run run           # run the service in development mode
mise run test          # run tests with the race detector
mise run fmt           # format Go and frontend source
mise run lint          # lint Go source
mise run check         # build and run routine Go and frontend checks
```

## SQLite

`mise run run` applies pending Atlas migrations before starting the service.
The default database is `lending-library.db` in the repo root. Git ignores it
and its SQLite sidecars. A fresh database is empty. The demo uses its own
fixtures and leaves the SQLite database untouched.

When running the binary directly, run `mise run db:migrate` first. The service
opens an existing file relative to its working directory. Set
`LENDING_LIBRARY_DATABASE__PATH` to override the path for both Atlas and the
service. If you set `database.path` in YAML or pass `serve --database-path`,
point Atlas at the same file with the environment variable. The
systemd unit uses `/var/lib/lending-library` as its working directory.

Edit [schema.hcl](internal/store/schema.hcl) for table changes and
[queries/](internal/store/queries/) for query changes.

```sh
mise run db:diff -- add_example  # generate a named migration for review
mise run generate:sql           # regenerate Go from migrations and queries
mise run db:check               # check Atlas hashes, schema parity, and sqlc output
mise run db:migrate             # apply pending migrations to the local file
```

Commit migrations, `atlas.sum`, and generated Go together. `db:diff` formats
new migrations for sqlc before Atlas computes the checksum. After manually
editing an unapplied migration, run `mise exec -- atlas migrate hash --env local`.

The workshop tables use `WITHOUT ROWID`. Supply a ULID on insert, for example
`identity.LoanID(ulid.Make())`. SQLite stores the 16 raw bytes. The generated
queries use [model-specific IDs](internal/identity/kinds.go) for primary and
foreign keys, with pointers for optional filters and cursors. `String()`
returns the canonical ULID without a prefix. Timestamps are Unix microseconds.
Pass the same `AsOf` to page and count queries for a consistent overdue cutoff.

## Frontend

Run `mise run ui:demo` and open the URL printed by Vite. This mode uses MSW
and GraphQL.js to execute the UI queries against a small in-memory workshop.
On an available item's detail page, choose **New loan** and search by member
name or exact ID. Suspended members and members with five open loans appear
with a reason they can't borrow. The calendar defaults to seven days from
today. Loans are due at the end of the selected day in the browser's time zone.

Choose **Return item** on the equipment or active loan page to confirm a
return. Select **Under maintenance** if the item needs repair before its
next loan. Reloading the demo resets the sample data.

The app in [ui/](ui/) uses React 19, React Compiler, strict TypeScript, Vite 8,
Tailwind CSS 4, and Radix with a shadcn/ui component setup. TanStack Router owns
routes and search parameters. Relay owns GraphQL data.

```sh
mise run ui:dev        # use the real /graphql endpoint at 127.0.0.1:8080
mise run ui:generate   # rerun after editing GraphQL operations or the schema
mise run ui:check      # Prettier, ESLint, TypeScript, and Vitest
mise run ui:e2e        # install Playwright Chromium and test the demo
mise run ui:build      # build ui/dist/site without compiling Go
```

Run `mise exec -- pnpm -C ui add <package>` to add a frontend dependency.
Commit `ui/pnpm-lock.yaml` with dependency changes. The Relay artifacts and
route tree are generated locally. Each build regenerates `ui/dist/queries.json`
from the current Relay operations so removed queries lose their IDs. Go embeds
this mapping alongside the Vite assets. Only `ui/dist/site` is served at `/`.
Rebuild the binary after changing operations to keep the UI and server in sync.

## HTTP and GraphQL

The service listens on `127.0.0.1:8080`. Running `bin/lending-library serve`
defaults to production mode. The bundled UI sends the operation name, variables
and `extensions.persistedQuery` with `version: 1` and the Relay SHA-256 ID in
`sha256Hash`. In production, `/graphql` rejects unknown IDs and all query
text, including text sent alongside a known ID. The server never registers
queries from requests. GraphiQL and schema introspection are disabled.

`mise run run` passes `--production=false` for development. This enables
query text for Vite and GraphiQL while keeping the bundled UI working.
When starting the binary directly, you can also select development mode
with `production: false` in YAML or `LENDING_LIBRARY_PRODUCTION=false`.

In development, open [GraphiQL](http://127.0.0.1:8080/playground) to try the
member directory. A fresh database returns empty lists.

```graphql
query Directory($search: String, $after: String) {
  loanLimit
  members(search: $search, first: 10, after: $after) {
    edges { node { id name status activeLoanCount } }
    pageInfo { hasNextPage endCursor }
    totalCount
  }
}
```

Search accepts part of a name or the full `mem_` ID. For the next page, pass
`endCursor` as `after` with the same search. Active counts include overdue
loans. The directory and borrower picker omit `totalCount` to skip the count
query. Use `member(id: ...)` to refetch a member or `node(id: ...)` to refetch
a member or category. Categories are also available via `categories { id name }`.
Member loan connections and the remaining root fields are still disconnected.
`GET /healthz` returns HTTP 200 without calling a resolver.

Set `http.listen` in a [YAML configuration file](config.example.yaml) passed to
`serve --config`, set `LENDING_LIBRARY_HTTP__LISTEN`, or pass `serve --listen`.
Flags override environment variables, which override the file. Set
`LENDING_LIBRARY_LOGGING__LEVEL` to change the log level.

After editing [the shared schema](graph/schema.graphql) or changing store IDs,
run `mise run generate:graphql`. This runs sqlc first, then uses the
[gqlgen model hooks](internal/graph/generate/main.go) to generate the server
and models. Commit the updated generated files together.

For each GraphQL `Node` with a same-named sqlc struct, the generator reads
the kind from its `ID` field and embeds `model.RelayNode[K]`. Use
`RelayNode: model.NewRelayNode(row.ID)` in the conversion function. The
GraphQL `id` field derives its prefixed ULID
from that value. Other typed IDs on the row, such as `Loan.MemberID`,
stay available to Go resolvers without appearing in the GraphQL schema.

GraphQL IDs contain a nonempty prefix, an underscore, and a ULID. Parsing
doesn't require a registry. Use `identity.As[identity.EquipmentKind](id)`
to check the prefix and recover a typed ID, or pass a typed loader to
`graph.LoadByNodeID(ctx, id, loader.Load)` to infer the kind.

Keep each model's converter, batch query and resolvers together, as in
[category.go](internal/graph/category.go). For queries returning at most one
row per key, pass the sqlc method and a row-to-key/value function to
[`loader.NewIndexed`](internal/loader/loader.go). Use `loader.New` for custom
grouping. Register a node's Relay refetch path with `provideNode` in the
[GraphQL module](internal/graph/module.go). Fx builds the prefix index at
startup. Each operation creates only the loaders it uses.

For forward connections, `mise run generate:sql` builds the
[cursor plugin](internal/store/cursorgen) and runs it alongside sqlc's Go
generator. The [gqlgen hook](internal/graph/generate/cursors.go) binds a root
connection's `after: String` argument to the cursor generated for
`List<FieldName>`. For example, `Query.members` receives
`*store.ListMembersCursor`. Nested fields returning the same connection
share the root cursor type, so loan histories accept `*store.ListLoansCursor`.
The schema and Relay variables still use strings.

gqlgen decodes the [cursor](internal/pagination/cursor.go) and checks the
node kind before calling the resolver. In [members](internal/graph/member.go),
`params.SetAfter(*after)` copies its typed keys into the SQL parameters.
Pass `store.Member.ListMembersCursor` to `forwardEdges` to produce the
matching cursor from each visible row.

Follow [ListMembers](internal/store/queries/members.sql) for new paged queries.
The plugin recognizes `:many` queries with a nullable `after_id` cast to
`<model>_id_blob`. Return the model row and guard the tuple comparison with
`after_id IS NULL`. Use non-null text or integer columns followed by the
unique `id`, with `>` for ascending order or `<` for descending order.
Each key binds to a distinct `after_*` parameter. The plugin follows the
bindings, so `checked_out_at` can bind to `after_time`. The `SELECT` with
`LIMIT sqlc.arg(page_size)` and the outer result must use the same ordering.
`mise run db:check` rebuilds the plugin and checks the generated adapters.

The generator aliases standard Relay edges such as `MemberEdge` to
`model.Edge[Member]`. The [connection helpers](internal/graph/connection.go)
use one extra row to detect the next page, encode each visible cursor as
URL-safe base64 over CBOR, and reuse the first and last strings in `PageInfo`.

Nodes without a matching row keep an `identity.NodeID` field. For a
singleton, use the zero ULID in its own namespace, for example
`model.WorkshopOverview{ID: identity.SingletonID[identity.WorkshopOverviewKind]()}`.

## Local tracing

Start [OTel Desktop Viewer](https://github.com/CtrlSpice/otel-desktop-viewer)
and the service in separate terminals.

```sh
mise run traces         # open the viewer at http://127.0.0.1:8000
mise run run -- --trace # start the service with tracing enabled
```

Run `query Inventory { categories { id name } }` in
[GraphiQL](http://127.0.0.1:8080/playground). In the
[viewer](http://127.0.0.1:8000), open **Traces** and select a
`POST /graphql` request for `lending-library`. Expand `query Inventory` to
see the `Query.categories` resolver and `sqlite ListCategories` call. SQLite
spans include the SQL statement with placeholders for bound parameters.

Tracing is off by default. You can also enable it with `tracing: true` in YAML
or `LENDING_LIBRARY_TRACING=true`. The service sends OTLP/HTTP traces only to
`http://127.0.0.1:4318/v1/traces`. OTLP endpoint environment variables cannot
redirect them. If the viewer is unavailable, the service drops failed batches
and continues serving requests.

## Releases

```sh
mise run snapshot      # build Linux binaries into dist/ without publishing
mise run version:next  # preview the next semantic version
mise run tag-release   # tag HEAD and push the tag to trigger a GitHub release
```

GoReleaser checks require a Git remote. Snapshots also require a commit.
Tagging requires a clean working tree. Releases contain Linux amd64 and arm64
binaries and checksums.
