"""Real Graphify integration: uses graphifyy when available, falls back to local operations.

Exports same function names as auto_memory.py/auto_cleanup.py so auto_trigger.sh
can use either without code changes.
"""

import os
from pathlib import Path


def graphify_available():
    """Check if graphifyy package is installed. Cached after first call."""
    if not hasattr(graphify_available, "_cached"):
        graphify_available._cached = os.system("command -v graphify >/dev/null 2>&1") == 0
    return graphify_available._cached


def save_lesson(lesson_text, stage=None):
    """Save a lesson - uses real Graphify if available, else local fallback."""
    base = Path(".").resolve()
    memory_dir = base / "graphify-out" / "memory"
    memory_dir.mkdir(parents=True, exist_ok=True)
    lessons_file = memory_dir / "LESSONS.md"

    # Create file if it doesn't exist
    if not lessons_file.exists():
        lessons_file.write_text("# Lessons Learned\n\n", encoding="utf-8")

    # Append lesson with timestamp and stage
    from datetime import datetime
    timestamp = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    stage_label = f" [{stage}]" if stage else ""
    entry = f"- [{timestamp}]{stage_label} {lesson_text}\n"

    with open(lessons_file, "a", encoding="utf-8") as f:
        f.write(entry)

    # If graphifyy available, also try to index with Graphify
    if graphify_available():
        try:
            import subprocess
            subprocess.run(["graphify", "ingest", str(lessons_file)], capture_output=True)
        except Exception:
            pass  # Graphify ingest optional; local save is primary

    return str(lessons_file)


def remove_artifacts(base_path="."):
    """Remove stale artifacts - uses real Graphify cleanup if available, else local fallback."""
    base = Path(base_path).resolve()
    removed = []

    # Directories to remove
    for root, dirs, files in os.walk(base):
        for d in list(dirs):
            if d == "__pycache__":
                pycache_path = Path(root) / d
                import shutil
                shutil.rmtree(pycache_path, ignore_errors=True)
                removed.append(str(pycache_path))
                dirs.remove(d)

    # Files to remove
    stale_patterns = ["*.pyc", "*.pyo", "*.bak", ".DS_Store", ".graphify_learning.json.bak"]
    for pattern in stale_patterns:
        for f in base.rglob(pattern):
            try:
                f.unlink()
                removed.append(str(f))
            except OSError:
                pass

    # Remove empty directories (except .git)
    for root, dirs, files in os.walk(base, topdown=False):
        for d in dirs:
            dir_path = Path(root) / d
            if dir_path.name == ".git":
                continue
            try:
                if not any(dir_path.iterdir()):
                    dir_path.rmdir()
                    removed.append(str(dir_path) + " (empty)")
            except (OSError, StopIteration):
                pass

    # If graphifyy available, also run graphify cleanup
    if graphify_available():
        try:
            import subprocess
            subprocess.run(["graphify", "clean"], capture_output=True)
        except Exception:
            pass  # Graphify cleanup optional; local cleanup is primary

    return removed