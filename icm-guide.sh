#!/bin/bash
# /icm-guide - Agent workflow that auto-triggers memory persistence and cleanup
# This is the REAL trigger point during normal operation.
# Usage: ./icm-guide.sh (or /icm-guide in agent)
set -e

# Auto-start the background trigger if not already running
if [ -z "${AUTO_TRIGGER_ACTIVE:-}" ]; then
  echo "[i] Starting auto-trigger background loop..."
  # Start background loop that runs auto-cleanup + auto-lesson check
  (
    while true; do
      # Auto-cleanup: remove stale artifacts
      python3 graphify/auto_cleanup.py 2>/dev/null || true
      # Auto-lesson check: check ICM CONTEXT.md modifications
      for folder in icm/01-problem icm/02-planning icm/03-implementation icm/04-testing icm/05-reflection; do
        if [ -f "$folder/CONTEXT.md" ]; then
          python3 graphify/auto_memory.py "Completed ICM stage $(basename $folder)" "$(basename $folder)" 2>/dev/null || true
        fi
      done
      sleep 30
    done &
  )
  export AUTO_TRIGGER_ACTIVE=1
  echo "   Auto-trigger started"
fi

echo "=== ICM GUIDE: Normal workflow with auto-memory and auto-cleanup ==="
echo ""

# Step 1: Read ICM folders in order
echo "[1] Reading ICM folders..."
for folder in icm/01-problem icm/02-planning icm/03-implementation icm/04-testing icm/05-reflection; do
    if [ -f "$folder/CONTEXT.md" ]; then
        echo "  → $folder/CONTEXT.md"
    fi
done

# Step 2: Auto-save lesson for problem stage (NO manual /graphify remember)
echo ""
echo "[2] Auto-saving lesson for 01-problem stage..."
python3 graphify/auto_memory.py "Read ICM 01-problem: defined goal and constraints" "01-problem"

# Step 3: Auto-save lesson for planning stage
echo ""
echo "[3] Auto-saving lesson for 02-planning stage..."
python3 graphify/auto_memory.py "Read ICM 02-planning: chose numbered folder approach" "02-planning"

# Step 4: Auto-cleanup stale artifacts (NO make clean)
echo ""
echo "[4] Auto-cleaning stale artifacts..."
python3 graphify/auto_cleanup.py

echo ""
echo "=== ICM GUIDE COMPLETE ==="