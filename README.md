# Lending Library

Lending Library is a small project for exploring frontend and backend patterns
through a fictional community workshop. A single action, like returning a drill,
changes its availability, the member's loan count, and the workshop overview.

The React and Relay frontend uses the shared GraphQL schema. The planned Go
backend uses gqlgen, SQLite, and sqlc. The [project overview](docs/overview.md) describes the lending
rules, the app, and the scenarios we'll use to exercise that stack.

## Development

Start with mise. It manages Go, Node.js 24, pnpm, and the other project tools.
Frontend tasks install locked dependencies and generate the files they need.

```sh
mise trust
mise install
mise run ui:demo       # run the read-only workshop with sample data
mise run build         # build the development binary into bin/
mise run run           # run the service
mise run test          # run tests with the race detector
mise run fmt           # format Go and frontend source
mise run lint          # lint Go source
mise run check         # build and run routine Go and frontend checks
```

## Frontend

Run `mise run ui:demo` and open the URL printed by Vite. This mode uses MSW
and GraphQL.js to execute the UI queries against a small in-memory workshop.
Explore the overview, search equipment, page through members, or filter loans
and select an item to see loan details. The demo runs independently of the Go service.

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
route tree are generated locally. The production build produces static assets
for the Go service to embed without a Node runtime or mock data.

Set `LENDING_LIBRARY_LOGGING__LEVEL` to configure the log level through the environment.

## Releases

```sh
mise run snapshot      # build Linux binaries into dist/ without publishing
mise run version:next  # preview the next semantic version
mise run tag-release   # tag HEAD and push the tag to trigger a GitHub release
```

GoReleaser checks require a Git remote. Snapshots also require a commit.
Tagging requires a clean working tree. Releases contain Linux amd64 and arm64
binaries and checksums.
