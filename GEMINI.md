# icm-agent-memory

Follow `AGENTS.md` and `SKILL.md`. Use the plain-file memory system through `icm` when the binary is installed, or `./icm-memory.sh` in a clone.

- Load lessons at session start: `icm session` (or `./icm-memory.sh session` / `recall`)
- Save a lesson after each ICM stage: `icm remember "lesson text" <stage>`
- Clean stale artifacts after a task: `icm clean`
- Check setup with `icm doctor`
- Never delete `icm/` or `graphify-out/memory/LESSONS.md`.
- Do not edit shell profiles or global config.
- No network or API keys are needed. Local fallback runs when `graphify` is missing.

Full guardrails are in `AGENTS.md`. Setup details are in `HARNESSES.md`.
