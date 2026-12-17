# Security policy

## Supported versions

Security fixes go into the latest published GitHub release. Upgrade with the curl installer or download the newest release binary and `SHA256SUMS`.

## Reporting a vulnerability

Do not open a public issue. Use GitHub private vulnerability reporting:

[Report a vulnerability](https://github.com/Akashdeep-Patra/icm-agent-memory/security/advisories/new)

Include the affected version, platform, reproduction steps, and impact. Reports are acknowledged as soon as possible, and disclosure is coordinated after a fix is available.

## Scope

`icm` runs locally and makes no network calls. Areas of interest include:

- Path traversal or writes outside the project directory.
- Cleanup or hook installation that touches files it should not.
- Unsafe handling of embedded files, graph exports, or graph parsing.
- Release binaries or checksums that do not match the published source.
