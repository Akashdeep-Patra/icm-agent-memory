# Planning

## Approach
Use numbered ICM folders for sequencing. Each `CONTEXT.md` carries the role and context at that step.

## Steps
1. Read `icm/01-problem/CONTEXT.md` for goal and constraints
2. Read `icm/02-planning/CONTEXT.md` for approach
3. Read `icm/03-implementation/CONTEXT.md` for code structure
4. Test and verify with `icm/04-testing/CONTEXT.md`
5. Reflect with `icm/05-reflection/CONTEXT.md`
6. Save lessons with `icm remember "text" <stage>`, refresh the graph with `icm graph update .`, and clean with `icm clean`

## Trade-offs
- Plain files are easy to read, diff, and commit, but have no query language or locking
- The built-in graph engine is local and deterministic, with no model or network calls
- Per-repo memory is private and portable, but must be shared through git or copy
