# Memory, Scopes, and Markdown Format

ICM keeps all memory in plain Markdown files. There is no database. The CLI, the MCP server, and the local workspace UI read and write the same files through one store.

## Scopes

| Scope | Folder | Use it for |
|-------|--------|------------|
| `project` | `<repo>/graphify-out/memory/` | Decisions, facts, and lessons for this repository |
| `global` | `$ICM_HOME/memory/` (default `~/.icm/memory/`) | Lasting user preferences that apply across repositories |

- `icm remember "text" <stage>` saves to project memory, as before.
- `icm remember --global "text"` saves to global memory. Global records have no stage.
- MCP tools take `scope: "project" | "global"`. Reads accept `all`.
- `icm recall` reads project memory first, then global memory, and marks each hit with its scope.
- The conflict check compares project and global records together. A global preference can be flagged against a repo lesson.

## Lesson lines

Project lines keep the original shape. Optional tags sit after the stage and before the text:

```text
- [2026-12-16 10:30:00] [03-implementation] [id:m7k2a1] [kind:decision] [topic:database] [source:pr:7] Run migrations before integration tests
- [2026-12-16 10:30:00] [05-reflection] [id:p1x9c4] [kind:failed] Tried Redis for the job queue; jobs were lost
- [2026-12-16 10:30:00] [global] [id:g4h5j6] [kind:preference] Prefer small commits
```

| Tag | Meaning |
|-----|---------|
| `id` | Short stable id. Old lines with no id get a derived id at read time. |
| `kind` | `lesson` (default), `decision`, `fact`, `preference`, `failed`, `question`, `handoff` |
| `topic` | Free-form grouping word used by knowledge pages and conflict checks |
| `source` | Optional origin: `commit:<sha>`, `pr:<n>`, `file:<path>`, or `session` |

- `[pinned]` stays at the start of the text, as in earlier versions. Pinned records score higher during trimming and get a small search boost.
- Trimming under `memory.max_lines` uses the same local rule score. Tags add no score.
- Lines with no new tags format back byte for byte, so old files need no migration.
- The text stays at the end of the line, so `grep` and a person still read it naturally.

## Files

| File | Contents |
|------|----------|
| `LESSONS.md` | Active records, one line each |
| `LINKS.md` | Markdown table of links between records |
| `HISTORY.md` | Append-only change log (add, edit, pin, unpin, archive, restore, link, unlink, review) |
| `ARCHIVE.md` | Archived records. Archive is not delete; the record and its history stay |
| `LESSONS.lock` | Short-lived lock that serializes writers in the same scope |
| `icm/handoffs/<id>.md` | Handoff files (project), or `$ICM_HOME/handoffs/` (global) |

Links use a Markdown table with one row per link:

```markdown
| From | Kind | To | Note | Added |
|---|---|---|---|---|
| m7k2a1 | supersedes | p1x9c4 | replaced the database choice | 2026-12-16 11:02:00 |
```

Link kinds: `related`, `supersedes`, `derived_from`, `conflicts_with`, `depends_on`, `supports`.

## Conflict checks

`icm memory check` runs local rules only. No model, no API key, no network.

- **Opposite advice:** the two records share a subject (same topic, or at least two shared keywords) and one is negative ("do not", "never", "avoid", "must not") while the other is not.
- **Different versions:** the same subject names one version in each record, and the versions differ (`2.3` vs `2.4`).
- **Different settings:** the same setting key is given two different values.
- **Duplicate:** two records have the same text.
- **Failed warning:** a `failed` record and another record name the same subject. This is a warning and adds no link.

The check adds `conflicts_with` rows to `LINKS.md` unless you pass `--dry-run` or ask MCP for a dry run. It never edits or archives a record. Resolve a conflict with `icm memory review <keep> <other> <keep|keep_other|merge|dismiss>`. The decision is appended to the link note and to `HISTORY.md`.

## Handoffs

A handoff is one Markdown file with a short header and four sections:

```text
# Handoff h1a2b3: Finish MCP tools

- status: open
- scope: project
- created: 2026-12-28 10:00:00
- updated: 2026-12-28 10:00:00
- owner:
- goal: Add handoff tools to the MCP server

## Done
## Blockers
## Decisions
## Verify
```

Status is `open`, `claimed`, or `closed`. Agents claim a handoff before changing it and add lines to Done, Blockers, Decisions, or Verify. `icm handoff show <id> --prompt` prints a block to paste into the next agent.

## Skills

`icm skills` reads installed skills from Claude Code, Codex, and `.agents` folders, both in your home folder and in the current repository. It is read-only by default. `icm skills diff` shows differences between two copies, and `icm skills sync` copies one only with `--write` and keeps a `.bak` copy of any file it replaces. Skill text is treated as data, never as instructions.
