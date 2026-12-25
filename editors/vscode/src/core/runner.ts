import { execFile } from 'node:child_process';

export interface RunOptions {
  cwd?: string;
  timeoutMs?: number;
  env?: NodeJS.ProcessEnv;
}

export interface CliResult {
  code: number | null;
  stdout: string;
  stderr: string;
  timedOut: boolean;
  error?: string;
}

export interface Runner {
  run(file: string, args: string[], opts?: RunOptions): Promise<CliResult>;
}

/** Run one executable with an argument array. Never uses a shell. */
export const nodeRunner: Runner = {
  run(file, args, opts = {}) {
    return new Promise<CliResult>((resolve) => {
      const timeout = opts.timeoutMs ?? 30_000;
      let settled = false;
      let child: ReturnType<typeof execFile> | undefined;
      const done = (result: CliResult) => {
        if (settled) return;
        settled = true;
        resolve(result);
      };
      try {
        child = execFile(
          file,
          args,
          {
            cwd: opts.cwd,
            timeout,
            maxBuffer: 16 * 1024 * 1024,
            windowsHide: true,
            env: opts.env ?? process.env,
            encoding: 'utf8',
          },
          (err, stdout, stderr) => {
            if (!err) {
              done({ code: 0, stdout: String(stdout), stderr: String(stderr), timedOut: false });
              return;
            }
            const e = err as NodeJS.ErrnoException & { code?: number | string; killed?: boolean; signal?: string };
            const killedByTimeout = e.killed === true || e.signal === 'SIGTERM';
            const numericCode = typeof e.code === 'number' ? e.code : null;
            const message = e.message || String(e);
            done({
              code: numericCode,
              stdout: String(stdout ?? ''),
              stderr: String(stderr ?? ''),
              timedOut: killedByTimeout && numericCode === null,
              error: numericCode === null ? message : undefined,
            });
          },
        );
      } catch (err) {
        done({
          code: null,
          stdout: '',
          stderr: '',
          timedOut: false,
          error: err instanceof Error ? err.message : String(err),
        });
      }
      // Guard against a hung process that ignores the timeout.
      if (child && timeout > 0) {
        const runningChild = child;
        const timer = setTimeout(() => {
          try {
            runningChild.kill();
          } catch {
            // ignore
          }
          done({ code: null, stdout: '', stderr: '', timedOut: true, error: `Timed out after ${timeout} ms` });
        }, timeout + 1000);
        timer.unref?.();
        runningChild.once('close', () => clearTimeout(timer));
      }
    });
  },
};
