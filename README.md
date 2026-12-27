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

## Server boundaries

The reusable Go packages live in [internal/framework](internal/framework).
They can import one another and external dependencies. A depguard rule in
[golangci-lint](.golangci.yaml) prevents imports back into the application,
including from framework tests. Tests that exercise the generated workshop
schema live alongside the application.

| Concern | Framework | Lending Library |
| --- | --- | --- |
| Identity | `identity.ID[K]`, SQL encoding and global node IDs | [Kinds and prefixes](internal/lending/kinds.go), borrowing rules |
| Storage | Instrumented SQLite connections, cursor plugin | [Schema, migrations, queries and writes](internal/store), [seed data](internal/seed) |
| GraphQL | gqlgen hooks, Relay records, connections and refetch registry | [Schema](graph/schema.graphql), [generated models and resolvers](internal/graph) |
| Data loading | Operation caches and sibling batching | Typed queries, conversions and relationship declarations beside each resolver |
| Service | CLI, configuration, HTTP, persisted queries, tracing and Fx lifecycle | [Service name, assets and provider wiring](internal/daemon/module.go) |

At startup the application supplies a `service.App`. Its Fx module builds
the store from the framework's `*sql.DB` and provides a
`graphql.ExecutableSchema`. The [GraphQL module](internal/graph/module.go)
registers the typed refetch loaders. The service name determines the default
database file, environment prefix and trace service name.

At generation time [sqlc.yaml](sqlc.yaml) supplies the Go package and the
import path for the application's ID kinds. The [generator entry point](internal/graph/generate/main.go)
passes the sqlc package path to `graphgen.Generate`. Keep schema bindings in
[gqlgen.yml](gqlgen.yml) and generated code in the application.

## SQLite

`mise run run` applies pending Atlas migrations before starting the service.
The default database is `lending-library.db` in the repo root. Git ignores it
and its SQLite sidecars. A fresh database is empty. The demo uses its own
fixtures and leaves the SQLite database untouched.

To try the service with sample data, run `mise run db:seed` before starting
it. This applies the Atlas migrations and seeds an empty workshop with 250
items in 12 categories, 80 members, 5,000 returns across three years, and 50
active loans. At seed time, 10 loans are overdue. Try returning cordless drill
`EQ-1042`, checking out its twin `EQ-1043`, or lending to Marcus Chen, who
already has five loans.

The task uses `LENDING_LIBRARY_DATABASE__PATH` or the default file. It refuses
to replace existing workshop data unless you pass `--reset`. The reset and
inserts run in one transaction and preserve Atlas migration history.

```sh
mise run db:seed -- --reset  # replace workshop data using the current time
mise run db:seed -- --reset --as-of 2026-12-21T15:00:00Z
```

Use the same RFC3339 reference time to reproduce the same IDs and dates.
The service still computes overdue status using its current clock.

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
`lending.LoanID(ulid.Make())`. SQLite stores the 16 raw bytes. The generated
queries use [model-specific IDs](internal/lending/kinds.go) for primary and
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

Choose **Extend loan** on the equipment or active loan page. The calendar
defaults to seven days after the current due date or today, whichever is
later. Saving immediately updates the due date and clears any overdue badge.
Relay rolls back the change if the request fails and shows an error.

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
a member, loan, equipment item or category. Categories are also available via
`categories { id name }`.

The member detail page defers active loans and borrowing history separately.
Both lists show the newest checkouts first, breaking ties by descending loan
ID. History includes returns. Each list has its own cursor and total count.

```graphql
query MemberDetail($id: ID!, $after: String) {
  member(id: $id) {
    name
    status
    activeLoans(first: 5) {
      totalCount
      edges { node { equipment { name assetTag } dueAt isOverdue } }
    }
    loanHistory(first: 10, after: $after) {
      totalCount
      edges { node { equipment { name } checkedOutAt returnedAt } }
      pageInfo { hasNextPage endCursor }
    }
  }
}
```

The equipment directory combines a name or asset tag search with category
and availability filters. Use a category ID from `categories`. Keep all three
filters fixed when passing the end cursor to the next page.

```graphql
query EquipmentDirectory($category: ID, $after: String) {
  equipment(search: "drill", categoryId: $category, availability: ON_LOAN,
            first: 10, after: $after) {
    edges {
      node {
        id name assetTag category { name } availability
        currentLoan { borrower { name } dueAt isOverdue }
      }
    }
    pageInfo { hasNextPage endCursor }
    totalCount
  }
}
```

Use `equipmentItem(id: ...)` or `node(id: ...)` for a single item. The detail
page defers `currentLoan` and `loanHistory` separately. History includes the
current loan and uses the same checkout order as member history. The directory
filters and page stay in the URL while you browse an item and its loans.

The loan directory lists the newest checkouts first, breaking ties by descending
loan ID. `ALL` is the default. `ACTIVE` includes overdue loans, `OVERDUE` lists
only unreturned loans past their due time, and `RETURNED` includes every return,
even if it was late. Keep the filter fixed when paging.

