.PHONY: setup graphify icm remember clean help

setup: ## One-click setup: ICM folders + Graphify + agent skills
	setup:
	@bash install.sh

graphify: ## Build/rebuild Graphify knowledge graph
	graphify install

icm: ## Show ICM folder structure and CONTEXT.md
	@echo "ICM folders:"
	@ls -d icm*/ 2>/dev/null || echo "No ICM folders found"
	@echo ""
	@echo "CONTEXT.md files:"
	@find icm -name "CONTEXT.md" -exec echo "--- {} ---" \; -exec cat {} \;

remember: ## Save a lesson to Graphify memory
	@echo "Usage: /graphify remember \"lesson text\""
	@echo "Or: graphify remember \"lesson text\" via MCP endpoint

clean: ## Auto-cleanup: remove stale artifacts, pycache, temp files
	@echo "🧹 Cleaning stale artifacts..."
	@rm -rf graphify-out/__pycache__ .graphify_learning.json.bak
	@find . -name "__pycache__" -type d -exec rm -rf {} + 2>/dev/null || true
	@find . -name "*.pyc" -delete 2>/dev/null || true
	@find . -name "*.pyo" -delete 2>/dev/null || true
	@find . -name ".DS_Store" -delete 2>/dev/null || true
	@echo "✅ Cleanup complete"

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'