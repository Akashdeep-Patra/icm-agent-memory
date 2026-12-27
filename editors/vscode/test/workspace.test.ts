import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  activeStageFrom,
  detectAgents,
  detectAgentEvidence,
  findIcmRoot,
  isInitialized,
  readAuto,
  readLessons,
  readStages,
  resolveWorkspaceRoot,
} from '../src/core/workspace';
import { parseLessons } from '../src/core/parsers';

function tempDir(prefix = 'icm-ext-'): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), prefix));
}

function write(root: string, rel: string, content: string): void {
  const file = path.join(root, rel);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, content);
}

test('findIcmRoot walks up to the folder that contains icm/', () => {
  const root = tempDir();
  try {
    fs.mkdirSync(path.join(root, 'icm', '01-problem'), { recursive: true });
    const nested = path.join(root, 'src', 'deep', 'deeper');
    fs.mkdirSync(nested, { recursive: true });
    assert.equal(findIcmRoot(nested), root);
    assert.equal(findIcmRoot(root), root);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('findIcmRoot returns null when no icm folder exists', () => {
  const root = tempDir();
  try {
    assert.equal(findIcmRoot(root), null);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('resolveWorkspaceRoot prefers the ICM root above the active file', () => {
  const root = tempDir();
  try {
    write(root, 'icm/01-problem/CONTEXT.md', '# Problem\n');
    const other = tempDir('icm-other-');
    try {
      const nested = path.join(root, 'pkg');
      fs.mkdirSync(nested, { recursive: true });
      const resolved = resolveWorkspaceRoot({
        folders: [other],
        activeFile: path.join(nested, 'main.go'),
      });
      assert.deepEqual(resolved, { root, initialized: true });
    } finally {
      fs.rmSync(other, { recursive: true, force: true });
    }
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('resolveWorkspaceRoot uses the first folder for a new repo', () => {
  const root = tempDir();
  try {
    assert.deepEqual(resolveWorkspaceRoot({ folders: [root] }), { root, initialized: false });
    assert.equal(resolveWorkspaceRoot({ folders: [] }), null);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('isInitialized requires stage 01 CONTEXT.md', () => {
  const root = tempDir();
  try {
    fs.mkdirSync(path.join(root, 'icm'), { recursive: true });
    assert.equal(isInitialized(root), false);
    write(root, 'icm/01-problem/CONTEXT.md', '# Problem\n');
    assert.equal(isInitialized(root), true);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('readStages reports all five stages and file state', () => {
  const root = tempDir();
  try {
    write(root, 'icm/01-problem/CONTEXT.md', '# Problem\n');
    write(root, 'icm/05-reflection/CONTEXT.md', '# Reflection\n');
    const stages = readStages(root);
    assert.equal(stages.length, 5);
    assert.deepEqual(stages.map((s) => s.id), [
      '01-problem',
      '02-planning',
      '03-implementation',
      '04-testing',
      '05-reflection',
    ]);
    assert.equal(stages[0]?.exists, true);
    assert.equal(stages[0]?.file, 'icm/01-problem/CONTEXT.md');
    assert.equal(stages[4]?.exists, true);
    assert.ok(stages[4]?.updatedAt);
    assert.equal(stages[1]?.exists, false);
    assert.equal(stages[1]?.updatedAt, undefined);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('readLessons reads lessons with line numbers and tolerates a missing file', () => {
  const root = tempDir();
  try {
    assert.deepEqual(readLessons(root), []);
    write(
      root,
      'graphify-out/memory/LESSONS.md',
      '# Lessons Learned\n\n- [2026-12-16 10:30:00] [03-implementation] Run migrations\n- [2026-12-16 10:31:00] [pinned] Keep this\n',
    );
    const lessons = readLessons(root);
    assert.equal(lessons.length, 2);
    assert.equal(lessons[0]?.line, 3);
    assert.equal(lessons[1]?.pinned, true);
    assert.equal(lessons[1]?.stage, '');
    assert.equal(lessons[1]?.text, 'Keep this');
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('readLessons handles CRLF files and blank lines', () => {
  const root = tempDir();
  try {
    write(
      root,
      'graphify-out/memory/LESSONS.md',
      '# Lessons Learned\r\n\r\n- [2026-12-16 10:30:00] [01-problem] Windows line endings\r\n',
    );
    const lessons = readLessons(root);
    assert.equal(lessons.length, 1);
    assert.equal(lessons[0]?.line, 3);
    assert.equal(lessons[0]?.text, 'Windows line endings');
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('readAuto parses enabled flags, caps, and decay days', () => {
  const root = tempDir();
  try {
    assert.equal(readAuto(root), null);
    write(
      root,
      'icm/auto.json',
      JSON.stringify({
        enabled: true,
        memory: { enabled: true, max_lines: 50, decay_days: 7 },
        cleanup: { enabled: false },
      }),
    );
    assert.deepEqual(readAuto(root), {
      enabled: true,
      memoryEnabled: true,
      cleanupEnabled: false,
      maxLines: 50,
      decayDays: 7,
    });
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('readAuto applies safe defaults for missing or invalid values', () => {
  const root = tempDir();
  try {
    write(root, 'icm/auto.json', '{broken');
    assert.equal(readAuto(root), null);
    write(root, 'icm/auto.json', JSON.stringify({ memory: { max_lines: 0, decay_days: -2 }, cleanup: {} }));
    assert.deepEqual(readAuto(root), {
      enabled: true,
      memoryEnabled: true,
      cleanupEnabled: true,
      maxLines: 100,
      decayDays: 0,
    });
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('activeStageFrom picks the last known lesson stage and defaults to 01-problem', () => {
  const lessons = parseLessons(
    [
      '- [2026-12-16 10:30:00] [02-planning] plan step',
      '- [2026-12-16 10:31:00] [04-testing] test step',
      '- [2026-12-16 10:32:00] [unknown-stage] not a stage',
      '- [2026-12-16 10:33:00] no stage',
    ].join('\n'),
  );
  assert.equal(activeStageFrom(lessons), '04-testing');
  assert.equal(activeStageFrom([]), '01-problem');
  assert.equal(activeStageFrom(parseLessons('- [2026-12-16 10:30:00] plain')), '01-problem');
});

test('detectAgents ignores files created by ICM (no self-detection)', () => {
  const root = tempDir();
  const home = tempDir('icm-home-');
  try {
    write(root, 'CLAUDE.md', '# rules');
    write(root, 'GEMINI.md', '# rules');
    write(root, 'AGENTS.md', '# rules');
    write(root, '.cursor/rules/icm-agent-memory.mdc', '# rules');
    write(root, '.github/copilot-instructions.md', '# rules');
    write(root, '.gemini/settings.json', '{}');
    assert.deepEqual(detectAgents({ root, home, env: {}, extensionIds: [] }), []);
    const evidence = detectAgentEvidence({ root, home, env: {}, extensionIds: [] });
    assert.equal(evidence.find((e) => e.id === 'cursor')?.evidence.length, 0);
    assert.equal(evidence.find((e) => e.id === 'claude')?.evidence.length, 0);
    assert.equal(evidence.find((e) => e.id === 'gemini')?.evidence.length, 0);
    assert.equal(evidence.find((e) => e.id === 'vscode')?.evidence.length, 0);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
    fs.rmSync(home, { recursive: true, force: true });
  }
});

test('detectAgents finds VS Code from env and extension ids, not Copilot instructions', () => {
  const root = tempDir();
  const home = tempDir('icm-home-');
  try {
    assert.deepEqual(detectAgents({ root, home, env: { TERM_PROGRAM: 'vscode' }, extensionIds: [] }), ['vscode']);
    assert.deepEqual(detectAgents({ root, home, env: { TERM_PROGRAM: 'VSCode' }, extensionIds: [] }), ['vscode']);
    assert.deepEqual(detectAgents({ root, home, env: { VSCODE_PID: '1' }, extensionIds: [] }), ['vscode']);
    assert.deepEqual(detectAgents({ root, home, env: {}, extensionIds: ['GitHub.copilot-chat'] }), ['vscode']);
    write(root, '.github/copilot-instructions.md', '# rules');
    assert.deepEqual(detectAgents({ root, home, env: {}, extensionIds: [] }), []);
    assert.deepEqual(
      detectAgents({ root, home, env: { TERM_PROGRAM: 'vscode', CLAUDECODE: '1' }, extensionIds: [] }),
      ['vscode', 'claude'],
    );
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
    fs.rmSync(home, { recursive: true, force: true });
  }
});

test('detectAgents uses environment hints and installed extension ids', () => {
  const home = tempDir('icm-home-');
  try {
    const fromEnv = detectAgents({ home, env: { CURSOR_TRACE_ID: '1', GEMINI_CLI: '1' }, extensionIds: [] });
    assert.deepEqual(fromEnv, ['cursor', 'gemini']);
    const fromExt = detectAgents({
      home,
      env: {},
      extensionIds: ['Anthropic.claude-code', 'openai.chatgpt', 'somepublisher.gemini-helper'],
    });
    assert.deepEqual(fromExt, ['claude', 'gemini', 'codex']);
    const fromHome = detectAgents({ home, env: {}, extensionIds: [] });
    assert.deepEqual(fromHome, []);
    fs.mkdirSync(path.join(home, '.claude'), { recursive: true });
    assert.deepEqual(detectAgents({ home, env: {}, extensionIds: [] }), ['claude']);
  } finally {
    fs.rmSync(home, { recursive: true, force: true });
  }
});

test('atomicWriteFileSync writes content and leaves no temporary file', async () => {
  const { atomicWriteFileSync } = await import('../src/core/workspace');
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-atomic-'));
  try {
    const file = path.join(dir, 'nested', 'config.json');
    atomicWriteFileSync(file, '{"one":1}\n');
    assert.equal(fs.readFileSync(file, 'utf8'), '{"one":1}\n');
    assert.deepEqual(fs.readdirSync(path.dirname(file)), ['config.json']);
    atomicWriteFileSync(file, '{"two":2}\n');
    assert.equal(fs.readFileSync(file, 'utf8'), '{"two":2}\n');
    assert.deepEqual(fs.readdirSync(path.dirname(file)), ['config.json']);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('atomicWriteFileSync keeps the old file when the target is a directory', async () => {
  const { atomicWriteFileSync } = await import('../src/core/workspace');
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-atomic-fail-'));
  try {
    const target = path.join(dir, 'taken');
    fs.mkdirSync(target);
    assert.throws(() => atomicWriteFileSync(target, 'x'));
    assert.deepEqual(fs.readdirSync(dir), ['taken']);
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});
