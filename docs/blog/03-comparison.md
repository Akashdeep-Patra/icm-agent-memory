# icm vs other agent memory approaches

Many agent memory tools need a database, MCP server, or API key. `icm` does not.

## What icm does differently

- It stores lessons in one Markdown file.
- It scores lessons locally instead of using a model.
- It locks lesson writes to avoid races.
- It compacts audit entries to 256 KiB.
- It supports `--deep` for larger extraction.
- It honors `cleanup.enabled`.

## When to use it

Use `icm` when you want portable memory that any agent can read and any developer can diff in Git.

## Try it

```bash
go install github.com/Akashdeep-Patra/icm-agent-memory/cmd/icm@latest
icm init --harness auto
icm session
```