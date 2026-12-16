# Gemini CLI

Gemini CLI reads `GEMINI.md` from the project root.

## Setup with the binary

```bash
cd your-project
icm init --harness gemini
```

or later:

```bash
icm connect gemini
```

This ensures `GEMINI.md` exists if missing.

## Setup with the legacy scripts

```bash
./install.sh
./icm-memory.sh connect gemini
```

## Manual connection

If your Gemini CLI setup does not load `GEMINI.md` automatically, add it as a context file or paste its content into the session context. The file tells the agent to use `icm session`, `icm remember`, and `icm clean`.

## Detection hints

- `GEMINI_CLI`
- `GEMINI_CLI_VERSION`
- `GCLI_SESSION_ID`
- Parent process name containing `gemini`

## Usage

```bash
# Start of session
icm session

# During work
icm remember "Gemini CLI needs explicit context path on this machine" 02-planning

# After work
icm clean
```

With the legacy wrapper, use `./icm-memory.sh` in place of `icm`.

## Windows

Use `icm` in PowerShell or the terminal where Gemini CLI runs. The binary needs no Python or bash.
