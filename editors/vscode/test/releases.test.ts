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
  checkCliUpdate,
  compareCliVersions,
  extensionVersionFromTag,
  downloadReleaseBinary,
  goArch,
  goOs,
  parseChecksums,
  pickLatestCliTag,
  pickLatestExtensionTag,
  releaseDownloadUrl,
  sha256Hex,
  targetFor,
} from '../src/core/releases';
import {
  MAX_DOWNLOAD_BYTES,
  checkForCliUpdate,
  isApprovedDownloadUrl,
  installCliBinary,
  latestCliTag,
  latestReleaseTags,
  resolveCliVersion,
} from '../src/core/install';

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

test('compareCliVersions handles releases, prereleases, and development builds', () => {
  const cases: [string, string, number][] = [
    ['1.4.0', '1.5.0', -1],
    ['1.5.0', '1.5.0', 0],
    ['v1.5.0', '1.5.0', 0],
    ['1.5.1', '1.5.0', 1],
    ['1.10.0', '1.9.0', 1],
    ['2.0.0', '1.99.99', 1],
    ['1.5.0-rc.1', '1.5.0', -1],
    ['1.5.0-rc.2', '1.5.0-rc.1', 1],
    ['0.0.0-dev', '1.5.0', -1],
    ['0.0.0-dev', '0.0.0', -1],
    ['development', '1.5.0', -1],
    ['1.5', '1.5.0', 0],
    ['', '1.0.0', -1],
  ];
  for (const [a, b, want] of cases) {
    assert.equal(compareCliVersions(a, b), want, `compare(${a}, ${b})`);
  }
});

test('checkCliUpdate reports whether a newer stable release exists', () => {
  assert.deepEqual(checkCliUpdate('1.4.0', 'v1.5.0'), {
    current: '1.4.0',
    latestTag: 'v1.5.0',
    latest: '1.5.0',
    updateAvailable: true,
  });
  assert.equal(checkCliUpdate('1.5.0', 'v1.5.0').updateAvailable, false);
  assert.equal(checkCliUpdate('1.5.1', 'v1.5.0').updateAvailable, false);
  assert.equal(checkCliUpdate('0.0.0-dev', 'v1.5.0').updateAvailable, true);
});

test('latestCliTag and checkForCliUpdate use the releases API and skip non-CLI tags', async () => {
  const fakeFetch = (async () => ({
    ok: true,
    status: 200,
    json: async () => [{ tag_name: 'extension-v0.9.0' }, { tag_name: 'v1.5.0' }, { tag_name: 'v1.4.0' }],
  })) as unknown as typeof fetch;
  assert.equal(await latestCliTag(fakeFetch), 'v1.5.0');
  const check = await checkForCliUpdate('1.4.0', fakeFetch);
  assert.equal(check.latestTag, 'v1.5.0');
  assert.equal(check.updateAvailable, true);

  const httpError = (async () => ({ ok: false, status: 403 })) as unknown as typeof fetch;
  await assert.rejects(() => latestCliTag(httpError), /HTTP 403/);

  const empty = (async () => ({ ok: true, status: 200, json: async () => [] })) as unknown as typeof fetch;
  await assert.rejects(() => checkForCliUpdate('1.4.0', empty), /No stable CLI release/);
});

test('downloadReleaseBinary writes a temp file and renames it into place', async () => {
  const payload = new TextEncoder().encode('binary-data');
  const sums = `${sha256Hex(payload)}  icm-linux-amd64\n`;
  const events: string[] = [];
  const files = new Map<string, { data: Uint8Array; mode: number }>();
  const result = await downloadReleaseBinary({
    version: 'v1.5.0',
    platform: 'linux',
    arch: 'x64',
    destDir: '/managed',
    mkdirp: async () => {},
    join: (...parts) => parts.join('/'),
    writeFile: async (file, data, mode) => {
      events.push(`write:${file}`);
      files.set(file, { data, mode });
    },
    rename: async (from, to) => {
      events.push(`rename:${from}->${to}`);
      const entry = files.get(from);
      assert.ok(entry);
      files.delete(from);
      files.set(to, entry);
    },
    remove: async (file) => {
      events.push(`remove:${file}`);
      files.delete(file);
    },
    fetchBytes: async (url) => (url.endsWith('/SHA256SUMS') ? new TextEncoder().encode(sums) : payload),
  });
  assert.equal(result.path, '/managed/icm');
  assert.equal(events.length, 2);
  assert.match(events[0] ?? '', /^write:\/managed\/icm\.download-[0-9a-f]{12}$/);
  assert.match(events[1] ?? '', /^rename:\/managed\/icm\.download-[0-9a-f]{12}->\/managed\/icm$/);
  assert.deepEqual([...files.keys()], ['/managed/icm']);
  assert.equal(files.get('/managed/icm')?.mode, 0o755);
});

