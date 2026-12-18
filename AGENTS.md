# Project guidance

- The goal is a framework-quality design. If you're uneasy about an approach
  or unsure it's a good idea, pause before implementing it. Explain the concern
  and tradeoffs, recommend a direction, and discuss it with the user first.
- Before the first tagged release, snapshots have no backwards-compatibility
  requirements unless explicitly instructed. If the repository has no release
  tags, prefer better designs over preserving compatibility with earlier snapshots.
- Strongly prefer events over polling. Poll only for observation gaps or necessary
  recovery, with a clear, limited purpose.
- Strongly prefer native APIs and direct interfaces (such as netlink) over shelling
  out, especially in daemon observation and reconciliation paths.
- Embed templates and other large static assets from files instead of large
  string constants.
- Keep model-specific queries, conversions, loaders, and resolvers together.
  Shared infrastructure such as GraphQL handlers and loader setup must stay
  model-agnostic. Register or inject model behavior at the composition boundary
  and avoid field allowlists or switches over specific models in shared code.
- Do not add defensive nil checks to internal constructors; callers own valid
  dependency wiring, and failures may surface naturally.
- Do not reject zero, negative, or otherwise nonsensical configuration values
  unless the product contract requires it; let the consuming operation fail.
- Use mise for tools and tasks, golangci-lint for linting/formatting, testify for
  test assertions, koanf for configuration, urfave/cli v3 for commands, and Uber
  Fx for dependency injection and lifecycle. Keep main thin and code in internal/.
- Use `mise run check` for routine validation and `mise run snapshot` for release
  changes. Keep tool versions and mise.lock in sync. Releases default to Linux
  binaries only; add packaging only when requested. Use conventional commits for
  semantic versioning.