```graphql
query LoanDirectory($filter: LoanFilter! = ALL, $after: String) {
  loans(filter: $filter, first: 10, after: $after) {
    edges {
      node {
        id status isOverdue checkedOutAt dueAt returnedAt
        equipment { name assetTag }
        borrower { name }
      }
    }
    pageInfo { hasNextPage endCursor }
  }
}
```

Use `loan(id: ...)` or `node(id: ...)` for a single loan. The directory batches
equipment and borrowers separately. Request `totalCount` to count all matches
before pagination. The count, page and `isOverdue` use the operation start time.

The workshop overview shows all seven counts, the five newest checkouts that
are overdue, and the five most recent events. The count and overdue preview
use the same cutoff as the loan directory. The preview uses the normal
`loans(filter: OVERDUE)` connection, so its size doesn't limit the count.

```graphql
query Workshop {
  overview {
    id equipmentCount availableEquipmentCount equipmentUnderMaintenanceCount
    memberCount loanCount activeLoanCount overdueLoanCount
    recentActivity(limit: 5) {
      id kind occurredAt dueAt
      loan { id dueAt equipment { name } borrower { name } }
    }
  }
  loans(filter: OVERDUE, first: 5) {
    edges { node { id equipment { name } borrower { name } dueAt } }
  }
}
```

Events sort by descending occurrence time, then descending ID. An event's
`dueAt` preserves the due date recorded at the time. Its `loan` reflects
later extensions and returns. Refetch either an event or the singleton
overview with `node(id: ...)`. An activity-only query skips the count query.

Checkout requires a serviceable item with no current loan, an active member
with fewer than five open loans (including overdue loans), and a future due
time. SQLite takes the write lock before checking these rules. Each successful
checkout, extension or return commits the loan, any condition change and
one activity event together.

```graphql
mutation Checkout($input: CheckOutEquipmentInput!) {
  checkOutEquipment(input: $input) {
    __typename
    ... on LoanChange {
      loan { id dueAt borrower { name activeLoanCount } }
      activity { kind occurredAt dueAt }
      overview { activeLoanCount availableEquipmentCount }
    }
    ... on UserError { message }
    ... on EquipmentOnLoanError { equipment { currentLoan { borrower { name } } } }
    ... on LoanLimitReachedError { limit }
  }
}

mutation Extend($input: ExtendLoanInput!) {
  extendLoan(input: $input) {
    __typename
    ... on LoanChange {
      loan { id dueAt isOverdue }
      activity { kind dueAt }
    }
    ... on UserError { message }
    ... on LoanAlreadyReturnedError { loan { id returnedAt } }
  }
}

mutation Return($loanId: ID!, $condition: EquipmentCondition) {
  returnLoan(loanId: $loanId, condition: $condition) {
    __typename
    ... on LoanChange { loan { id returnedAt equipment { condition } } }
    ... on UserError { message }
    ... on LoanAlreadyReturnedError { loan { id returnedAt } }
  }
}
```

Pass `equipmentId`, `memberId` and an RFC 3339 `dueAt` in the checkout input.
To extend an active loan, pass `loanId` and a new `dueAt` later than both
the current time and the stored deadline. This works for overdue loans too.
Omit the return condition to preserve it, or pass `UNDER_MAINTENANCE` to
keep the item out of circulation. A repeated return leaves the first return
and the item's condition intact.

Expected rejections implement `UserError` and record no activity. Unexpected
failures use GraphQL field errors. Relay merges the returned records into
the open page and refreshes cached filters, histories and overview data on
the next visit.

The Go service still leaves `updateEquipment` and `setMemberStatus` unimplemented.

`GET /healthz` returns HTTP 200 without calling a resolver.

Set `http.listen` in a [YAML configuration file](config.example.yaml) passed to
`serve --config`, set `LENDING_LIBRARY_HTTP__LISTEN`, or pass `serve --listen`.
Flags override environment variables, which override the file. Set
`LENDING_LIBRARY_LOGGING__LEVEL` to change the log level.

After editing [the shared schema](graph/schema.graphql) or changing store IDs,
run `mise run generate:graphql`. This runs sqlc first, then uses the
[gqlgen model hooks](internal/framework/graphgen/models.go) to generate the server
and models. Commit the updated generated files together.

For each GraphQL `Node` with a same-named sqlc struct, the generator reads
the kind from its `ID` field and embeds `relay.Record[K]`. Use
`Record: relay.NewRecord(row.ID)` in the conversion function. The
GraphQL `id` field derives its prefixed ULID
from that value. Other typed IDs on the row, such as `Loan.MemberID`,
stay available to Go resolvers without appearing in the GraphQL schema.

GraphQL IDs contain a nonempty prefix, an underscore, and a ULID. Parsing
doesn't require a registry. Use `identity.As[lending.EquipmentKind](id)`
to check the prefix and recover a typed ID, or pass a typed loader to
`relay.LoadByNodeID(ctx, id, loader.Load)` to infer the kind.

