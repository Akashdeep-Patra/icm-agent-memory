# Privacy Policy

`icm-agent-memory` is a local developer-memory tool and VS Code extension for coding agents. This policy explains what data it handles and how.

## Data stored on your device

The CLI and extension read files in your workspace and write memory, graph, and stage files as plain files in your repository and, for global memory, under `~/.icm`. These files can include workspace content, source paths, symbol names, saved lessons, and session summaries. They stay on your device unless you commit, share, or copy them.

The tool has no account, server, cloud storage, telemetry, analytics, or tracking. The developer does not collect any personal data.

## Optional AI providers

AI summaries and capture are off by default. If you turn them on and configure an external AI provider, the tool sends the selected session text or summary directly to that provider. The provider's own privacy policy applies to that data. No data passes through a server run by the developer.

## Network use

Core commands work offline. Network access happens only in these cases:

- You ask to check for updates (`icm check-update`), or the extension checks GitHub Releases at most once a day when updates are enabled. This sends no personal data.
- You download a release binary or extension update from GitHub Releases.
- You run `icm graph clone`, which runs `git` against the remote you specify.
- You turn on an external AI provider, as described above.

The local UI (`icm ui`) and MCP server bind to `127.0.0.1` and do not expose data to the network.

## Your choices

You control the files the tool writes. You can delete or edit them at any time. You can disable metrics with `ICM_NO_METRICS=1`, automatic mode with `ICM_AUTO=0`, and extension update checks in the extension settings. Do not save secrets, tokens, or customer data in lessons.

## Contact

For privacy questions, open an issue at https://github.com/Akashdeep-Patra/icm-agent-memory/issues. Report security issues privately as described in [SECURITY.md](SECURITY.md).

Last updated: 2 January 2027.
