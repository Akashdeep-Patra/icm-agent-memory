import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { collectState } from '../src/core/state';
import type { Runner, RunOptions } from '../src/core/runner';

function tempRepo(): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-state-'));
  fs.mkdirSync(path.join(root, 'icm', '01-problem'), { recursive: true });
  fs.mkdirSync(path.join(root, 'graphify-out', 'memory'), { recursive: true });
  fs.writeFileSync(path.join(root, 'icm', '01-problem', 'CONTEXT.md'), '# Problem\n');
  fs.writeFileSync(
    path.join(root, 'graphify-out', 'memory', 'LESSONS.md'),
    '# Lessons Learned\n\n- [2026-12-16 10:30:00] [03-implementation] Run migrations\n- [2026-12-16 10:31:00] [05-reflection] [pinned] Never delete data\n',
  );
  fs.writeFileSync(path.join(root, 'graphify-out', 'graph.json'), '{"nodes":[],"edges":[]}');
  fs.writeFileSync(
    path.join(root, 'icm', 'auto.json'),
    JSON.stringify({ enabled: true, memory: { enabled: true, max_lines: 100 }, cleanup: { enabled: true } }),
  );
  return root;
}

function fakeRunner(responses: Record<string, { code: number; stdout?: string; stderr?: string }>): Runner {
  return {
    async run(_file: string, args: string[], opts?: RunOptions) {
      assert.ok(_file.length > 0);
      const key = args.join(' ');
      const res = responses[key] ?? { code: 1, stdout: '', stderr: `unexpected command: ${key}` };
      assert.equal(opts?.cwd?.length !== 0, true);
      return { code: res.code, stdout: res.stdout ?? '', stderr: res.stderr ?? '', timedOut: false };
    },
  };
}