test('downloadReleaseBinary removes the temp file when rename fails', async () => {
  const payload = new TextEncoder().encode('binary-data');
  const sums = `${sha256Hex(payload)}  icm-linux-amd64\n`;
  const removed: string[] = [];
  const files = new Set<string>();
  await assert.rejects(
    () =>
      downloadReleaseBinary({
        version: 'v1.5.0',
        platform: 'linux',
        arch: 'x64',
        destDir: '/managed',
        mkdirp: async () => {},
        join: (...parts) => parts.join('/'),
        writeFile: async (file) => {
          files.add(file);
        },
        rename: async () => {
          throw new Error('rename failed: file is busy');
        },
        remove: async (file) => {
          removed.push(file);
          files.delete(file);
        },
        fetchBytes: async (url) => (url.endsWith('/SHA256SUMS') ? new TextEncoder().encode(sums) : payload),
      }),
    /rename failed/,
  );
  assert.equal(files.size, 0);
  assert.equal(removed.length, 1);
  assert.match(removed[0] ?? '', /\/managed\/icm\.download-/);
});

function fakeResponse(opts: {
  contentLength?: string;
  body?: Uint8Array;
  json?: unknown;
}): Response {
  return {
    ok: true,
    status: 200,
    headers: new Headers(opts.contentLength === undefined ? {} : { 'content-length': opts.contentLength }),
    arrayBuffer: async () => (opts.body ?? new Uint8Array()).buffer,
    json: async () => opts.json ?? [],
  } as unknown as Response;
}

test('installCliBinary rejects declared and actual oversized downloads', async () => {
  const destDir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-install-cap-'));
  try {
    const declaredTooBig = (async (url: string | URL | Request) => {
      if (String(url) === RELEASES_API_URL) return fakeResponse({ json: [{ tag_name: 'v1.5.0' }] });
      if (String(url).endsWith('/SHA256SUMS')) return fakeResponse({ body: new TextEncoder().encode(`${'a'.repeat(64)}  icm-darwin-arm64\n`) });
      return fakeResponse({ contentLength: String(MAX_DOWNLOAD_BYTES + 1) });
    }) as unknown as typeof fetch;
    await assert.rejects(
      () => installCliBinary({ version: 'latest', destDir, platform: 'darwin', arch: 'arm64', fetchImpl: declaredTooBig }),
      /too large/,
    );

    const bodyTooBig = (async (url: string | URL | Request) => {
      if (String(url) === RELEASES_API_URL) return fakeResponse({ json: [{ tag_name: 'v1.5.0' }] });
      if (String(url).endsWith('/SHA256SUMS')) return fakeResponse({ body: new TextEncoder().encode(`${'a'.repeat(64)}  icm-darwin-arm64\n`) });
      return fakeResponse({ body: new Uint8Array(MAX_DOWNLOAD_BYTES + 1) });
    }) as unknown as typeof fetch;
    await assert.rejects(
      () => installCliBinary({ version: 'latest', destDir, platform: 'darwin', arch: 'arm64', fetchImpl: bodyTooBig }),
      /too large/,
    );
    assert.deepEqual(fs.readdirSync(destDir), []);
  } finally {
    fs.rmSync(destDir, { recursive: true, force: true });
  }
});

