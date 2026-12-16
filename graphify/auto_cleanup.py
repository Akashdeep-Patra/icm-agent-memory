"""Auto-cleanup: remove stale artifacts during normal operation.

Called by the agent during normal workflow (not just install/make clean).
Removes pycache, .pyc, .pyo, .bak, .DS_Store, stale graphify files.
"""

import os
import sys
from pathlib import Path


def _is_safe_base(base_path):
    """Guardrail: refuse unsafe cleanup roots (filesystem root or home directory)."""
    base = Path(base_path).resolve()
    if base == Path(base.anchor):
        return False
    try:
        if base == Path.home().resolve():
            return False
    except RuntimeError:
        pass
    return base.is_dir()


def auto_cleanup(base_path="."):
    """Remove stale artifacts automatically. Returns list of removed items."""
    if not _is_safe_base(base_path):
        raise ValueError(f"auto_cleanup: refusing unsafe cleanup path: {base_path}")
    base = Path(base_path).resolve()
    removed = []

    # Walk tree once, collect all paths
    all_dirs = []
    all_files = []
    for root, dirs, files in os.walk(base):
        # Skip .git
        if ".git" in dirs:
            dirs.remove(".git")
        for d in dirs:
            all_dirs.append(Path(root) / d)
        for f in files:
            all_files.append(Path(root) / f)

    # Remove __pycache__ directories
    for dc in [d for d in all_dirs if d.name == "__pycache__"]:
        import shutil
        shutil.rmtree(dc, ignore_errors=True)
        removed.append(str(dc))

    # Remove stale files in single pass
    import fnmatch
    stale_patterns = ["*.pyc", "*.pyo", "*.bak", ".DS_Store", ".graphify_learning.json.bak"]
    seen_files = set()
    for pattern in stale_patterns:
        for f in all_files:
            if fnmatch.fnmatch(f.name, pattern) and f not in seen_files:
                try:
                    f.unlink()
                    removed.append(str(f))
                    seen_files.add(f)
                except OSError:
                    pass

    # Remove empty directories (except .git) - bottom-up
    for d in sorted(all_dirs, key=lambda p: len(p.parts), reverse=True):
        if d.name == ".git":
            continue
        try:
            if not any(d.iterdir()):
                d.rmdir()
                removed.append(str(d) + " (empty)")
        except (OSError, StopIteration):
            pass

    return removed


def main():
    try:
        removed = auto_cleanup()
    except ValueError as exc:
        print(f"error: {exc}", file=sys.stderr)
        sys.exit(1)
    if removed:
        print(f"Auto-cleanup removed {len(removed)} stale artifact(s):")
        for r in removed:
            print(f"  - {r}")
    else:
        print("Auto-cleanup: no stale artifacts found")


if __name__ == "__main__":
    main()