#!/bin/bash
# Harness-neutral entry point for icm-agent-memory.
# Any agent harness (Claude Code, Cursor, Codex, Gemini CLI, or any tool that can run shell commands)
# can call this script. It always runs from the repo root, no matter the current directory.
#
# Guardrails:
# - Project root is found from this script's location, not from the current directory.
# - Never touches files outside the project root (except the git hook in this repo's .git/hooks).
# - Cleanup only removes generated artifacts, never .git or tracked files.
# - No network, no database, no MCP server, no API keys.
set -u

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$SCRIPT_DIR"
cd "$PROJECT_DIR" || { echo "error: cannot enter $PROJECT_DIR" >&2; exit 1; }

usage() {
  cat <<'EOF'
Usage: ./icm-memory.sh <command> [args]

Commands:
  guide                       Run the full ICM workflow (read folders, save lessons, clean)
  remember "<text>" [stage]   Save a lesson to graphify-out/memory/LESSONS.md
  recall                      Show saved lessons
  clean                       Remove stale artifacts (__pycache__, *.pyc, *.pyo, *.bak, .DS_Store, empty dirs)
  status                      Show project, Python, Graphify, loop, harness and lesson state
  doctor                      Check harness guardrails and prerequisites
  detect                      Print the detected agent harness (claude, cursor, codex, gemini, unknown)
  session                     Session start: detect harness, show rule file, print saved lessons
  connect [harness]           Connect this repo to a harness (auto, claude, cursor, codex, gemini, agents)
  hook install                Install the optional git post-commit cleanup hook (refuses to overwrite a foreign hook)
  hook uninstall              Remove the post-commit hook if this repo installed it
  help                        Show this help
EOF
}

if ! command -v python3 >/dev/null 2>&1; then
  echo "error: python3 not found. Install Python 3 and retry." >&2
  exit 1
fi

# Detect the running agent harness from environment variables, then from parent process names.
# This is a best-effort hint only. It never changes behavior; the plain-file system works anywhere.
detect_harness() {
  if [ -n "${CLAUDECODE:-}${CLAUDE_CODE_ENTRYPOINT:-}${CLAUDE_CODE:-}" ]; then
    echo claude; return
  fi
  if [ -n "${CURSOR_TRACE_ID:-}${CURSOR_AGENT:-}" ] || [ "${TERM_PROGRAM:-}" = "cursor" ]; then
    echo cursor; return
  fi
  if [ -n "${CODEX_HOME:-}${CODEX_SANDBOX:-}${CODEX_THREAD_ID:-}${CODEX_MANAGED_BY_NPM:-}" ]; then
    echo codex; return
  fi
  if [ -n "${GEMINI_CLI:-}${GEMINI_CLI_VERSION:-}${GCLI_SESSION_ID:-}" ]; then
    echo gemini; return
  fi
  local p="$PPID" comm
  local i
  for i in 1 2 3 4 5; do
    [ -z "$p" ] && break
    comm="$(ps -o comm= -p "$p" 2>/dev/null | tr '[:upper:]' '[:lower:]')"
    case "$comm" in
      *claude*) echo claude; return ;;
      *cursor*) echo cursor; return ;;
      *codex*) echo codex; return ;;
      *gemini*) echo gemini; return ;;
    esac
    p="$(ps -o ppid= -p "$p" 2>/dev/null | tr -d ' ')"
    if [ -z "$p" ] || [ "$p" = "0" ] || [ "$p" = "1" ]; then break; fi
  done
  echo unknown
}

rule_file_for() {
  case "$1" in
    claude) echo "CLAUDE.md" ;;
    gemini) echo "GEMINI.md" ;;
    cursor) echo ".cursor/rules/icm-agent-memory.mdc" ;;
    *) echo "AGENTS.md" ;;
  esac
}

