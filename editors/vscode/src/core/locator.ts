import path from 'node:path';
import { binaryFileName, targetFor } from './releases';
import type { CliSource } from '../shared/protocol';

export interface LocateInput {
  configured?: string;
  bundledDir?: string;
  managedDir?: string;
  envPath?: string;
  platform: NodeJS.Platform | string;
  arch: string;
  home?: string;
  exists(file: string): boolean;
}

export interface LocatedCli {
  found: boolean;
  path?: string;
  source?: CliSource;
}

export interface CliPathConfigInspection {
  globalValue?: unknown;
  workspaceValue?: unknown;
  workspaceFolderValue?: unknown;
}

/**
 * icm.path is a machine-overridable setting. Workspace and folder values are
 * ignored so a repository config cannot choose an executable to run in the
 * editor. Only the user/machine value is used, and only in a trusted workspace.
 */
export function configuredCliPath(inspect: CliPathConfigInspection | undefined, trusted: boolean): string {
  if (!trusted) return '';
  const value = inspect?.globalValue;
  return typeof value === 'string' ? value.trim() : '';
}

/** Split a PATH-like string using the separator for the given platform. */
export function splitSearchPath(value: string | undefined, platform: string): string[] {
  if (!value) return [];
  const delimiter = platform === 'win32' || platform === 'windows' ? ';' : ':';
  return value
    .split(delimiter)
    .map((p) => p.trim().replace(/^"(.*)"$/, '$1'))
    .filter(Boolean);
}

function joinFor(platform: string): (...parts: string[]) => string {
  return platform === 'win32' || platform === 'windows' ? path.win32.join : path.posix.join;
}

/** Common install folders for each platform, without duplicates. */
export function commonInstallDirs(platform: string, arch: string, home: string | undefined, envPath: string | undefined): string[] {
  const join = joinFor(platform);
  const dirs: string[] = [];
  if (platform === 'win32' || platform === 'windows') {
    const userProfile = home || '';
    if (userProfile) {
      dirs.push(join(userProfile, 'scoop', 'shims'));
      dirs.push(join(userProfile, 'go', 'bin'));
      dirs.push(join(userProfile, '.local', 'bin'));
      dirs.push(join(userProfile, 'AppData', 'Local', 'Microsoft', 'WinGet', 'Links'));
    }
    // Also try install folders that are on PATH.
    dirs.push(...splitSearchPath(envPath, platform));
  } else if (platform === 'darwin') {
    dirs.push('/opt/homebrew/bin', '/usr/local/bin');
    if (home) {
      dirs.push(join(home, 'bin'));
      dirs.push(join(home, '.local', 'bin'));
      dirs.push(join(home, 'go', 'bin'));
    }
  } else {
    dirs.push('/usr/local/bin', '/usr/bin');
    if (home) {
      dirs.push(join(home, '.local', 'bin'));
      dirs.push(join(home, 'bin'));
      dirs.push(join(home, 'go', 'bin'));
    }
  }
  return dirs.filter((d, i) => d && dirs.indexOf(d) === i);
}

function unique(paths: string[]): string[] {
  return paths.filter((p, i) => p && paths.indexOf(p) === i);
}

/**
 * Find the icm executable. Order:
 * 1. icm.path setting
 * 2. extension-managed download
 * 3. PATH
 * 4. common install folders
 * 5. bundled binary for this platform (bin/<target>/icm)
 *
 * The bundled binary is a fallback. An independent CLI update installs into
 * the managed folder, which wins over the bundled copy without touching it.
 */
export function locateIcm(input: LocateInput): LocatedCli {
  const platform = String(input.platform);
  const join = joinFor(platform);
  const name = binaryFileName(platform);

  const configured = input.configured?.trim();
  if (configured) {
    if (input.exists(configured)) return { found: true, path: configured, source: 'config' };
    // A configured path that does not exist is an explicit user error. Stop here
    // so the UI can explain it instead of silently using a different binary.
    return { found: false, source: 'config' };
  }

  if (input.managedDir) {
    const managed = join(input.managedDir, name);
    if (input.exists(managed)) return { found: true, path: managed, source: 'managed' };
  }

  const pathDirs = splitSearchPath(input.envPath, platform);
  for (const dir of pathDirs) {
    const candidate = join(dir, name);
    if (input.exists(candidate)) return { found: true, path: candidate, source: 'path' };
  }

  for (const dir of unique(commonInstallDirs(platform, input.arch, input.home, input.envPath))) {
    const candidate = join(dir, name);
    if (input.exists(candidate)) return { found: true, path: candidate, source: 'common' };
  }

  const target = targetFor(platform, input.arch);
  if (input.bundledDir && target) {
    const bundled = join(input.bundledDir, target, name);
    if (input.exists(bundled)) return { found: true, path: bundled, source: 'bundled' };
  }

  return { found: false };
}