Keep each model's converter, batch query and resolvers together, as in
[category.go](internal/graph/category.go). For queries returning at most one
row per key, pass the sqlc method and a row-to-key/value function to
[`loader.NewIndexed`](internal/framework/loader/loader.go). Use `loader.NewGrouped` for
ordered rows per key, including keys with no results. Register a node's
Relay refetch path with `relay.ProvideNode` in the
[GraphQL module](internal/graph/module.go). Fx builds the prefix index at
startup. Each operation creates only the loaders it uses.

### Batching through lists and Relay connections

The [gqlgen adapter](internal/framework/batch/gqlgen.go) groups the visible
parents of a selected field. For example, [Loan.equipment](internal/graph/loan.go)
uses the equipment loader with a key extracted from each loan.

```go
var loanEquipment = batch.By(equipmentByID, func(l *model.Loan) lending.EquipmentID {
    return l.EquipmentID
})

func (r loanResolver) Equipment(ctx context.Context, loan *model.Loan) (*model.Equipment, error) {
    return loanEquipment.Load(ctx, r.db, loan)
}
```

The first invocation reads the sibling nodes from gqlgen's field context
and loads the group's keys together. This works for a plain list such as
[`recentActivity`](internal/graph/activity.go) and for the visible nodes of
a Relay connection. Each resolver receives its own value
or error. A standalone object forms a group of one. Use `batch.Value` for
scalars and `batch.Connection` for nested connections. Each page keeps its own
cursors and lookahead. Its visible nodes join the other pages' visible nodes
for the next selected field.

For example, the [nested directory test](internal/daemon/member_batch_test.go)
loads members, active counts, active loan pages, equipment and categories
in five SQL statements. Omitting the equipment fragment leaves three.
gqlgen still handles fragments, aliases, deferred responses and error paths.

Groups follow field occurrences within one operation. The [gqlgen integration
test](internal/graph/batch_integration_test.go) checks the actual keys sent to
the loader. For example, two aliased lists containing A/B and B/C issue two
fetches. Whichever list runs first reserves B, even if B has no matching row.
Each query takes up to 500 distinct keys. Include every argument affecting
the lookup in the loader source.

Declare each [relationship](internal/framework/batch/batch.go) once. Two fields
can use the same loader with different keys in one resolver. For example,
looking up a kit's primary items A/B and backups B/C computes both sets and
fetches B once. Only the returned relationship supplies the next group.

The [equipment resolver](internal/graph/equipment_loans.go) uses `When` to
skip items under maintenance. Availability and current loan share the same
lookup, including when there is no open loan. The [equipment tests](internal/daemon/equipment_test.go)
check that a mixed page with categories and current borrowers takes four
statements when requesting just the equipment connection.

```go
var currentLoan = batch.By(currentLoanByEquipment, equipmentKey).
    When(func(_ context.Context, item *model.Equipment) (bool, error) {
        return item.Condition == model.EquipmentConditionServiceable, nil
    })
```

Checks receive the operation context and each parent before key extraction,
including on cache hits. A false result skips the lookup and returns the
field's zero value. An error follows that parent's GraphQL path. The
[relationship tests](internal/graph/batch_relationship_test.go) check both
the response and the keys sent to the data source.

Each top-level mutation gets a fresh scope. The adapter discards pre-write
reads before gqlgen resolves the payload. If a resolver needs to read again
after committing a write, call `batch.AfterWrite(ctx)` and obtain loaders
from their factories again.

### Pagination

For forward connections, `mise run generate:sql` builds the
[cursor plugin](internal/framework/cmd/sqlc-cursors) and runs it alongside sqlc's Go
generator. The [gqlgen hook](internal/framework/graphgen/cursors.go) binds a root
connection's `after: String` argument to the cursor generated for
`List<FieldName>`. For example, `Query.members` receives
`*store.ListMembersCursor`. Nested fields returning the same connection
share the root cursor type, so loan histories accept `*store.ListLoansCursor`.
The schema and Relay variables still use strings.

gqlgen decodes the [cursor](internal/framework/pagination/cursor.go) and checks the
node kind before calling the resolver. In [members](internal/graph/member.go),
`params.SetAfter(*after)` copies its typed keys into the SQL parameters.
Pass `store.Member.ListMembersCursor` to `relay.ForwardEdges` to produce the
matching cursor from each visible row.

For [nested loan pages](internal/graph/loan_page.go), the loader source includes
the page size and decoded cursor value. Parents requesting the same page of
the same relationship share one query. The SQL applies the limit inside each
member or equipment item's subquery so each gets an independent lookahead row.
Counts ignore pagination and the active count is shared with `Member.activeLoanCount`.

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
`relay.Edge[Member]`. The [connection helpers](internal/framework/relay/forward.go)
use one extra row to detect the next page, encode each visible cursor as
URL-safe base64 over CBOR, and reuse the first and last strings in `PageInfo`.

Nodes without a matching row keep an `identity.NodeID` field. For a
singleton, use the zero ULID in its own namespace, for example
`model.WorkshopOverview{ID: identity.SingletonID[lending.WorkshopOverviewKind]()}`.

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
