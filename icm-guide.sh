#!/bin/bash
# /icm-guide - Agent workflow that auto-triggers memory persistence and cleanup
# This is the REAL trigger point during normal operation.
# Usage: ./icm-guide.sh (or /icm-guide in agent)
set -e

# Auto-start the background trigger if not already running
BG_PID_FILE="$HOME/.icm_agent_bg.pid"
if [ -f "$BG_PID_FILE" ] && kill -0 "$(cat "$BG_PID_FILE" 2>/dev/null)" 2>/dev/null; then
  echo "[i] Auto-trigger already running (PID $(cat "$BG_PID_FILE"))"
elif [ -f "graphify/auto_trigger.sh" ]; then
  echo "[i] Starting auto-trigger background loop..."
  source "graphify/auto_trigger.sh"
else
  echo "[i] auto_trigger.sh not found - skipping background loop"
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
echo "[3] Auto-save lesson for 02-planning stage..."
python3 graphify/auto_memory.py "Read ICM 02-planning: chose numbered folder approach" "02-planning"

# Step 4: Auto-cleanup stale artifacts (NO make clean)
echo ""
echo "[4] Auto-cleaning stale artifacts..."
python3 graphify/auto_cleanup.py

echo ""
echo "=== ICM GUIDE COMPLETE ==="