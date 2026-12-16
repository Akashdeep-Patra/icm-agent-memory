#!/bin/bash
# Auto-trigger: runs auto-cleanup and lesson-save during normal operation
# Source it: source $(pwd)/graphify/auto_trigger.sh
# Keeps running in background; does not modify shell profiles.

set -e

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Determine which Python integration to use
if python3 -c "import sys; sys.path.insert(0, '$PROJECT_DIR'); from graphify.real_integration import save_lesson, remove_artifacts" 2>/dev/null; then
    INTEGRATION="real"
else
    INTEGRATION="local"
fi

# Start background poll loop that persists across commands
# This loop runs auto-cleanup and auto-lesson check every 30 seconds
BG_PID_FILE="$HOME/.icm_agent_bg.pid"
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
            # Auto-cleanup: remove stale artifacts
            if [ "$INTEGRATION" = "real" ]; then
                python3 -c "import sys; sys.path.insert(0, '$PROJECT_DIR'); from graphify.real_integration import remove_artifacts; remove_artifacts()" 2>/dev/null || true
            else
                python3 "$PROJECT_DIR/graphify/auto_cleanup.py" 2>/dev/null || true
            fi

            # Auto-lesson check: check ICM CONTEXT.md modifications
            local icm_dir="$PROJECT_DIR/icm"
            if [ -d "$icm_dir" ]; then
                for folder in "$icm_dir"/[0-9]*-*; do
                    if [ -d "$folder" ]; then
                        ctx="$folder/CONTEXT.md"
                        if [ -f "$ctx" ]; then
                            local lesson_text="Completed ICM stage $(basename "$folder")"
                            local stage_name="$(basename "$folder")"
                            if [ "$INTEGRATION" = "real" ]; then
                                python3 -c "import sys; sys.path.insert(0, '$PROJECT_DIR'); from graphify.real_integration import save_lesson; save_lesson('$lesson_text', '$stage_name')" 2>/dev/null || true
                            else
                                python3 "$PROJECT_DIR/graphify/auto_memory.py" "$lesson_text" "$stage_name" 2>/dev/null || true
                            fi
                        fi
                    fi
                done
            fi

            sleep 30
        done
    ) &
    local new_pid=$!
    echo "$new_pid" > "$BG_PID_FILE"
    disown "$new_pid" 2>/dev/null || true
    echo "🎯 Auto-trigger started (PID $new_pid, integration: $INTEGRATION)"
    echo "   • Background loop: auto-cleanup + auto-lesson every 30s"
    echo "   • Manual: use './icm-guide.sh' for full workflow"
}

# Start the background loop
start_bg_loop