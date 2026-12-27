import os from 'node:os';
import path from 'node:path';

/** Expand a leading ~ to the given home folder. */
export function expandHomePath(value: string, home = os.homedir()): string {
  if (value === '~') return home;
  if (value.startsWith('~/') || value.startsWith('~\\')) return path.join(home, value.slice(2));
  return value;
}
