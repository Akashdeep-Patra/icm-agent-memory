# icm-agent-memory

Follow `AGENTS.md` and `SKILL.md`. Use the plain-file memory and built-in graph system through the `icm` Go binary.

- Load lessons at session start: `icm session` or `icm recall`
- Save a lesson after each ICM stage: `icm remember "lesson text" <stage>`
- Clean stale artifacts after a task: `icm clean`
- Check setup with `icm doctor`
- Build the graph with `icm graph update .`; explore `graphify-out/graph.html` or use `icm graph query`
- Never delete `icm/`, `graphify-out/memory/LESSONS.md`, or `graphify-out/graph.json`.
- Do not edit shell profiles or global config.
- No network or API keys are needed. The graph engine is built into the binary.

Full guardrails are in `AGENTS.md`. Setup details are in `HARNESSES.md`.
