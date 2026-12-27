import { createHash } from 'node:crypto';

export const RELEASE_BASE = 'https://github.com/Akashdeep-Patra/icm-agent-memory/releases';
export const RELEASES_API_URL = 'https://api.github.com/repos/Akashdeep-Patra/icm-agent-memory/releases?per_page=50';
/** CLI release tags are vX.Y.Z. Extension tags start with extension-v. */
export const CLI_TAG_PATTERN = /^v\d+\.\d+\.\d+$/;
export const EXTENSION_TAG_PATTERN = /^extension-v(\d+\.\d+\.\d+)$/;
export const SUPPORTED_TARGETS = [
  'darwin-amd64',
  'darwin-arm64',
  'linux-amd64',
  'linux-arm64',
  'windows-amd64',
  'windows-arm64',
] as const;
export type Target = (typeof SUPPORTED_TARGETS)[number];

export function goArch(arch: string): 'amd64' | 'arm64' | null {
  if (arch === 'x64' || arch === 'amd64') return 'amd64';
  if (arch === 'arm64') return 'arm64';
  return null;
}

export function goOs(platform: string): 'darwin' | 'linux' | 'windows' | null {
  if (platform === 'darwin') return 'darwin';
  if (platform === 'linux') return 'linux';
  if (platform === 'win32' || platform === 'windows') return 'windows';
  return null;
}

/** Map Node platform/arch to an icm release target such as "darwin-arm64". */
export function targetFor(platform: string, arch: string): Target | null {
  const os = goOs(platform);
  const a = goArch(arch);
  if (!os || !a) return null;
  const target = `${os}-${a}` as Target;
  return (SUPPORTED_TARGETS as readonly string[]).includes(target) ? target : null;
}

export function binaryFileName(platform: string): string {
  return goOs(platform) === 'windows' ? 'icm.exe' : 'icm';
}

/** Release asset name, matching Makefile release output. */
export function assetName(platform: string, arch: string): string | null {
  const target = targetFor(platform, arch);
  if (!target) return null;
  return target.startsWith('windows-') ? `icm-${target}.exe` : `icm-${target}`;
}

export function releaseDownloadUrl(version: string, asset: string): string {
  if (!version || version === 'latest') {
    throw new Error('A concrete CLI release tag such as v1.4.0 is required.');
  }
  const base = `${RELEASE_BASE}/download/${encodeURIComponent(version)}`;
  return `${base}/${asset}`;
}

export interface GitHubReleaseLike {
  tag_name?: string;
  draft?: boolean;
  prerelease?: boolean;
}

/**
 * Pick the newest stable CLI release tag from a GitHub releases list.
 * Extension releases (extension-vX.Y.Z) and prereleases are skipped.
 */
export function pickLatestCliTag(releases: GitHubReleaseLike[]): string | null {
  for (const release of releases) {
    const tag = release.tag_name ?? '';
    if (release.draft || release.prerelease) continue;
    if (CLI_TAG_PATTERN.test(tag)) return tag;
  }
  return null;
}

/** Pick the newest stable extension release tag from a GitHub releases list. */
export function pickLatestExtensionTag(releases: GitHubReleaseLike[]): string | null {
  let best: string | null = null;
  for (const release of releases) {
    const tag = release.tag_name ?? '';
    if (release.draft || release.prerelease) continue;
    const match = EXTENSION_TAG_PATTERN.exec(tag);
    if (!match) continue;
    if (!best || compareCliVersions(match[1] ?? '0.0.0', best.replace(/^extension-v/, '')) > 0) best = tag;
  }
  return best;
}

/** Convert an extension release tag to its version. */
export function extensionVersionFromTag(tag: string): string {
  return tag.replace(/^extension-v/i, '').replace(/^[vV]/, '');
}

/**
 * Split a CLI version into numeric parts and a prerelease flag.
 * A missing or non-numeric core is treated as 0.0.0.
 */
function versionParts(version: string): { parts: [number, number, number]; prerelease: string } {
  let v = version.trim().replace(/^[vV]/, '');
  let prerelease = '';
  const sep = v.search(/[-+]/);
  if (sep >= 0) {
    prerelease = v.slice(sep + 1);
    v = v.slice(0, sep);
  }
  const raw = v.split('.');
  const parts: [number, number, number] = [0, 0, 0];
  for (let i = 0; i < 3; i++) {
    const n = Number.parseInt(raw[i] ?? '', 10);
    parts[i] = Number.isFinite(n) && n > 0 ? n : 0;
  }
  return { parts, prerelease };
}

