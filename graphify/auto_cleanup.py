"""Auto-cleanup: remove stale artifacts during normal operation.

Called by the agent during normal workflow (not just install/make clean).
Removes pycache, .pyc, .pyo, .bak, .DS_Store, stale graphify files.
"""

import os
import sys
from pathlib import Path


def auto_cleanup(base_path="."):
    """Remove stale artifacts automatically. Returns list of removed items."""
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

    return removed


def main():
    removed = auto_cleanup()
    if removed:
        print(f"Auto-cleanup removed {len(removed)} stale artifact(s):")
        for r in removed:
            print(f"  - {r}")
    else:
        print("Auto-cleanup: no stale artifacts found")


if __name__ == "__main__":
    main()