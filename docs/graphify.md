# Graphify Integration

Graphify is optional. The core memory and cleanup features work with plain files alone.

## With the binary

When `graphify` is on your PATH and `ICM_SKIP_GRAPHIFY` is not `1`, these commands run:

```bash
graphify update <project-root> --no-cluster
```

- `icm remember` runs it after saving a lesson.
- `icm guide` runs it after each saved lesson.

The call is best-effort. If it fails, lesson saving still succeeds. The binary does not install Graphify and does not require Python.

Disable the refresh for one run or a whole shell:

```bash
ICM_SKIP_GRAPHIFY=1 icm remember "Lesson without graph refresh"
export ICM_SKIP_GRAPHIFY=1
```

Check Graphify state:

```bash
icm status      # shows installed path or local fallback
icm doctor      # shows info line for Graphify
```

## Installing Graphify (optional)

The legacy Python workflow uses the `graphifyy` package and the `graphify` command. Existing project docs state that `graphifyy` needs Python 3.11.5 or newer:

```bash
pip3 install graphifyy
graphify --version
```

Graphify is not required for:

- Creating ICM folders
- Saving and reading lessons
- Cleaning stale artifacts
- Harness detection and connection
- Rule file generation

## Real Graphify vs local fallback

| Feature | Graphify installed | Local fallback |
|---------|--------------------|----------------|
| Lesson saving | Appends to `LESSONS.md` and runs `graphify update` | Appends to `LESSONS.md` only |
| Recall | Reads `LESSONS.md` | Reads `LESSONS.md` |
| Cleanup | Local removal of stale artifacts | Local removal of stale artifacts |
| Harness detection | Works | Works |
| Network or API key | Not needed | Not needed |

The user experience is the same. The only difference is the optional code graph refresh in `graphify-out/`.

## Legacy Python scripts

The cloned repo keeps the shell and Python implementation:

| File | Purpose |
|------|---------|
| `install.sh` | Create ICM folders, `LESSONS.md`, rule checks, optional Claude skill copy, start background loop |
| `icm-memory.sh` | Harness-neutral wrapper: `guide`, `remember`, `recall`, `clean`, `status`, `doctor`, `detect`, `session`, `connect`, `hook`, `help` |
| `icm-guide.sh` | Guided workflow entry point |
| `graphify/auto_memory.py` | Append lessons with dedup and size limit |
| `graphify/auto_cleanup.py` | Remove stale artifacts with path guardrails |
| `graphify/real_integration.py` | Detect Graphify and call it when available; otherwise use local files |
| `graphify/auto_trigger.sh` | Background loop every 60 seconds (lessons + cleanup) |
| `graphify/auto_watcher.py` | File watcher helper |
| `graphify/ingest.py` | Context ingestion helper |
| `graphify/config.json` | Graphify configuration |

The legacy scripts require bash and Python 3. They run against the repository they live in.

### Direct Python commands

```bash
# Save a lesson
python3 graphify/auto_memory.py "My lesson text" "01-problem"

# Clean stale artifacts
python3 graphify/auto_cleanup.py
```

### Background loop

`install.sh` sources `graphify/auto_trigger.sh` and stores a PID in `~/.icm_agent_bg.pid`. Each cycle:

1. Removes stale artifacts.
2. Checks for changed `CONTEXT.md` files and saves lessons when stage files change.

The loop stops when the terminal session ends or when you kill the PID.

## Git hook

`icm hook install` (or `./icm-memory.sh hook install`) adds `.git/hooks/post-commit`:

```sh
#!/bin/sh
# icm-agent-memory post-commit cleanup
(command -v icm >/dev/null 2>&1 && icm clean >/dev/null 2>&1) || python3 graphify/auto_cleanup.py >/dev/null 2>&1 || true
```

The hook works with either the binary or the legacy script. It refuses to overwrite a foreign hook.

## Generated files

| Path | Meaning |
|------|---------|
| `graphify-out/memory/LESSONS.md` | Plain-file lesson memory |
| `graphify-out/graph.json` | Graph output from Graphify when available |
| `graphify-out/cache/` | Graphify cache |
| `graphify-out/manifest.json`, `.graphify_*` | Graphify metadata |

Only `LESSONS.md` is required by the core workflow. The rest can be regenerated or ignored.
