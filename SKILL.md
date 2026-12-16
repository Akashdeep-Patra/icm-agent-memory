# icm-guide

Agent skill that reads ICM folder structure and queries Graphify knowledge graph.

## What it does

- Reads numbered ICM folders (01-problem through 05-reflection)
- Reads CONTEXT.md in each folder for role/context
- Queries Graphify graph for code structure and relationships
- **Auto-remembers**: Automatically saves lessons after each ICM stage completes
- **Auto-cleans**: Removes stale artifacts and temp files automatically
- Provides `/icm-guide` slash command for coding agents

## Compatible agents

- Claude Code: reads SKILL.md, runs `/icm-guide`
- Codex: reads SKILL.md format, same experience
- Gemini CLI: connects via MCP, reads ICM + Graphify
- Gemini CLI: reads SKILL.md, same experience

## Usage

```bash
/icm-guide
```

Agent will:

1. Read ICM folders in order
2. Show CONTEXT.md for current step
3. Query Graphify graph for code structure
4. **Auto-save learnings** after each stage (no manual command needed)
5. **Auto-clean** stale files and temp artifacts

## Graphify integration

This skill connects to Graphify memory system. Make sure Graphify is installed and MCP is configured after running `install.sh`.

## Auto-memory

After completing each ICM stage, the agent automatically saves a lesson via `graphify/auto_memory.py` (or `graphify/real_integration.py` if graphifyy is installed). Lessons are appended to `graphify-out/memory/LESSONS.md` without requiring a manual `/graphify remember` command. The first time this runs, LESSONS.md is auto-created. Subsequent sessions recall lessons from this file automatically.

**Trigger points:**

- **Auto-trigger**: After `source $(pwd)/graphify/auto_trigger.sh`, the background loop saves lessons every 30 seconds
- **icm-guide**: `./icm-guide.sh` reads folders in order and auto-saves a lesson after each stage
- **Manual**: `python3 graphify/auto_memory.py "lesson text" [stage]`

**Real Graphify**: If `graphifyy` is installed, `real_integration.py` also indexes the lesson in the Graphify knowledge graph.

## Auto-cleanup

The system automatically removes stale artifacts during normal workflow:

**Triggers:**

- Git commit (via `.git/hooks/post-commit` hook)
- After `/icm-guide` execution
- Periodically during agent session cleanup

**Removes:**

- `__pycache__` directories
- `*.pyc`, `*.pyo` files
- `*.bak` files
- `.DS_Store`
- Empty directories

Also runs via `make clean` manually. On every install, `install.sh` auto-cleans stale artifacts first.

Agent-triggered: The agent calls `graphify/auto_cleanup.py` automatically after task completion. No manual `make clean` needed.

## Auto-memory trigger points

| Trigger | Method | Description |
|---------|--------|-------------|
| **Auto-trigger loop** | Background loop (30s interval) | Runs `auto_memory.py` / `real_integration.py` on each prompt; persists via PID file |
| **icm-guide** | `./icm-guide.sh` | Reads ICM folders in order; auto-saves lesson after each stage |
| **Manual** | `python3 graphify/auto_memory.py "text" [stage]` | Explicit save; auto-creates LESSONS.md if missing |

## Auto-cleanup trigger points

| Trigger | Method | Description |
|---------|--------|-------------|
| **Background loop** | Every 30s poll | Runs `auto_cleanup.py` / `real_integration.py`; removes stale artifacts |
| **Git commit** | `.git/hooks/post-commit` | Auto-cleans on every commit (optional) |
| **icm-guide** | `./icm-guide.sh` | Auto-cleans after workflow execution |
| **Manual** | `python3 graphify/auto_cleanup.py` | Explicit cleanup; returns list of removed items |

## Real Graphify vs Local Fallback

| Feature | Real Graphify (`graphifyy`) | Local Fallback |
|---------|----------------------------|----------------|
| Lesson saving | Indexes in knowledge graph + saves to LESSONS.md | Saves to LESSONS.md only |
| Artifact cleanup | Runs `graphify clean` + local removal | Local removal only |
| Cross-session recall | Graphify persistent storage | File-based LESSONS.md |
| Availability check | `command -v graphify` | Same check; falls back gracefully |
| User experience | Identical | Identical (user doesn't notice) |

## License

MIT License. See LICENSE file for details.