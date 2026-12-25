# Changelog

## 0.1.0

- First release of the ICM Agent Memory extension.
- React sidebar with stages, lessons, search, pin, and a form to save lessons.
- Guided setup: install the CLI, initialize the repository, connect an agent, and run doctor.
- CLI install command with SHA-256 checksum verification.
- Graph panel with snapshot mode from `graphify-out/graph.html` and live mode from `icm graph serve --port 0`.
- Status bar with setup health, lesson count, and graph age.
- Editor context menu actions: remember selection, explain symbol, show impact.
- Tools tab and commands for all ICM CLI capabilities.
- Terminal failure prompt to save a lesson (opt-in, needs shell integration).
- Unit, integration, and extension host tests; CI for Linux, macOS, and Windows.
