# icm-agent-memory

Follow `AGENTS.md` and `SKILL.md`. Use the plain-file memory system through `icm` when the binary is installed, or `./icm-memory.sh` in a clone.

## Rules

- At session start: `icm session` (or `./icm-memory.sh session`)
- After each ICM stage: `icm remember "lesson text" <stage>`
- After finishing a task: `icm clean`
- Check setup with `icm doctor`
- Never delete `icm/` or `graphify-out/memory/LESSONS.md`.
- Do not edit shell profiles or global config.
- If `graphify` is not installed, use the local fallback. No network is needed.

## Skill

Run `icm connect claude` to copy `SKILL.md` to `~/.claude/skills/icm-guide/SKILL.md`. When the skill is installed and your setup supports slash commands, `/icm-guide` starts the workflow.

Full guardrails are in `AGENTS.md`. Details are in `SKILL.md` and `HARNESSES.md`.
