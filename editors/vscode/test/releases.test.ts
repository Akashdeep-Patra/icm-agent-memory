import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  ChecksumError,
  RELEASES_API_URL,
  assetName,
  binaryFileName,
  downloadReleaseBinary,
  goArch,
  goOs,
  parseChecksums,
  pickLatestCliTag,
  releaseDownloadUrl,
  sha256Hex,
  targetFor,
} from '../src/core/releases';
import { installCliBinary, resolveCliVersion } from '../src/core/install';

test('targetFor maps all six supported platform pairs', () => {
  assert.equal(targetFor('darwin', 'arm64'), 'darwin-arm64');
  assert.equal(targetFor('darwin', 'x64'), 'darwin-amd64');
  assert.equal(targetFor('linux', 'x64'), 'linux-amd64');
  assert.equal(targetFor('linux', 'arm64'), 'linux-arm64');
  assert.equal(targetFor('win32', 'x64'), 'windows-amd64');
  assert.equal(targetFor('win32', 'arm64'), 'windows-arm64');
  assert.equal(targetFor('freebsd', 'x64'), null);
  assert.equal(targetFor('linux', 'ia32'), null);
  assert.equal(goArch('amd64'), 'amd64');
  assert.equal(goOs('windows'), 'windows');
});

test('assetName matches the release file names from the Makefile', () => {
  assert.equal(assetName('darwin', 'arm64'), 'icm-darwin-arm64');
  assert.equal(assetName('darwin', 'x64'), 'icm-darwin-amd64');
  assert.equal(assetName('linux', 'x64'), 'icm-linux-amd64');
  assert.equal(assetName('linux', 'arm64'), 'icm-linux-arm64');
  assert.equal(assetName('win32', 'x64'), 'icm-windows-amd64.exe');
  assert.equal(assetName('win32', 'arm64'), 'icm-windows-arm64.exe');
  assert.equal(assetName('sunos', 'x64'), null);
});

test('binaryFileName adds .exe only on Windows', () => {
  assert.equal(binaryFileName('win32'), 'icm.exe');
  assert.equal(binaryFileName('darwin'), 'icm');
  assert.equal(binaryFileName('linux'), 'icm');
});

test('releaseDownloadUrl needs a concrete CLI tag and builds pinned URLs', () => {
  assert.equal(
    releaseDownloadUrl('v1.4.0', 'icm-linux-amd64'),
    'https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/v1.4.0/icm-linux-amd64',
  );
  assert.equal(
    releaseDownloadUrl('v1.3.2', 'icm-windows-amd64.exe'),
    'https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/v1.3.2/icm-windows-amd64.exe',
  );
  assert.throws(() => releaseDownloadUrl('latest', 'SHA256SUMS'), /concrete CLI release tag/);
  assert.throws(() => releaseDownloadUrl('', 'SHA256SUMS'), /concrete CLI release tag/);
});

test('pickLatestCliTag skips extension releases, drafts, and prereleases', () => {
  const releases = [
    { tag_name: 'extension-v0.3.0' },
    { tag_name: 'v1.5.0', draft: true },
    { tag_name: 'v1.6.0-rc.1', prerelease: true },
    { tag_name: 'v1.4.0' },
    { tag_name: 'extension-v0.2.0' },
    { tag_name: 'v1.3.3' },
  ];
  assert.equal(pickLatestCliTag(releases), 'v1.4.0');
  assert.equal(pickLatestCliTag([{ tag_name: 'extension-v0.3.0' }]), null);
  assert.equal(pickLatestCliTag([]), null);
});

test('resolveCliVersion resolves latest to the newest stable CLI tag', async () => {
  const calls: string[] = [];
  const fakeFetch = (async (url: string | URL | Request) => {
    calls.push(String(url));
    return {
      ok: true,
      status: 200,
      json: async () => [
        { tag_name: 'extension-v0.3.0' },
        { tag_name: 'v1.4.0' },
        { tag_name: 'v1.3.3' },
      ],
    } as Response;
  }) as typeof fetch;
  const tag = await resolveCliVersion('latest', fakeFetch);
  assert.equal(tag, 'v1.4.0');
  assert.deepEqual(calls, [RELEASES_API_URL]);
  assert.equal(await resolveCliVersion('v1.2.3', fakeFetch), 'v1.2.3');
  assert.equal(calls.length, 1);

  const emptyFetch = (async () => ({ ok: true, status: 200, json: async () => [] }) as Response) as typeof fetch;
  await assert.rejects(() => resolveCliVersion('latest', emptyFetch), /No stable CLI release/);
});

