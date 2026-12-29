# Implementation

## Code structure
- `cmd/icm/`: CLI commands, graph engine, MCP server, workspace UI, AI pipeline, and capture hooks
- `cmd/icm/capture.go`: capture queue, drainer, harness adapters, and `icm ai hook` commands
- `embed.go`, `assets/`: embedded templates, docs, and UI assets
- `docs/`: user guides; `docs_test.go` checks links, anchors, versions, and brand palette
- `editors/vscode/`: extension source, tests, and its own README and CHANGELOG
- `ui/`: embedded workspace UI source

## Rules
- Follow `ICM_RULES.md`. Keep the CLI a single static Go binary with no runtime dependency.
- Update docs and the matching CHANGELOG for user-facing changes.
- Run `make docs-check` after doc edits.
- Save non-obvious decisions with `icm remember "lesson" 03-implementation`.

## Workflow
- Run `icm session` before editing and `icm recall` to check earlier lessons.
- Update `graphify-out/memory/LESSONS.md` through `icm remember`, not by hand, unless fixing a mistake.
- Run `icm graph update .` after code or doc changes.
