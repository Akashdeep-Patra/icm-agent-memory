# icm-agent-memory

Follow `AGENTS.md` and `SKILL.md`. Use the plain-file memory system through the harness-neutral wrapper.

- Load lessons at session start: `./icm-memory.sh recall`
- Save a lesson after each ICM stage: `./icm-memory.sh remember "lesson text" <stage>`
- Clean stale artifacts after a task: `./icm-memory.sh clean`
- Never delete `icm/` or `graphify-out/memory/LESSONS.md`.
- Do not edit shell profiles or global config.
- No network or API keys are needed. Local fallback runs when `graphifyy` is missing.

Full guardrails are in `AGENTS.md`.
