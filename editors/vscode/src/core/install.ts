import { mkdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { downloadReleaseBinary, releaseDownloadUrl, assetName, targetFor } from './releases';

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
    return new Uint8Array(await res.arrayBuffer());
  } finally {
    clearTimeout(timer);
  }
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
  if (!target || !asset) {
    throw new Error(`No icm release binary for ${platform}/${arch}. See ${releaseDownloadUrl(opts.version, '')}.`);
  }
  const timeoutMs = opts.timeoutMs ?? 90_000;
  return downloadReleaseBinary({
    version: opts.version || 'latest',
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
    fetchBytes: (url) => fetchBytes(url, fetchImpl, timeoutMs),
  });
}
