import { mkdir, rename, rm, writeFile } from 'node:fs/promises';
import path from 'node:path';
import {
  RELEASES_API_URL,
  checkCliUpdate,
  downloadReleaseBinary,
  pickLatestCliTag,
  releaseDownloadUrl,
  assetName,
  targetFor,
  type CliUpdateCheck,
  type GitHubReleaseLike,
} from './releases';

/** Largest accepted release download (binary or SHA256SUMS). */
export const MAX_DOWNLOAD_BYTES = 64 * 1024 * 1024;

export interface InstallOptions {
  version: string;
  destDir: string;
  platform?: NodeJS.Platform | string;
  arch?: string;
  fetchImpl?: typeof fetch;
  timeoutMs?: number;
}

async function fetchBytes(url: string, fetchImpl: typeof fetch, timeoutMs: number): Promise<Uint8Array> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const res = await fetchImpl(url, { redirect: 'follow', signal: controller.signal });
    if (!res.ok) {
      throw new Error(`GET ${url} failed with HTTP ${res.status}`);
    }
    const declared = Number(res.headers?.get?.('content-length') ?? '');
    if (Number.isFinite(declared) && declared > MAX_DOWNLOAD_BYTES) {
      throw new Error(`GET ${url} is too large (${declared} bytes; limit ${MAX_DOWNLOAD_BYTES}).`);
    }
    const bytes = new Uint8Array(await res.arrayBuffer());
    if (bytes.byteLength > MAX_DOWNLOAD_BYTES) {
      throw new Error(`GET ${url} is too large (${bytes.byteLength} bytes; limit ${MAX_DOWNLOAD_BYTES}).`);
    }
    return bytes;
  } finally {
    clearTimeout(timer);
  }
}

async function fetchJson(url: string, fetchImpl: typeof fetch, timeoutMs: number): Promise<unknown> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const res = await fetchImpl(url, {
      redirect: 'follow',
      signal: controller.signal,
      headers: { Accept: 'application/vnd.github+json' },
    });
    if (!res.ok) {
      throw new Error(`GET ${url} failed with HTTP ${res.status}`);
    }
    return (await res.json()) as unknown;
  } finally {
    clearTimeout(timer);
  }
}

/** Fetch the newest stable CLI release tag (vX.Y.Z), ignoring extension releases. */
export async function latestCliTag(fetchImpl: typeof fetch, timeoutMs = 15_000): Promise<string> {
  if (typeof fetchImpl !== 'function') {
    throw new Error('This editor has no fetch function. Install icm from the install docs instead.');
  }
  const data = await fetchJson(RELEASES_API_URL, fetchImpl, timeoutMs);
  const releases = Array.isArray(data) ? (data as GitHubReleaseLike[]) : [];
  const tag = pickLatestCliTag(releases);
  if (!tag) {
    throw new Error('No stable CLI release (vX.Y.Z) was found in the GitHub releases list.');
  }
  return tag;
}

/** Resolve "latest" to the newest stable CLI release tag, ignoring extension releases. */
export async function resolveCliVersion(
  version: string,
  fetchImpl: typeof fetch,
  timeoutMs = 15_000,
): Promise<string> {
  if (version && version !== 'latest') return version;
  return latestCliTag(fetchImpl, timeoutMs);
}

/** Compare the running CLI version with the newest stable CLI release on GitHub. */
export async function checkForCliUpdate(
  current: string,
  fetchImpl: typeof fetch = globalThis.fetch,
  timeoutMs = 15_000,
): Promise<CliUpdateCheck> {
  return checkCliUpdate(current, await latestCliTag(fetchImpl, timeoutMs));
}

/** Download and verify the icm binary for this platform into the extension-managed folder. */
export async function installCliBinary(opts: InstallOptions): Promise<{ path: string; target: string; version: string }> {
  const platform = String(opts.platform ?? process.platform);
  const arch = opts.arch ?? process.arch;
  const fetchImpl = opts.fetchImpl ?? globalThis.fetch;
  if (typeof fetchImpl !== 'function') {
    throw new Error('This editor has no fetch function. Install icm from the install docs instead.');
  }
  const target = targetFor(platform, arch);
  const asset = assetName(platform, arch);
  const timeoutMs = opts.timeoutMs ?? 90_000;
  if (!target || !asset) {
    throw new Error(`No icm release binary for ${platform}/${arch}. See ${releaseDownloadUrl('v1.4.0', '')}.`);
  }
  const version = await resolveCliVersion(opts.version || 'latest', fetchImpl, Math.min(timeoutMs, 15_000));
  return downloadReleaseBinary({
    version,
    platform,
    arch,
    destDir: opts.destDir,
    mkdirp: async (dir) => {
      await mkdir(dir, { recursive: true });
    },
    join: (...parts) => path.join(...parts),
    writeFile: async (file, data, mode) => {
      await writeFile(file, data, { mode });
    },
    rename: async (from, to) => {
      await rename(from, to);
    },
    remove: async (file) => {
      await rm(file, { force: true });
    },
    fetchBytes: (url) => fetchBytes(url, fetchImpl, timeoutMs),
  });
}
