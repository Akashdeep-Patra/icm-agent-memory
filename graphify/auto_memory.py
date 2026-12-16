"""Auto-memory: automatically persist lessons without manual save command.

Called by the agent during normal workflow after completing a stage.
Appends a lesson to graphify-out/memory/LESSONS.md automatically.
"""

import os
import sys
from datetime import datetime
from pathlib import Path


def auto_save_lesson(lesson_text, stage=None):
    """Save a lesson to LESSONS.md automatically (no manual command needed)."""
    base = Path(".").resolve()
    memory_dir = base / "graphify-out" / "memory"
    memory_dir.mkdir(parents=True, exist_ok=True)
    lessons_file = memory_dir / "LESSONS.md"

    # Create file if it doesn't exist
    if not lessons_file.exists():
        lessons_file.write_text("# Lessons Learned\n\n", encoding="utf-8")

    # Append lesson with timestamp and stage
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


def main():
    if len(sys.argv) < 2:
        print("Usage: python3 graphify/auto_memory.py \"lesson text\" [stage]")
        sys.exit(1)

    lesson = sys.argv[1]
    stage = sys.argv[2] if len(sys.argv) > 2 else None
    result = auto_save_lesson(lesson, stage)
    print(f"Auto-saved lesson to {result}")


if __name__ == "__main__":
    main()