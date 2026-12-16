"""Auto-watcher: background polling that auto-triggers memory persistence and cleanup.

Runs in background, polls project directory periodically, and automatically:
- Saves lessons to graphify-out/memory/LESSONS.md after ICM stage completions
- Removes stale artifacts (__pycache__, *.pyc, *.bak, .DS_Store, empty dirs)
"""

import os
import sys
import time
import fnmatch
from pathlib import Path
from datetime import datetime


PROJECT_ROOT = Path(".").resolve()
INTERVAL_SECONDS = 30

# Track last-known state for change detection
_context_mtimes = {}
_artifact_checked = False


def get_context_mtimes():
    """Get modification times of all ICM CONTEXT.md files."""
    mtimes = {}
    icm_dir = PROJECT_ROOT / "icm"
    if icm_dir.exists():
        for folder in sorted(icm_dir.iterdir()):
            if folder.is_dir():
                ctx = folder / "CONTEXT.md"
                if ctx.exists():
                    mtimes[folder.name] = ctx.stat().st_mtime
    return mtimes


def detect_context_changes(current_mtimes):
    """Detect which ICM stages had CONTEXT.md modified since last check."""
    global _context_mtimes
    changed = []
    for stage, mtime in current_mtimes.items():
        if stage not in _context_mtimes or mtime > _context_mtimes.get(stage, 0):
            changed.append(stage)
    # Update tracked state
    _context_mtimes = current_mtimes
    return changed


def detect_stale_artifacts():
    """Detect if any stale artifacts exist in the project."""
    global _artifact_checked
    stale_patterns = {"__pycache__", "*.pyc", "*.pyo", "*.bak", ".DS_Store"}
    found_any = False
    for root, dirs, files in os.walk(PROJECT_ROOT):
        if ".git" in dirs:
            dirs.remove(".git")
        for d in dirs:
            if d == "__pycache__":
                found_any = True
                break
        if found_any:
            break
        for f in files:
            if f in ("*.pyc", "*.pyo", "*.bak", ".DS_Store") or f.endswith((".pyc", ".pyo", ".bak")) or f == ".DS_Store":
                found_any = True
                break
        if found_any:
            break
    _artifact_checked = True
    return found_any


def auto_save_lesson(lesson_text, stage=None):
    """Save a lesson to LESSONS.md automatically."""
    memory_dir = PROJECT_ROOT / "graphify-out" / "memory"
    memory_dir.mkdir(parents=True, exist_ok=True)
    lessons_file = memory_dir / "LESSONS.md"

    if not lessons_file.exists():
        lessons_file.write_text("# Lessons Learned\n\n", encoding="utf-8")

    timestamp = datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    stage_label = f" [{stage}]" if stage else ""
    entry = f"- [{timestamp}]{stage_label} {lesson_text}\n"

    # Deduplication: read existing entries and avoid exact duplicates
    existing_lines = []
    if lessons_file.stat().st_size > 0:
        with open(lessons_file, "r", encoding="utf-8") as f:
            existing_lines = f.read().split("\n")
    new_entry = f"- [{timestamp}]{stage_label} {lesson_text}"
    if new_entry not in existing_lines:
        with open(lessons_file, "a", encoding="utf-8") as f:
            f.write(entry)

    # Size limit: keep last 100 lines
    with open(lessons_file, "r", encoding="utf-8") as f:
        all_lines = f.readlines()
    if len(all_lines) > 100:
        header = all_lines[:2]
        tail = all_lines[-98:]
        with open(lessons_file, "w", encoding="utf-8") as f:
            f.writelines(header + tail)

    return str(lessons_file)


def auto_cleanup():
    """Remove stale artifacts from the project."""
    import shutil
    removed = []

    # Remove __pycache__ directories
    for dc in list(PROJECT_ROOT.rglob("__pycache__")):
        if dc.is_dir() and dc.name == "__pycache__":
            shutil.rmtree(dc, ignore_errors=True)
            removed.append(str(dc))

    # Remove stale files
    stale_patterns = ["*.pyc", "*.pyo", "*.bak", ".DS_Store"]
    for pattern in stale_patterns:
        for f in PROJECT_ROOT.rglob(pattern):
            try:
                if f.is_file() and f.name not in [".graphify_learning.json", "icm-context-index.json"]:
                    f.unlink()
                    removed.append(str(f))
            except (OSError, FileNotFoundError):
                pass

    # Remove empty directories (except .git)
    for d in list(PROJECT_ROOT.rglob("*/")):
        if d.name == ".git":
            continue
        try:
            if not any(d.iterdir()):
                d.rmdir()
                removed.append(str(d) + " (empty)")
        except (OSError, StopIteration):
            pass

    return removed


def watcher_loop():
    """Main watcher loop - runs in background."""
    print(f"👁️  Auto-watcher started, polling every {INTERVAL_SECONDS}s")
    print("   Press Ctrl+C to stop")

    while True:
        try:
            # Check for ICM CONTEXT.md changes
            current_mtimes = get_context_mtimes()
            changed_stages = detect_context_changes(current_mtimes)

            for stage in changed_stages:
                icm_dir = PROJECT_ROOT / "icm"
                for folder in sorted(icm_dir.iterdir()):
                    if folder.is_dir():
                        ctx = folder / "CONTEXT.md"
                        if ctx.exists() and ctx.stat().st_mtime == current_mtimes.get(folder.name, 0):
                            # Read lesson from CONTEXT.md or use default
                            lesson_text = f"Completed ICM stage {folder.name}"
                            auto_save_lesson(lesson_text, folder.name)
                            print(f"   🧠 Auto-saved lesson for stage {folder.name}")

            # Check for stale artifacts and cleanup
            if detect_stale_artifacts():
                removed = auto_cleanup()
                if removed:
                    print(f"   🧹 Auto-cleaned {len(removed)} stale artifact(s)")

        except Exception as e:
            print(f"   ⚠️  Watcher error: {e}")

        time.sleep(INTERVAL_SECONDS)


def main():
    """Start the auto-watcher."""
    import signal

    def signal_handler(signum, frame):
        print("\n🛑 Auto-watcher stopped")
        sys.exit(0)

    signal.signal(signal.SIGINT, signal_handler)
    signal.signal(signal.SIGTERM, signal_handler)

    print("=" * 50)
    print("icm-agent-memory Auto-Watcher")
    print("=" * 50)
    print("This will run in the background and auto-trigger:")
    print("  • Lesson persistence to graphify-out/memory/LESSONS.md")
    print("  • Stale artifact cleanup")
    print()
    print("Warning: This modifies the project environment during monitoring.")
    print("Press Ctrl+C to stop, then restart the agent workflow.")
    print()

    watcher_loop()


if __name__ == "__main__":
    main()