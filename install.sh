#!/bin/bash
# Auto-setup: ICM folders + Graphify memory + Agent skills + Auto-memory + Auto-cleanup
set -e

echo "📦 Checking Graphify installation..."
if command -v graphify >/dev/null 2>&1; then
  echo "   Graphify already installed"
else
  echo "   Graphify not found - install with: pip3 install graphifyy"
  echo "   (ICM folders will still be created)"
fi

echo "🧹 Auto-cleaning old artifacts..."
# Remove stale graphify output and temp files
rm -rf graphify-out/__pycache__ .graphify_learning.json.bak
find . -name "__pycache__" -type d -exec rm -rf {} + 2>/dev/null || true
find . -name "*.pyc" -delete 2>/dev/null || true

echo "🏗️  Creating ICM folder structure..."
mkdir -p icm/01-problem icm/02-planning icm/03-implementation icm/04-testing icm/05-reflection

echo "📝 Creating initial CONTEXT.md files..."
# 01-problem
cat > icm/01-problem/CONTEXT.md << 'EOF'
# Problem

## Goal
Build reproducible agent setup with ICM folder structure + Graphify memory.

## Constraints
- Single GitHub repo clone anywhere
- Works with Claude, Gemini CLI, Codex
- Graphify local memory (no API costs)

## Starting Point
Clone this repo, run `./install.sh`, start agent.
EOF

# 02-planning
cat > icm/02-planning/CONTEXT.md << 'EOF'
# Planning

## Approach
Use numbered ICM folders for sequencing. CONTEXT.md carries role at each step.

## Steps
1. Read 01-problem/CONTEXT.md for goal and constraints
2. Read 02-planning/CONTEXT.md for approach
3. Read 03-implementation/CONTEXT.md for code structure
4. Run tests in 04-testing
5. Reflect in 05-reflection

## Trade-offs
- ICM folders give clear order but require learning folder numbers
- Graphify memory persists across sessions but needs initial indexing
EOF

# 03-implementation
cat > icm/03-implementation/CONTEXT.md << 'EOF'
# Implementation

## Code structure
- Functions and classes go in numbered folder order
- Graphify indexes code structure as knowledge graph
- Agent queries graph instead of grepping files

## Starting points
- Read 01-problem/CONTEXT.md first
- Then 02-planning/CONTEXT.md for approach
- Implement in order 03-implementation through 05-reflection
EOF

# 04-testing
cat > icm/04-testing/CONTEXT.md << 'EOF'
# Testing

## Test strategy
- Write tests that verify ICM folder structure
- Test Graphify graph building and querying
- Ensure lessons persist across sessions

## Test files
- Place test files in corresponding test directories
- Run `graphify install` to rebuild graph after changes
EOF

# 05-reflection
cat > icm/05-reflection/CONTEXT.md << 'EOF'
# Reflection

## What worked
- ICM folders provided clear sequencing
- Graphify memory persisted lessons across sessions

## Improvements
- Add more CONTEXT.md details for specific project types
- Customize Graphify ingest for project doc types

## Lessons learned
First session: index codebase with Graphify. Subsequent sessions: recall lessons automatically.
EOF

echo "🧠 Auto-memory: configuring automatic lesson saving..."
# Ensure graphify-out/memory directory exists for auto-saving lessons
mkdir -p graphify-out/memory
if [ ! -f graphify-out/memory/LESSONS.md ]; then
  echo "# Lessons Learned" > graphify-out/memory/LESSONS.md
  echo "" >> graphify-out/memory/LESSONS.md
  echo "Auto-created by install.sh. Agent saves lessons here automatically." >> graphify-out/memory/LESSONS.md
fi

# Set up automatic trigger: auto-start on install
# The auto_trigger.sh script enables lesson persistence and stale artifact cleanup
# Install auto-starts the background loop for immediate automatic operation
echo ""
echo "🔧 Setting up auto-trigger..."

# Auto-start the background trigger loop
BG_FILE="graphify/auto_trigger.sh"
if [ -f "$BG_FILE" ]; then
  # Source and start background loop in current shell
  source "$BG_FILE" >/dev/null 2>&1 || true
  echo "   Auto-trigger background loop started"
  echo "   • Auto-cleanup: runs every 60 seconds in the background loop"
  echo "   • Auto-lesson check: runs every 60 seconds (state-aware)"
else
  echo "   (auto_trigger.sh not found - skipping)"
fi

if command -v graphify >/dev/null 2>&1; then
  graphify install
else
  echo "   Skipping - graphify not installed"
  echo "   Install graphifyy first: pip3 install graphifyy"
fi

echo ""
echo "🧭 Configuring harness rule files..."
# Harness rule files ship with the repo and are read automatically by each harness.
for f in CLAUDE.md AGENTS.md GEMINI.md .cursor/rules/icm-agent-memory.mdc; do
  if [ -f "$f" ]; then
    echo "   present: $f"
  else
    echo "   missing: $f"
  fi
done
if [ -d "$HOME/.claude" ]; then
  mkdir -p "$HOME/.claude/skills/icm-guide"
  if [ ! -f "$HOME/.claude/skills/icm-guide/SKILL.md" ]; then
    cp SKILL.md "$HOME/.claude/skills/icm-guide/SKILL.md"
    echo "   installed Claude skill: ~/.claude/skills/icm-guide/SKILL.md"
  else
    echo "   Claude skill already present: ~/.claude/skills/icm-guide/SKILL.md"
  fi
else
  echo "   ~/.claude not found - skipped Claude skill copy (project CLAUDE.md still applies)"
fi
detected=""
for d in .claude .cursor .codex .gemini; do
  [ -d "$d" ] && detected="$detected ${d#.}"
done
for c in claude cursor codex gemini; do
  command -v "$c" >/dev/null 2>&1 && detected="$detected ${c}-cli"
done
if [ -n "$detected" ]; then
  echo "   detected harness hints:$detected"
else
  echo "   no harness detected - AGENTS.md and ./icm-memory.sh work with any harness"
fi

echo "✅ ALL SETUP COMPLETE!"
echo ""
echo "📁 ICM folders ready (numbered sequence):"
echo "   icm/01-problem/    - Problem, goals, constraints"
echo "   icm/02-planning/   - Approach, steps, trade-offs"
echo "   icm/03-implementation/ - Code structure, functions"
echo "   icm/04-testing/    - Test strategy, test files"
echo "   icm/05-reflection/ - Learnings, what worked"
echo ""
echo "🧠 Graphify memory setup done"
echo "   Auto-memory: lessons saved automatically after each stage"
echo "   Auto-cleanup: stale artifacts removed on install"
echo ""
echo "🤖 Harness rule files ready (Claude Code, Cursor, Codex, Gemini CLI, any harness)"
echo "   Start your agent and it will read its rule file (CLAUDE.md, AGENTS.md, GEMINI.md, Cursor rule)"
echo "   Harness-neutral commands: ./icm-memory.sh status | doctor | recall | remember | clean | guide"
echo ""
echo "💡 Ongoing workflow:"
echo "   1. Read ICM folders in order"
echo "   2. Read CONTEXT.md for role/context"
echo "   3. Query Graphify graph for code structure"
echo "   4. Auto-save learnings after each stage (no manual command needed)"
echo "   5. Auto-cleanup stale files on next install"
echo "   6. Recall previous lessons next session"