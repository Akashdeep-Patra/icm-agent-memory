# How icm keeps important lessons from being lost

`icm` caps `LESSONS.md` by lines. Old lessons can drop when the cap is reached. The cap is 100 lines by default, including two header lines.

## Scoring

Trimming uses a local score:

- `[pinned]` adds 1000.
- Each distinct important phrase adds 10.
- Equal scores keep newer lessons.
- Selected lessons stay in original order.

Important phrases include `must`, `never`, `security`, `migration`, `rollback`, and `root cause`.

## Pinning

Use `icm remember --pin "text" stage` for critical lessons. The pin marker protects them during trimming.

## Locking

All lesson writers use `graphify-out/memory/LESSONS.lock`. This includes manual saves, guide runs, automatic runs, and init placeholder creation.

## Audit entries

Audit JSON lines are compacted to stay within 256 KiB. Long strings are truncated and the entry is marked `truncated`.

## Usage

```bash
icm remember --pin "Never delete production data" 05-reflection
icm recall
```