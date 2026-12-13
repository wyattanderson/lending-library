# Lending Library

Lending Library is a small project for exploring frontend and backend patterns
through a fictional community workshop. A single action, like returning a drill,
changes its availability, the member's loan count, and the workshop overview.

The plan is to use React and Relay with a Go GraphQL backend built with gqlgen,
SQLite, and sqlc. The [project overview](docs/overview.md) describes the lending
rules, the app, and the scenarios we'll use to exercise that stack.

## Development

The repository currently contains the scaffolding for a Go service targeting
Linux. Use mise to install the tools and run project tasks.

```sh
mise trust
mise install
mise run build         # build the development binary into bin/
mise run run           # run the service
mise run test          # run tests with the race detector
mise run fmt           # format Go source
mise run lint          # lint Go source
mise run check         # run all checks
```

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
