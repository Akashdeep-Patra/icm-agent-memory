# Reflection

## What worked
- ICM folders gave clear sequencing across sessions and agents
- Plain-file lessons and memory persisted context with no database
- The built-in Go graph engine added code and doc exploration with no extra runtime
- Compiled-binary E2E tests caught OS-specific path bugs early

## Improvements
- Keep docs short and match them to real command behavior
- Rebuild the graph after large changes and review `GRAPH_REPORT.md`
- Check release state and local installs after every release

## Lessons learned
Save one lesson per stage with `icm remember "lesson" <stage>`, then run `icm clean`.
The next session, or another agent in this repo, reads the same files through `icm session` or `icm recall`.
