import { mkdir, rename, rm, writeFile } from 'node:fs/promises';
import path from 'node:path';
import {
  RELEASES_API_URL,
  checkCliUpdate,
  downloadReleaseBinary,
  pickLatestCliTag,
  pickLatestExtensionTag,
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

/** Hosts approved for release downloads and release metadata. */
export const ALLOWED_DOWNLOAD_HOSTS = new Set([
  'api.github.com',
  'github.com',
  'objects.githubusercontent.com',
  'release-assets.githubusercontent.com',
]);

/** Largest accepted release metadata response (release list JSON). */
export const MAX_JSON_BYTES = 2 * 1024 * 1024;

const MAX_REDIRECTS = 5;

/** Only HTTPS URLs on approved GitHub hosts are accepted. */
export function isApprovedDownloadUrl(raw: string): boolean {
  try {
    const url = new URL(raw);
    return url.protocol === 'https:' && ALLOWED_DOWNLOAD_HOSTS.has(url.hostname.toLowerCase());
  } catch {
    return false;
  }
}

function tooLarge(url: string, bytes: number, limit: number): Error {
  return new Error(`GET ${url} is too large (${bytes} bytes; limit ${limit}).`);
}

async function readCappedResponse(res: Response, maxBytes: number, url: string): Promise<Uint8Array | null> {
  const declared = Number(res.headers?.get?.('content-length') ?? '');
  if (Number.isFinite(declared) && declared > maxBytes) {
    throw tooLarge(url, declared, maxBytes);
  }
  const body = res.body as ReadableStream<Uint8Array> | null | undefined;
  if (body && typeof (body as { getReader?: unknown }).getReader === 'function') {
    const reader = body.getReader();
    const chunks: Uint8Array[] = [];
    let total = 0;
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        if (!value) continue;
        total += value.byteLength;
        if (total > maxBytes) {
          try {
            await reader.cancel();
          } catch {
            // ignore cancel errors after an oversized chunk
          }
          throw tooLarge(url, total, maxBytes);
        }
        chunks.push(value);
      }
    } finally {
      try {
        reader.releaseLock();
      } catch {
        // ignore
      }
    }
    const out = new Uint8Array(total);
    let offset = 0;
    for (const chunk of chunks) {
      out.set(chunk, offset);
      offset += chunk.byteLength;
    }
    return out;
  }
  if (typeof res.arrayBuffer === 'function') {
    const bytes = new Uint8Array(await res.arrayBuffer());
    if (bytes.byteLength > maxBytes) throw tooLarge(url, bytes.byteLength, maxBytes);
    return bytes;
  }
  return null;
}

async function fetchCapped(
  url: string,
  fetchImpl: typeof fetch,
  timeoutMs: number,
  maxBytes: number,
  headers?: Record<string, string>,
): Promise<{ res: Response; bytes: Uint8Array | null }> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    let current = url;
    for (let redirects = 0; redirects <= MAX_REDIRECTS; redirects++) {
      if (!isApprovedDownloadUrl(current)) {
        throw new Error(`Refusing download from unapproved host: ${current}`);
      }
      const res = await fetchImpl(current, { redirect: 'manual', signal: controller.signal, headers });
      const status = typeof res.status === 'number' ? res.status : res.ok ? 200 : 0;
      if (status >= 300 && status < 400) {
        const location = res.headers?.get?.('location');
        if (!location) {
          throw new Error(`GET ${current} returned HTTP ${status} without a redirect location.`);
        }
        const next = new URL(location, current).toString();
        if (!isApprovedDownloadUrl(next)) {
          throw new Error(`Refusing redirect to unapproved host: ${next}`);
        }
        current = next;
        continue;
      }
      if (!res.ok) {
        throw new Error(`GET ${current} failed with HTTP ${status}`);
      }
      const bytes = await readCappedResponse(res, maxBytes, current);
      return { res, bytes };
    }
    throw new Error(`Too many redirects for ${url}`);
  } finally {
    clearTimeout(timer);
  }
}

async function fetchBytes(url: string, fetchImpl: typeof fetch, timeoutMs: number): Promise<Uint8Array> {
  const { bytes } = await fetchCapped(url, fetchImpl, timeoutMs, MAX_DOWNLOAD_BYTES);
  if (!bytes) throw new Error(`GET ${url} returned no response body.`);
  return bytes;
}

function githubApiHeaders(): Record<string, string> {
  const headers: Record<string, string> = {
    Accept: 'application/vnd.github+json',
    'User-Agent': 'icm-vscode-extension',
  };
  const token = (process.env.ICM_GITHUB_TOKEN ?? process.env.GITHUB_TOKEN ?? '').trim();
  if (token) headers.Authorization = `Bearer ${token}`;
  return headers;
}

async function fetchJson(url: string, fetchImpl: typeof fetch, timeoutMs: number): Promise<unknown> {
  const { res, bytes } = await fetchCapped(url, fetchImpl, timeoutMs, MAX_JSON_BYTES, githubApiHeaders());
  if (bytes && bytes.byteLength > 0) return JSON.parse(new TextDecoder().decode(bytes)) as unknown;
  return (await res.json()) as unknown;
}

export interface LatestReleaseTags {
  cliTag: string | null;
  extensionTag: string | null;
}

/** Fetch the newest stable CLI and extension release tags in one API request. */
export async function latestReleaseTags(fetchImpl: typeof fetch, timeoutMs = 15_000): Promise<LatestReleaseTags> {
  if (typeof fetchImpl !== 'function') {
    throw new Error('This editor has no fetch function. Install icm from the install docs instead.');
  }
  const data = await fetchJson(RELEASES_API_URL, fetchImpl, timeoutMs);
  const releases = Array.isArray(data) ? (data as GitHubReleaseLike[]) : [];
  const cliTag = pickLatestCliTag(releases);
  if (!cliTag) {
    throw new Error('No stable CLI release (vX.Y.Z) was found in the GitHub releases list.');
  }
  return { cliTag, extensionTag: pickLatestExtensionTag(releases) };
}

/** Fetch the newest stable CLI release tag (vX.Y.Z), ignoring extension releases. */
export async function latestCliTag(fetchImpl: typeof fetch, timeoutMs = 15_000): Promise<string> {
  return (await latestReleaseTags(fetchImpl, timeoutMs)).cliTag as string;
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