test('installCliBinary installs atomically through a temp file and rename', async () => {
  const payload = new TextEncoder().encode('atomic-binary');
  const sums = `${sha256Hex(payload)}  icm-linux-x64\n`.replace('linux-x64', 'linux-amd64');
  const destDir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-install-atomic-'));
  const fetchImpl = (async (url: string | URL | Request) => {
    if (String(url) === RELEASES_API_URL) return fakeResponse({ json: [{ tag_name: 'v1.5.0' }, { tag_name: 'extension-v0.4.0' }] });
    if (String(url).endsWith('/SHA256SUMS')) return fakeResponse({ body: new TextEncoder().encode(sums) });
    return fakeResponse({ body: payload });
  }) as unknown as typeof fetch;
  try {
    const res = await installCliBinary({ version: 'latest', destDir, platform: 'linux', arch: 'x64', fetchImpl });
    assert.equal(res.version, 'v1.5.0');
    assert.equal(res.path, path.join(destDir, 'icm'));
    assert.deepEqual(fs.readdirSync(destDir), ['icm']);
    assert.deepEqual([...fs.readFileSync(res.path)], [...payload]);
  } finally {
    fs.rmSync(destDir, { recursive: true, force: true });
  }
});

test('approved download hosts only accept HTTPS GitHub release endpoints', () => {
  assert.equal(isApprovedDownloadUrl('https://github.com/Akashdeep-Patra/icm-agent-memory/releases/download/v1.5.0/SHA256SUMS'), true);
  assert.equal(isApprovedDownloadUrl('https://api.github.com/repos/Akashdeep-Patra/icm-agent-memory/releases'), true);
  assert.equal(isApprovedDownloadUrl('https://objects.githubusercontent.com/fake'), true);
  assert.equal(isApprovedDownloadUrl('https://release-assets.githubusercontent.com/fake'), true);
  assert.equal(isApprovedDownloadUrl('http://github.com/file'), false);
  assert.equal(isApprovedDownloadUrl('https://evil.example/file'), false);
  assert.equal(isApprovedDownloadUrl('not a url'), false);
});

function streamResponse(chunkSize: number, chunks: number): Response {
  let sent = 0;
  const body = new ReadableStream<Uint8Array>({
    pull(controller) {
      if (sent >= chunks) {
        controller.close();
        return;
      }
      sent++;
      controller.enqueue(new Uint8Array(chunkSize));
    },
  });
  return { ok: true, status: 200, headers: new Headers(), body } as unknown as Response;
}

test('installCliBinary stops a streamed download at the byte cap without Content-Length', async () => {
  const destDir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-install-stream-'));
  try {
    const payload = new TextEncoder().encode('binary');
    const sums = `${sha256Hex(payload)}  icm-darwin-arm64\n`;
    const fetchImpl = (async (url: string | URL | Request) => {
      const u = String(url);
      if (u === RELEASES_API_URL) return fakeResponse({ json: [{ tag_name: 'v1.5.0' }] });
      if (u.endsWith('/SHA256SUMS')) return fakeResponse({ body: new TextEncoder().encode(sums) });
      return streamResponse(4 * 1024 * 1024, 17); // 68 MiB, no content-length header
    }) as unknown as typeof fetch;
    await assert.rejects(
      () => installCliBinary({ version: 'latest', destDir, platform: 'darwin', arch: 'arm64', fetchImpl }),
      /too large/,
    );
    assert.deepEqual(fs.readdirSync(destDir), []);
  } finally {
    fs.rmSync(destDir, { recursive: true, force: true });
  }
});

