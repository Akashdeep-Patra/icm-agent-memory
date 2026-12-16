#!/bin/bash
# Auto-trigger: runs auto-cleanup and lesson-save during normal operation
# Source it: source $(pwd)/graphify/auto_trigger.sh
# Keeps running in background; does not modify shell profiles.

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

# Determine which Python integration to use
if python3 -c "import sys; sys.path.insert(0, '$PROJECT_DIR/graphify'); from real_integration import graphify_available; raise SystemExit(0 if graphify_available() else 1)" 2>/dev/null; then
    INTEGRATION="graphify"
else
    INTEGRATION="local"
fi

BG_PID_FILE="$HOME/.icm_agent_bg.pid"
STATE_FILE="$HOME/.icm_agent_state"

start_bg_loop() {
    # Kill any existing loop first
    if [ -f "$BG_PID_FILE" ]; then
        local old_pid=$(cat "$BG_PID_FILE" 2>/dev/null)
        kill "$old_pid" 2>/dev/null || true
        rm -f "$BG_PID_FILE"
    fi

    # Start new background loop
    (
        while true; do
            # Single Python call handles both cleanup and state-aware lesson saving
            python3 -c "
import sys, os, time
sys.path.insert(0, '$PROJECT_DIR/graphify')
from pathlib import Path
if '$INTEGRATION' == 'graphify':
    from real_integration import save_lesson as auto_save_lesson, remove_artifacts as auto_cleanup
else:
    from auto_cleanup import auto_cleanup
    from auto_memory import auto_save_lesson

# Auto-cleanup
removed = auto_cleanup('$PROJECT_DIR')
if removed:
    print(f'Cleaned {len(removed)} artifacts')

# State-aware lesson saving: only when CONTEXT.md changed
state_file = Path('$STATE_FILE')
icm_dir = Path('$PROJECT_DIR') / 'icm'
current_mtimes = {}
if icm_dir.exists():
    for folder in sorted(icm_dir.iterdir()):
        if folder.is_dir():
            ctx = folder / 'CONTEXT.md'
            if ctx.exists():
                current_mtimes[folder.name] = ctx.stat().st_mtime

# Read last known state
last_mtimes = {}
if state_file.exists():
    try:
        import json
        last_mtimes = json.loads(state_file.read_text())
    except Exception:
        pass

# Only save lessons for changed stages
for stage, mtime in current_mtimes.items():
    if stage not in last_mtimes or mtime > last_mtimes.get(stage, 0):
        lesson_text = f'Completed ICM stage {stage}'
        auto_save_lesson(lesson_text, stage)
        print(f'Saved lesson for {stage}')

# Persist state
state_file.write_text(__import__('json').dumps(current_mtimes))
" 2>/dev/null || true

            sleep 60
        done
    ) >/dev/null 2>&1 &
    local new_pid=$!
    echo "$new_pid" > "$BG_PID_FILE"
    disown "$new_pid" 2>/dev/null || true
    echo "🎯 Auto-trigger started (PID $new_pid, integration: $INTEGRATION)"
    echo "   • Background loop: auto-cleanup + state-aware lesson saving every 60s"
    echo "   • Manual: use './icm-guide.sh' for full workflow"
}

# Start the background loop
start_bg_loop