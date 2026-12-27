import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

export interface FileLockOptions {
  /** Shared repository mutation lock (root/.icm.lock) or a sidecar lock. */
  maxAgeMs?: number;
  timeoutMs?: number;
  retryMs?: number;
  /** Fixed lock path. Default: <file>.icm.lock */
  lockPath?: string;
}

export interface FileLock {
  path: string;
  token: string;
  release(): void;
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function isProcessAlive(pid: number): boolean {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    const code = (err as NodeJS.ErrnoException).code;
    return code === 'EPERM';
  }
}

function readLockOwner(raw: string): { pid?: number; started?: number; token?: string } {
  const owner: { pid?: number; started?: number; token?: string } = {};
  for (const line of raw.split(/\r?\n/)) {
    const idx = line.indexOf('=');
    if (idx < 0) continue;
    const key = line.slice(0, idx).trim();
    const value = line.slice(idx + 1).trim();
    if (key === 'pid') owner.pid = Number(value);
    if (key === 'started' || key === 'time') owner.started = Date.parse(value);
    if (key === 'token') owner.token = value;
  }
  return owner;
}

export function lockPathFor(file: string): string {
  return `${file}.icm.lock`;
}

/**
 * Acquire a cross-process lock file. The lock includes PID, time, and token.
 * A dead owner or a lock older than maxAgeMs is stale and is reclaimed safely.
 * Lock format is compatible with the Go CLI lock reader.
 */
export async function acquireFileLock(file: string, options: FileLockOptions = {}): Promise<FileLock> {
  const lockPath = options.lockPath ?? lockPathFor(file);
  const maxAgeMs = options.maxAgeMs ?? 60_000;
  const timeoutMs = options.timeoutMs ?? 2_500;
  const retryMs = options.retryMs ?? 25;
  const token = `${process.pid}-${Date.now()}-${crypto.randomBytes(6).toString('hex')}`;
  const started = Date.now();
  const content = `pid=${process.pid}\nstarted=${new Date(started).toISOString()}\ntoken=${token}\n`;
  fs.mkdirSync(path.dirname(lockPath), { recursive: true });

  for (;;) {
    try {
      const fd = fs.openSync(lockPath, 'wx');
      try {
        fs.writeFileSync(fd, content, 'utf8');
      } finally {
        fs.closeSync(fd);
      }
      return {
        path: lockPath,
        token,
        release: () => {
          try {
            const raw = fs.readFileSync(lockPath, 'utf8');
            if (readLockOwner(raw).token === token) fs.rmSync(lockPath, { force: true });
          } catch {
            // Lock already removed or unreadable. Do not remove someone else's lock.
          }
        },
      };
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code !== 'EEXIST') throw err;
      let raw = '';
      let mtime = 0;
      try {
        raw = fs.readFileSync(lockPath, 'utf8');
        mtime = fs.statSync(lockPath).mtimeMs;
      } catch {
        continue;
      }
      const owner = readLockOwner(raw);
      const base = owner.started && Number.isFinite(owner.started) ? owner.started : mtime;
      const staleByAge = Date.now() - base > maxAgeMs;
      const staleByOwner = owner.pid !== undefined && !isProcessAlive(owner.pid);
      if (staleByAge || staleByOwner) {
        // Re-verify after moving aside so two reclaimers cannot remove a fresh lock.
        const aside = `${lockPath}.stale.${token}`;
        try {
          fs.renameSync(lockPath, aside);
          const moved = fs.readFileSync(aside, 'utf8');
          if (moved === raw) fs.rmSync(aside, { force: true });
          else {
            try {
              fs.writeFileSync(lockPath, moved, { flag: 'wx' });
            } catch {
              // keep the fresh owner
            }
            fs.rmSync(aside, { force: true });
          }
        } catch {
          // Another process is handling the lock.
        }
        continue;
      }
      if (Date.now() - started >= timeoutMs) {
        throw new Error(`File is locked by another process: ${path.basename(lockPath)}`);
      }
      await sleep(retryMs);
    }
  }
}

export async function withFileLock<T>(file: string, fn: () => T | Promise<T>, options?: FileLockOptions): Promise<T> {
  const lock = await acquireFileLock(file, options);
  try {
    return await fn();
  } finally {
    lock.release();
  }
}

export function contentHash(content: string): string {
  return crypto.createHash('sha256').update(content, 'utf8').digest('hex');
}

/**
 * Read after lock, check the expected content (conflict check), then write
 * atomically via a sibling temporary file and rename.
 */
export function writeFileChecked(file: string, next: string, expected?: string): void {
  if (expected !== undefined) {
    let current: string | undefined;
    try {
      current = fs.readFileSync(file, 'utf8');
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code !== 'ENOENT') throw err;
    }
    if (current !== expected) {
      throw new Error(`${path.basename(file)} changed since it was read. Review the file and try again.`);
    }
  }
  const dir = path.dirname(file);
  fs.mkdirSync(dir, { recursive: true });
  const tmp = path.join(dir, `.${path.basename(file)}.icm-tmp-${process.pid}-${Date.now()}`);
  try {
    fs.writeFileSync(tmp, next, 'utf8');
    fs.renameSync(tmp, file);
  } catch (err) {
    try {
      fs.rmSync(tmp, { force: true });
    } catch {
      // ignore
    }
    throw err;
  }
}
