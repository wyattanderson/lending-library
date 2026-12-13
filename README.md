# lending-library

Lending Library is a Linux service written in Go.

```sh
mise trust
mise install
mise run build         # build the development binary into bin/
mise run run           # run the service
mise run test          # run tests with the race detector
mise run fmt           # format Go source
mise run lint          # lint Go source
mise run check         # run all checks
mise run snapshot      # build Linux binaries into dist/ without publishing
mise run version:next  # preview the next semantic version
mise run tag-release   # tag HEAD and push the tag to trigger a GitHub release
```

Set `LENDING_LIBRARY_LOGGING__LEVEL` to configure the log level through the environment.

GoReleaser checks require a Git remote; snapshots also require a commit.
Tagging requires a clean working tree. Releases contain Linux amd64 and arm64
binaries and checksums.