test('installCliBinary resolves latest and never uses the releases/latest path', async () => {
  const payload = new TextEncoder().encode('fake-binary');
  const sums = `${sha256Hex(payload)}  icm-darwin-arm64\n`;
  const urls: string[] = [];
  const destDir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-install-'));
  const fetchImpl = (async (url: string | URL | Request) => {
    const u = String(url);
    urls.push(u);
    if (u === RELEASES_API_URL) {
      return {
        ok: true,
        status: 200,
        json: async () => [{ tag_name: 'extension-v0.3.0' }, { tag_name: 'v1.4.0' }],
      } as Response;
    }
    if (u.endsWith('/SHA256SUMS')) {
      return { ok: true, status: 200, arrayBuffer: async () => new TextEncoder().encode(sums).buffer } as Response;
    }
    return { ok: true, status: 200, arrayBuffer: async () => payload.buffer } as Response;
  }) as typeof fetch;
  try {
    const result = await installCliBinary({
      version: 'latest',
      destDir,
      platform: 'darwin',
      arch: 'arm64',
      fetchImpl,
    });
    assert.equal(result.version, 'v1.4.0');
    assert.equal(result.target, 'darwin-arm64');
    assert.ok(urls.some((u) => u.includes('/releases/download/v1.4.0/icm-darwin-arm64')));
    assert.equal(urls.some((u) => u.includes('/releases/latest/')), false);
    assert.ok(urls.length >= 3);
    assert.equal(result.path, path.join(destDir, 'icm'));
    assert.equal(fs.existsSync(result.path), true);
  } finally {
    fs.rmSync(destDir, { recursive: true, force: true });
  }
});

test('parseChecksums handles standard, CRLF, star prefix, and invalid lines', () => {
  const hash = 'a'.repeat(64);
  const hash2 = 'B'.repeat(64);
  const text = [
    `${hash}  icm-linux-amd64`,
    `${hash2} *icm-windows-amd64.exe`,
    `# comment`,
    `not a checksum line`,
    `${'c'.repeat(64)} icm-darwin-arm64`,
    '',
  ].join('\r\n');
  const map = parseChecksums(text);
  assert.equal(map.get('icm-linux-amd64'), hash);
  assert.equal(map.get('icm-windows-amd64.exe'), hash2.toLowerCase());
  assert.equal(map.get('icm-darwin-arm64'), 'c'.repeat(64));
  assert.equal(map.size, 3);
});

test('sha256Hex matches the known test vector', () => {
  const bytes = new TextEncoder().encode('abc');
  assert.equal(sha256Hex(bytes), 'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
});

function makeDeps(payload: Uint8Array, sumsText: string, platform = 'darwin', arch = 'arm64') {
  const files = new Map<string, { data: Uint8Array; mode: number }>();
  let mkdirs = 0;
  const calls: string[] = [];
  const deps = {
    version: 'v1.3.2',
    platform,
    arch,
    destDir: '/managed/bin',
    mkdirp: async () => {
      mkdirs += 1;
    },
    join: (...parts: string[]) => parts.join('/'),
    writeFile: async (file: string, data: Uint8Array, mode: number) => {
      files.set(file, { data, mode });
    },
    fetchBytes: async (url: string) => {
      calls.push(url);
      if (url.endsWith('/SHA256SUMS')) return new TextEncoder().encode(sumsText);
      return payload;
    },
  };
  return { deps, files, calls, mkdirs: () => mkdirs };
}

test('downloadReleaseBinary verifies the checksum and writes an executable', async () => {
  const payload = new TextEncoder().encode('fake-binary-bytes');
  const sums = `${sha256Hex(payload)}  icm-darwin-arm64\n`;
  const { deps, files, calls, mkdirs } = makeDeps(payload, sums);
  const result = await downloadReleaseBinary(deps);
  assert.equal(result.target, 'darwin-arm64');
  assert.equal(result.version, 'v1.3.2');
  assert.equal(result.path, '/managed/bin/icm');
  assert.equal(mkdirs(), 1);
  assert.equal(files.get('/managed/bin/icm')?.mode, 0o755);
  assert.deepEqual([...files.get('/managed/bin/icm')!.data], [...payload]);
  assert.equal(calls.length, 2);
  assert.ok(calls[0]?.endsWith('/SHA256SUMS'));
  assert.ok(calls[1]?.endsWith('/icm-darwin-arm64'));
});

test('downloadReleaseBinary rejects a checksum mismatch and writes nothing', async () => {
  const payload = new TextEncoder().encode('fake-binary-bytes');
  const sums = `${'0'.repeat(64)}  icm-darwin-arm64\n`;
  const { deps, files } = makeDeps(payload, sums);
  await assert.rejects(() => downloadReleaseBinary(deps), ChecksumError);
  assert.equal(files.size, 0);
});

test('downloadReleaseBinary rejects a missing checksum entry', async () => {
  const payload = new TextEncoder().encode('fake-binary-bytes');
  const { deps } = makeDeps(payload, `${'a'.repeat(64)}  icm-linux-amd64\n`);
  await assert.rejects(() => downloadReleaseBinary(deps), /no entry for icm-darwin-arm64/);
});

test('downloadReleaseBinary rejects unsupported platforms', async () => {
  const payload = new Uint8Array();
  const { deps } = makeDeps(payload, '', 'freebsd', 'x64');
  await assert.rejects(() => downloadReleaseBinary(deps), /No icm release binary/);
});

test('downloadReleaseBinary uses icm.exe and non-executable mode on Windows', async () => {
  const payload = new TextEncoder().encode('windows-binary');
  const sums = `${sha256Hex(payload)}  icm-windows-amd64.exe\n`;
  const { deps, files } = makeDeps(payload, sums, 'win32', 'x64');
  const result = await downloadReleaseBinary(deps);
  assert.equal(result.path, '/managed/bin/icm.exe');
  assert.equal(files.get('/managed/bin/icm.exe')?.mode, 0o644);
});