test('installCliBinary follows approved GitHub asset redirects and rejects others', async () => {
  const payload = new TextEncoder().encode('redirected-binary');
  const sums = `${sha256Hex(payload)}  icm-darwin-arm64\n`;
  const destDir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-install-redirect-'));
  try {
    const assetUrl = releaseDownloadUrl('v1.5.0', 'icm-darwin-arm64');
    const goodFetch = (async (url: string | URL | Request) => {
      const u = String(url);
      if (u === RELEASES_API_URL) return fakeResponse({ json: [{ tag_name: 'v1.5.0' }] });
      if (u.endsWith('/SHA256SUMS')) return fakeResponse({ body: new TextEncoder().encode(sums) });
      if (u === assetUrl) {
        return {
          ok: false,
          status: 302,
          headers: new Headers({ location: 'https://objects.githubusercontent.com/asset-1' }),
        } as unknown as Response;
      }
      if (u === 'https://objects.githubusercontent.com/asset-1') return fakeResponse({ body: payload });
      throw new Error(`unexpected URL ${u}`);
    }) as unknown as typeof fetch;
    const res = await installCliBinary({ version: 'v1.5.0', destDir, platform: 'darwin', arch: 'arm64', fetchImpl: goodFetch });
    assert.equal(res.version, 'v1.5.0');
    assert.deepEqual([...fs.readFileSync(res.path)], [...payload]);

    const badFetch = (async (url: string | URL | Request) => {
      const u = String(url);
      if (u === RELEASES_API_URL) return fakeResponse({ json: [{ tag_name: 'v1.5.0' }] });
      if (u.endsWith('/SHA256SUMS')) return fakeResponse({ body: new TextEncoder().encode(sums) });
      if (u === assetUrl) {
        return {
          ok: false,
          status: 302,
          headers: new Headers({ location: 'https://evil.example/icm-darwin-arm64' }),
        } as unknown as Response;
      }
      throw new Error(`unexpected URL ${u}`);
    }) as unknown as typeof fetch;
    await assert.rejects(
      () => installCliBinary({ version: 'v1.5.0', destDir: path.join(destDir, 'bad'), platform: 'darwin', arch: 'arm64', fetchImpl: badFetch }),
      /Refusing redirect to unapproved host/,
    );
  } finally {
    fs.rmSync(destDir, { recursive: true, force: true });
  }
});


test('pickLatestExtensionTag skips CLI releases, drafts, and prereleases', () => {
  const releases = [
    { tag_name: 'v1.6.0' },
    { tag_name: 'extension-v0.5.0' },
    { tag_name: 'extension-v0.7.0', draft: true },
    { tag_name: 'extension-v0.8.0-rc.1', prerelease: true },
    { tag_name: 'extension-v0.6.0' },
    { tag_name: 'extension-v0.4.0' },
  ];
  assert.equal(pickLatestExtensionTag(releases), 'extension-v0.6.0');
  assert.equal(pickLatestExtensionTag([{ tag_name: 'v1.6.0' }]), null);
  assert.equal(pickLatestExtensionTag([]), null);
  assert.equal(extensionVersionFromTag('extension-v0.6.0'), '0.6.0');
  assert.equal(extensionVersionFromTag('v1.6.0'), '1.6.0');
});

test('latestReleaseTags fetches CLI and extension tags in one request', async () => {
  let calls = 0;
  const fakeFetch = (async () => {
    calls++;
    return {
      ok: true,
      status: 200,
      json: async () => [
        { tag_name: 'extension-v0.7.0' },
        { tag_name: 'v1.7.0' },
        { tag_name: 'v1.6.0' },
        { tag_name: 'extension-v0.6.0' },
      ],
    } as Response;
  }) as typeof fetch;
  assert.deepEqual(await latestReleaseTags(fakeFetch), {
    cliTag: 'v1.7.0',
    extensionTag: 'extension-v0.7.0',
  });
  assert.equal(calls, 1);
});

test('latestReleaseTags uses an optional token for rate-limited release checks', async () => {
  const previous = process.env.ICM_GITHUB_TOKEN;
  process.env.ICM_GITHUB_TOKEN = 'test-token';
  let headers: Record<string, string> | undefined;
  const fakeFetch = (async (_url: string, init?: RequestInit) => {
    headers = init?.headers as Record<string, string> | undefined;
    return {
      ok: true,
      status: 200,
      json: async () => [{ tag_name: 'v1.8.0' }],
    } as Response;
  }) as typeof fetch;
  try {
    await latestReleaseTags(fakeFetch);
  } finally {
    if (previous === undefined) delete process.env.ICM_GITHUB_TOKEN;
    else process.env.ICM_GITHUB_TOKEN = previous;
  }
  assert.equal(headers?.Authorization, 'Bearer test-token');
  assert.equal(headers?.['User-Agent'], 'icm-vscode-extension');
});