test('collectState assembles files and CLI results', async () => {
  const root = tempRepo();
  try {
    const runner = fakeRunner({
      version: { code: 0, stdout: 'icm 1.3.2\n' },
      status: {
        code: 0,
        stdout: `project: ${root}\nharness: claude\nicm: 1.3.2\ngraph: built-in (12 nodes, 30 edges)\nlessons file: ${root}/graphify-out/memory/LESSONS.md (2 lessons)\n`,
      },
      doctor: {
        code: 0,
        stdout: "ok   - ICM folders exist (run 'icm init' if missing)\nok   - harness rule files exist\ninfo - graph engine: built-in Go\ndoctor: all checks passed\n",
      },
      detect: { code: 0, stdout: 'claude\n' },
    });
    const state = await collectState({
      root,
      workspaceName: 'demo',
      cli: { found: true, path: '/usr/local/bin/icm', source: 'path' },
      runner,
      trusted: true,
      platform: 'darwin',
      arch: 'arm64',
      home: path.join(root, 'fakehome'),
      env: {},
      extensionIds: [],
    });
    assert.equal(state.initialized, true);
    assert.equal(state.cli.version, '1.3.2');
    assert.equal(state.harness, 'claude');
    assert.equal(state.stages.length, 5);
    assert.equal(state.stages[0]?.exists, true);
    assert.equal(state.lessons.length, 2);
    assert.equal(state.activeStage, '05-reflection');
    assert.equal(state.graph.exists, true);
    assert.equal(state.graph.nodes, 12);
    assert.equal(state.graph.edges, 30);
    assert.ok(state.graph.updatedAt);
    assert.equal(state.doctor?.ok, true);
    assert.equal(state.auto?.maxLines, 100);
    assert.equal(state.workspaceName, 'demo');
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('collectState reports a failing doctor as not ok without hiding files', async () => {
  const root = tempRepo();
  try {
    const runner = fakeRunner({
      version: { code: 0, stdout: 'icm 1.3.2' },
      status: { code: 0, stdout: 'harness: unknown\ngraph: built-in (not built yet; run \'icm graph update\')' },
      doctor: { code: 1, stdout: 'FAIL - harness rule files exist\ndoctor: some checks failed\n' },
      detect: { code: 0, stdout: 'unknown\n' },
    });
    const state = await collectState({
      root,
      cli: { found: true, path: '/bin/icm', source: 'path' },
      runner,
      trusted: true,
      platform: 'linux',
      arch: 'x64',
      home: path.join(root, 'fakehome'),
      env: {},
    });
    assert.equal(state.doctor?.ok, false);
    assert.equal(state.doctor?.checks[0]?.status, 'fail');
    // A rule-file failure does not mark an initialized repository as uninitialized.
    assert.equal(state.initialized, true);
    assert.equal(state.harness, 'unknown');
    assert.equal(state.graph.exists, true);
    assert.equal(state.graph.nodes, 0);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('collectState clears initialized only when doctor reports missing ICM folders', async () => {
  const root = tempRepo();
  try {
    const runner = fakeRunner({
      version: { code: 0, stdout: 'icm 1.3.2' },
      status: { code: 0, stdout: 'harness: claude\n' },
      doctor: { code: 1, stdout: "FAIL - ICM folders exist (run 'icm init' if missing)\nFAIL - harness rule files exist\ndoctor: some checks failed\n" },
      detect: { code: 0, stdout: 'claude\n' },
    });
    const state = await collectState({
      root,
      cli: { found: true, path: '/bin/icm', source: 'path' },
      runner,
      trusted: true,
      platform: 'linux',
      arch: 'x64',
      home: path.join(root, 'fakehome'),
      env: {},
    });
    assert.equal(state.doctor?.ok, false);
    assert.equal(state.initialized, false);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('collectState works without a CLI binary and still reads files', async () => {
  const root = tempRepo();
  try {
    const runner = fakeRunner({});
    const state = await collectState({
      root,
      cli: { found: false },
      runner,
      trusted: true,
      platform: 'win32',
      arch: 'x64',
      home: path.join(root, 'fakehome'),
      env: {},
    });
    assert.equal(state.cli.found, false);
    assert.equal(state.initialized, true);
    assert.equal(state.lessons.length, 2);
    assert.equal(state.doctor, null);
    assert.equal(state.harness, null);
    assert.equal(state.platform.os, 'win32');
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('knownVersion skips the version call and status supplies the harness without detect', async () => {
  const root = tempRepo();
  try {
    const calls: string[] = [];
    const runner: Runner = {
      async run(_file, args) {
        calls.push(args[0] ?? '');
        if (args[0] === 'status') {
          return { code: 0, stdout: 'harness: claude\ngraph: built-in (3 nodes, 2 edges)\n', stderr: '', timedOut: false };
        }
        if (args[0] === 'doctor') {
          return { code: 0, stdout: 'doctor: all checks passed\n', stderr: '', timedOut: false };
        }
        return { code: 1, stdout: '', stderr: `unexpected command ${args[0]}`, timedOut: false };
      },
    };
    const state = await collectState({
      root,
      cli: { found: true, path: '/bin/icm', source: 'path' },
      runner,
      trusted: true,
      platform: 'linux',
      arch: 'x64',
      knownVersion: '1.2.3',
      home: path.join(root, 'fakehome'),
      env: {},
    });
    assert.equal(state.cli.version, '1.2.3');
    assert.equal(state.harness, 'claude');
    assert.deepEqual(calls.sort(), ['doctor', 'status']);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('detect runs only when status gives no harness', async () => {
  const root = tempRepo();
  try {
    const calls: string[] = [];
    const runner: Runner = {
      async run(_file, args) {
        calls.push(args[0] ?? '');
        if (args[0] === 'status') return { code: 1, stdout: '', stderr: 'boom', timedOut: false };
        if (args[0] === 'doctor') return { code: 0, stdout: 'doctor: all checks passed\n', stderr: '', timedOut: false };
        if (args[0] === 'detect') return { code: 0, stdout: 'gemini\n', stderr: '', timedOut: false };
        return { code: 0, stdout: '', stderr: '', timedOut: false };
      },
    };
    const state = await collectState({
      root,
      cli: { found: true, path: '/bin/icm', source: 'path' },
      runner,
      trusted: true,
      platform: 'darwin',
      arch: 'arm64',
      knownVersion: '1.2.3',
      home: path.join(root, 'fakehome'),
      env: {},
    });
    assert.equal(state.harness, 'gemini');
    assert.deepEqual(calls.sort(), ['detect', 'doctor', 'status']);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('without a known version the version command runs once', async () => {
  const root = tempRepo();
  try {
    const calls: string[] = [];
    const runner: Runner = {
      async run(_file, args) {
        calls.push(args[0] ?? '');
        if (args[0] === 'version') return { code: 0, stdout: 'icm 9.9.9\n', stderr: '', timedOut: false };
        if (args[0] === 'status') return { code: 0, stdout: 'harness: claude\n', stderr: '', timedOut: false };
        if (args[0] === 'doctor') return { code: 0, stdout: 'doctor: all checks passed\n', stderr: '', timedOut: false };
        return { code: 0, stdout: '', stderr: '', timedOut: false };
      },
    };
    const state = await collectState({
      root,
      cli: { found: true, path: '/bin/icm', source: 'path' },
      runner,
      trusted: true,
      platform: 'darwin',
      arch: 'arm64',
      home: path.join(root, 'fakehome'),
      env: {},
    });
    assert.equal(state.cli.version, '9.9.9');
    assert.deepEqual(calls.sort(), ['doctor', 'status', 'version']);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('collectState without a workspace root returns an empty safe state', async () => {
  const runner = fakeRunner({});
  const state = await collectState({
    root: null,
    cli: { found: true, path: '/bin/icm', source: 'path' },
    runner,
    trusted: false,
    platform: 'darwin',
    arch: 'arm64',
    env: {},
    home: os.tmpdir(),
  });
  assert.equal(state.root, null);
  assert.equal(state.initialized, false);
  assert.equal(state.lessons.length, 0);
  assert.equal(state.stages.length, 5);
  assert.equal(state.trusted, false);
});
