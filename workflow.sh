#!/bin/bash
# Realistic workflow: demonstrates automatic memory persistence and cleanup
# without invoking /graphify remember, make clean, or install.sh
set -e

echo "=== NORMAL WORKFLOW (no manual save/clean commands) ==="
echo ""

# Step 1: Simulate normal dev work that creates stale artifacts
echo "[1] Simulating normal dev work (creating stale artifacts)..."
mkdir -p src/__pycache__
echo "bytecode" > src/__pycache__/module.cpython-311.pyc
echo "more bytecode" > src/old_file.pyc
echo "backup" > config.json.bak
echo "mac junk" > .DS_Store
echo "   Created: __pycache__, *.pyc, *.bak, .DS_Store"

echo ""
echo "[2] Agent completes a task and auto-saves lesson (NO manual /graphify remember)..."
python3 graphify/auto_memory.py "Completed ICM stage 01-problem: defined goal and constraints" "01-problem"
echo "   Lesson auto-saved to LESSONS.md"

echo ""
echo "[3] Agent runs normal workflow step, auto-cleanup triggers (NO make clean)..."
python3 graphify/auto_cleanup.py
echo "   Stale artifacts auto-removed"

echo ""
echo "[4] Agent completes another stage, auto-saves another lesson..."
python3 graphify/auto_memory.py "Completed ICM stage 02-planning: chose numbered folder approach" "02-planning"

echo ""
echo "[5] Verifying automatic memory persistence..."
echo "   --- LESSONS.md contents ---"
cat graphify-out/memory/LESSONS.md

echo ""
echo "[6] Verifying stale artifacts removed..."
echo "   Remaining stale artifacts:"
find . -name "__pycache__" -o -name "*.pyc" -o -name "*.bak" -o -name ".DS_Store" 2>/dev/null | grep -v ".git" || echo "   (none found - auto-cleanup worked!)"

echo ""
echo "=== WORKFLOW COMPLETE ==="