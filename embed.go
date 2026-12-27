// Package icmassets embeds the rule files, docs, and ICM templates so the
// icm binary can initialize any repository without cloning this repo.
package icmassets

import "embed"

//go:embed AGENTS.md CLAUDE.md GEMINI.md HARNESSES.md ICM_RULES.md SKILL.md LICENSE agents.json
//go:embed icm/*/CONTEXT.md
//go:embed all:.cursor/rules
//go:embed .github/copilot-instructions.md
var FS embed.FS
