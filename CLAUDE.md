# icm-agent-memory

Follow `AGENTS.md` and `SKILL.md`. Use the plain-file memory system through the harness-neutral wrapper.

## Rules

- At session start: `./icm-memory.sh recall`
- After each ICM stage: `./icm-memory.sh remember "lesson text" <stage>`
- After finishing a task: `./icm-memory.sh clean`
- Never delete `icm/` or `graphify-out/memory/LESSONS.md`.
- Do not edit shell profiles or global config.
- If `graphifyy` is not installed, use the local fallback. No network is needed.

Full guardrails are in `AGENTS.md`. Details are in `SKILL.md`.