cmd="${1:-help}"
if [ $# -gt 0 ]; then shift; fi

case "$cmd" in
  help|-h|--help)
    usage
    ;;

  guide)
    exec bash "$PROJECT_DIR/icm-guide.sh" "$@"
    ;;

  remember)
    if [ $# -lt 1 ] || [ -z "${1:-}" ]; then
      echo "error: lesson text is required" >&2
      echo "usage: ./icm-memory.sh remember \"lesson text\" [stage]" >&2
      exit 2
    fi
    python3 "$PROJECT_DIR/graphify/auto_memory.py" "$@"
    ;;

  recall)
    if [ -f "$PROJECT_DIR/graphify-out/memory/LESSONS.md" ]; then
      cat "$PROJECT_DIR/graphify-out/memory/LESSONS.md"
    else
      echo "(no lessons yet)"
    fi
    ;;

  clean)
    python3 "$PROJECT_DIR/graphify/auto_cleanup.py"
    ;;

  status)
    echo "project: $PROJECT_DIR"
    echo "harness: $(detect_harness)"
    echo "python3: $(python3 --version 2>&1)"
    if command -v graphify >/dev/null 2>&1; then
      echo "graphify: installed ($(command -v graphify))"
    else
      echo "graphify: not installed (local fallback is active)"
    fi
    BG_PID_FILE="$HOME/.icm_agent_bg.pid"
    if [ -f "$BG_PID_FILE" ] && kill -0 "$(cat "$BG_PID_FILE" 2>/dev/null)" 2>/dev/null; then
      echo "background loop: running (PID $(cat "$BG_PID_FILE"))"
    else
      echo "background loop: not running"
    fi
    if [ -f "$PROJECT_DIR/graphify-out/memory/LESSONS.md" ]; then
      echo "lessons file: $PROJECT_DIR/graphify-out/memory/LESSONS.md ($(grep -c '^- ' "$PROJECT_DIR/graphify-out/memory/LESSONS.md" 2>/dev/null || echo 0) lessons)"
    else
      echo "lessons file: not created yet"
    fi
    ;;

  detect)
    detect_harness
    ;;

  session)
    harness="$(detect_harness)"
    rule_file="$(rule_file_for "$harness")"
    echo "=== icm-agent-memory session ==="
    echo "harness: $harness"
    echo "rule file: $rule_file"
    echo ""
    echo "--- saved lessons ---"
    if [ -f "$PROJECT_DIR/graphify-out/memory/LESSONS.md" ]; then
      tail -n 30 "$PROJECT_DIR/graphify-out/memory/LESSONS.md"
    else
      echo "(no lessons yet)"
    fi
    echo ""
    echo "--- ICM stages ---"
    for folder in "$PROJECT_DIR"/icm/0*/; do
      [ -d "$folder" ] && echo "  $(basename "$folder")/CONTEXT.md"
    done
    echo ""
    echo "--- next steps ---"
    echo "  ./icm-memory.sh guide                        # run the workflow"
    echo "  ./icm-memory.sh remember \"text\" <stage>     # save a lesson"
    echo "  ./icm-memory.sh clean                        # clean stale artifacts"
    ;;

  connect)
    target="${1:-auto}"
    if [ "$target" = "auto" ]; then
      target="$(detect_harness)"
      [ "$target" = "unknown" ] && target="agents"
    fi
    case "$target" in
      claude)
        if [ ! -f "$PROJECT_DIR/CLAUDE.md" ]; then
          echo "error: CLAUDE.md missing from $PROJECT_DIR" >&2; exit 1
        fi
        mkdir -p "$HOME/.claude/skills/icm-guide"
        cp "$PROJECT_DIR/SKILL.md" "$HOME/.claude/skills/icm-guide/SKILL.md"
        echo "connected: claude"
        echo "  project rules: $PROJECT_DIR/CLAUDE.md"
        echo "  skill: $HOME/.claude/skills/icm-guide/SKILL.md"
        ;;
      cursor)
        if [ ! -f "$PROJECT_DIR/.cursor/rules/icm-agent-memory.mdc" ]; then
          echo "error: .cursor/rules/icm-agent-memory.mdc missing from $PROJECT_DIR" >&2; exit 1
        fi
        echo "connected: cursor"
        echo "  project rule: $PROJECT_DIR/.cursor/rules/icm-agent-memory.mdc"
        echo "  also present: $PROJECT_DIR/AGENTS.md"
        ;;
      codex|agents)
        if [ ! -f "$PROJECT_DIR/AGENTS.md" ]; then
          echo "error: AGENTS.md missing from $PROJECT_DIR" >&2; exit 1
        fi
        echo "connected: $target"
        echo "  project rule: $PROJECT_DIR/AGENTS.md"
        ;;
      gemini)
        if [ ! -f "$PROJECT_DIR/GEMINI.md" ]; then
          echo "error: GEMINI.md missing from $PROJECT_DIR" >&2; exit 1
        fi
        echo "connected: gemini"
        echo "  project rule: $PROJECT_DIR/GEMINI.md"
        ;;
      *)
        echo "error: unknown harness: $target" >&2
        echo "usage: ./icm-memory.sh connect [auto|claude|cursor|codex|gemini|agents]" >&2
        exit 2
        ;;
    esac
    ;;

  doctor)
    fail=0
    check() {
      if eval "$2" >/dev/null 2>&1; then
        echo "ok   - $1"
      else
        echo "FAIL - $1"
        fail=1
      fi
    }
    check "python3 is available" "command -v python3"
    check "ICM folders exist" "test -d '$PROJECT_DIR/icm/01-problem' && test -d '$PROJECT_DIR/icm/05-reflection'"
    check "core scripts exist" "test -f '$PROJECT_DIR/graphify/auto_memory.py' && test -f '$PROJECT_DIR/graphify/auto_cleanup.py' && test -f '$PROJECT_DIR/graphify/real_integration.py'"
    check "harness rule files exist" "test -f '$PROJECT_DIR/AGENTS.md' && test -f '$PROJECT_DIR/CLAUDE.md' && test -f '$PROJECT_DIR/GEMINI.md' && test -f '$PROJECT_DIR/.cursor/rules/icm-agent-memory.mdc'"
    check "harness guide exists" "test -f '$PROJECT_DIR/HARNESSES.md'"
    check "harness detection runs" "bash '$PROJECT_DIR/icm-memory.sh' detect >/dev/null"
    check "cleanup refuses unsafe base path" "python3 -c \"import sys; sys.path.insert(0,'$PROJECT_DIR/graphify'); import auto_cleanup as a; sys.exit(0 if a._is_safe_base('/') is False else 1)\""
    check "project root is set from script path" "test -f '$PROJECT_DIR/icm-memory.sh' && test -d '$PROJECT_DIR/icm'"
    echo ""
    if [ -f "$PROJECT_DIR/git-hooks/post-commit" ]; then
      echo "info - hook template: git-hooks/post-commit (install with ./icm-memory.sh hook install)"
    fi
    if [ "$fail" -ne 0 ]; then
      echo "doctor: some checks failed"
      exit 1
    fi
    echo "doctor: all checks passed"
    ;;

  hook)
    HOOK_FILE="$PROJECT_DIR/.git/hooks/post-commit"
    MARKER="# icm-agent-memory post-commit cleanup"
    sub="${1:-}"
    case "$sub" in
      install)
        if [ ! -d "$PROJECT_DIR/.git" ]; then
          echo "error: $PROJECT_DIR is not a git repository" >&2
          exit 1
        fi
        mkdir -p "$PROJECT_DIR/.git/hooks"
        if [ -f "$HOOK_FILE" ] && ! grep -qF "$MARKER" "$HOOK_FILE"; then
          echo "error: $HOOK_FILE already exists and is not managed by icm-agent-memory. Refusing to overwrite it." >&2
          echo "       Add this line to it manually: python3 graphify/auto_cleanup.py >/dev/null 2>&1 || true" >&2
          exit 1
        fi
        cat > "$HOOK_FILE" <<EOF
#!/bin/sh
$MARKER
python3 graphify/auto_cleanup.py >/dev/null 2>&1 || true
EOF
        chmod +x "$HOOK_FILE"
        echo "installed: $HOOK_FILE"
        ;;
      uninstall)
        if [ -f "$HOOK_FILE" ] && grep -qF "$MARKER" "$HOOK_FILE"; then
          rm -f "$HOOK_FILE"
          echo "removed: $HOOK_FILE"
        else
          echo "nothing to remove: no icm-agent-memory hook found"
        fi
        ;;
      *)
        echo "usage: ./icm-memory.sh hook install|uninstall" >&2
        exit 2
        ;;
    esac
    ;;

  *)
    echo "error: unknown command: $cmd" >&2
    usage >&2
    exit 2
    ;;
esac
