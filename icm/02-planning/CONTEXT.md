# Planning

## Approach
Use numbered ICM folders for sequencing. Each `CONTEXT.md` carries its role and facts. `ICM_RULES.md` is the single source of truth for commands and guardrails.

## Steps
1. Read `icm/01-problem/CONTEXT.md` for goal and constraints
2. Plan changes here and record decisions with `icm remember`
3. Implement in `cmd/icm/`, `editors/vscode/`, docs, and tests
4. Verify with `make docs-check`, `go test ./...`, and the extension checks in `TESTING.md`
5. Reflect and save lessons with `icm remember "text" <stage>`, then run `icm graph update .`

## Trade-offs
- Plain files are easy to read, diff, and commit, but have no query language; lesson writes use `LESSONS.lock`
- The graph engine is local and deterministic, with no model or network calls
- CLI and extension release on separate tags: `vX.Y.Z` and `extension-vX.Y.Z`
- AI summaries and session capture are opt-in and off by default
