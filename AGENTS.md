# Agent guidance

## Commits

- Make a separate Conventional Commit for each cohesive implementation segment of
  a change rather than combining the entire change into one commit.
- Use `type(scope): imperative summary`, with an appropriate type such as `feat`,
  `fix`, `test`, `docs`, or `chore`.
- Keep a segment's relevant code, tests, documentation, and generated artifacts
  together. Split shared-file changes between commits when necessary.
- Land dependencies first and keep each commit buildable. Run relevant checks
  before committing and report any verification limitations accurately.
- Stage only the intended segment; do not include unrelated or pre-existing user
  changes.
- Keep commits local. Do not push, amend, or rewrite existing history unless the
  user explicitly requests it.