/**
 * Compare two CLI versions. Returns -1 when a is older, 0 when equal, and 1
 * when a is newer. A prerelease (for example 0.0.0-dev) is older than the
 * matching release.
 */
export function compareCliVersions(a: string, b: string): number {
  const av = versionParts(a);
  const bv = versionParts(b);
  for (let i = 0; i < 3; i++) {
    if (av.parts[i]! < bv.parts[i]!) return -1;
    if (av.parts[i]! > bv.parts[i]!) return 1;
  }
  if (av.prerelease === bv.prerelease) return 0;
  if (av.prerelease === '') return 1;
  if (bv.prerelease === '') return -1;
  return av.prerelease < bv.prerelease ? -1 : 1;
}

export interface CliUpdateCheck {
  current: string;
  latestTag: string;
  latest: string;
  updateAvailable: boolean;
}

/** Compare the running CLI version with the newest stable CLI release tag. */
export function checkCliUpdate(current: string, latestTag: string): CliUpdateCheck {
  const latest = latestTag.replace(/^v/, '');
  return {
    current,
    latestTag,
    latest,
    updateAvailable: compareCliVersions(current, latest) < 0,
  };
}

/** Parse a SHA256SUMS file into a lowercase hash map keyed by file name. */
export function parseChecksums(text: string): Map<string, string> {
  const map = new Map<string, string>();
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith('#')) continue;
    const match = /^([0-9a-fA-F]{64})\s+[* ]?(.+)$/.exec(line);
    if (!match) continue;
    const hash = (match[1] ?? '').toLowerCase();
    const name = (match[2] ?? '').trim().replace(/^\.\//, '');
    if (name) map.set(name, hash);
  }
  return map;
}

export function sha256Hex(data: Uint8Array): string {
  return createHash('sha256').update(data).digest('hex');
}

export class ChecksumError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ChecksumError';
  }
}

export interface DownloadDeps {
  fetchBytes(url: string): Promise<Uint8Array>;
  writeFile(path: string, data: Uint8Array, mode: number): Promise<void>;
  mkdirp(dir: string): Promise<void>;
  join(...parts: string[]): string;
  /** Optional rename used for an atomic install (write temp file, then rename). */
  rename?(oldPath: string, newPath: string): Promise<void>;
  remove?(path: string): Promise<void>;
  version: string;
  platform: string;
  arch: string;
  destDir: string;
}

/**
 * Download the release binary for the current platform, verify its SHA-256 against
 * the release SHA256SUMS file, and write it to destDir. Returns the binary path.
 */
export async function downloadReleaseBinary(deps: DownloadDeps): Promise<{ path: string; target: string; version: string }> {
  const asset = assetName(deps.platform, deps.arch);
  const target = targetFor(deps.platform, deps.arch);
  if (!asset || !target) {
    throw new Error(`No icm release binary for ${deps.platform}/${deps.arch}.`);
  }
  const sums = parseChecksums(new TextDecoder().decode(await deps.fetchBytes(releaseDownloadUrl(deps.version, 'SHA256SUMS'))));
  const expected = sums.get(asset);
  if (!expected) {
    throw new ChecksumError(`SHA256SUMS has no entry for ${asset}.`);
  }
  const bytes = await deps.fetchBytes(releaseDownloadUrl(deps.version, asset));
  const actual = sha256Hex(bytes);
  if (actual !== expected) {
    throw new ChecksumError(`Checksum mismatch for ${asset}: expected ${expected}, got ${actual}.`);
  }
    await deps.mkdirp(deps.destDir);
  const dest = deps.join(deps.destDir, binaryFileName(deps.platform));
  const mode = deps.platform === 'win32' || deps.platform === 'windows' ? 0o644 : 0o755;
  if (deps.rename) {
    // Write a temporary file next to the binary and rename it into place, so
    // an interrupted update never leaves a half-written executable.
    const tmp = `${dest}.download-${createHash('sha256').update(bytes).digest('hex').slice(0, 12)}`;
    await deps.writeFile(tmp, bytes, mode);
    try {
      await deps.rename(tmp, dest);
    } catch (err) {
      if (deps.remove) {
        try {
          await deps.remove(tmp);
        } catch {
          // best effort cleanup
        }
      }
      throw err;
    }
    return { path: dest, target, version: deps.version };
  }
  await deps.writeFile(dest, bytes, mode);
  return { path: dest, target, version: deps.version };
}
