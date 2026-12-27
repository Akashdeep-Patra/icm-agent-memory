import test from 'node:test';
import assert from 'node:assert/strict';
import { buildLiveServeArgs, isLoopbackHost } from '../src/shared/dashboard';
import { buildToolArgs, getTool } from '../src/shared/tools';
import { parseLessons } from '../src/core/parsers';
import { connectMcpConfig, disconnectMcpConfig, getMcpTarget } from '../src/core/mcp';
import { checkCliUpdate, compareCliVersions } from '../src/core/releases';

test('buildLiveServeArgs passes --allow-host only for forwarded hosts', () => {
  assert.deepEqual(buildLiveServeArgs(8765), ['graph', 'serve', '.', '--port', '8765']);
  assert.deepEqual(buildLiveServeArgs(8765, '127.0.0.1'), ['graph', 'serve', '.', '--port', '8765']);
  assert.deepEqual(buildLiveServeArgs(8765, 'localhost'), ['graph', 'serve', '.', '--port', '8765']);
  assert.deepEqual(buildLiveServeArgs(8765, '[::1]'), ['graph', 'serve', '.', '--port', '8765']);
  assert.deepEqual(buildLiveServeArgs(8765, '  '), ['graph', 'serve', '.', '--port', '8765']);
  assert.deepEqual(buildLiveServeArgs(8765, 'demo-8765.app.github.dev'), [
    'graph',
    'serve',
    '.',
    '--port',
    '8765',
    '--allow-host',
    'demo-8765.app.github.dev',
  ]);
  assert.equal(isLoopbackHost('LOCALHOST'), true);
  assert.equal(isLoopbackHost('evil.example'), false);
});

test('load: parsing 20,000 lessons stays fast and keeps every entry', () => {
  const lines = ['# Lessons Learned', ''];
  for (let i = 0; i < 20000; i++) {
    lines.push(`- [2026-12-15 10:00:00] [05-reflection] lesson number ${i} about caching`);
  }
  const text = lines.join('\n') + '\n';
  const started = Date.now();
  const lessons = parseLessons(text);
  const elapsed = Date.now() - started;
  assert.equal(lessons.length, 20000);
  assert.match(lessons[0]?.text ?? '', /lesson number 0\b/);
  assert.match(lessons[19999]?.text ?? '', /lesson number 19999\b/);
  assert.ok(elapsed < 5000, `parseLessons on 20k lines took ${elapsed} ms`);
});

test('load: MCP config connect and disconnect on 2,000 existing servers stays fast', () => {
  const target = getMcpTarget('vscode');
  assert.ok(target);
  const servers: Record<string, unknown> = {};
  for (let i = 0; i < 2000; i++) servers[`server-${i}`] = { type: 'stdio', command: 'node', args: ['x.js'] };
  const existing = JSON.stringify({ servers }, null, 2);
  const started = Date.now();
  const connected = connectMcpConfig(target, existing, '/managed/bin/icm', '/repo');
  const disconnected = disconnectMcpConfig(target, connected.content);
  const elapsed = Date.now() - started;
  assert.equal(connected.ok, true);
  assert.equal(connected.changed, true);
  assert.equal(disconnected.ok, true);
  assert.equal(disconnected.changed, true);
  const parsed = JSON.parse(disconnected.content ?? '{}') as { servers: Record<string, unknown> };
  assert.equal(Object.keys(parsed.servers).length, 2000);
  assert.equal('icm' in parsed.servers, false);
  assert.ok(elapsed < 3000, `MCP config round trip took ${elapsed} ms`);
});

test('load: building tool arguments 10,000 times stays fast and stable', () => {
  const query = getTool('graph-query');
  const remember = getTool('remember');
  assert.ok(query && remember);
  const started = Date.now();
  let last: string[] = [];
  for (let i = 0; i < 10000; i++) {
    last = buildToolArgs(query, { query: `where is handler ${i % 50}`, budget: String(100 + (i % 900)) });
    buildToolArgs(remember, { text: `lesson ${i}`, stage: '05-reflection', pin: i % 2 ? 'yes' : 'no' });
  }
  const elapsed = Date.now() - started;
  assert.deepEqual(last.slice(0, 3), ['graph', 'query', '--budget']);
  assert.ok(elapsed < 4000, `10k tool builds took ${elapsed} ms`);
});

test('load: version comparison and update checks over many inputs stay fast', () => {
  const started = Date.now();
  for (let i = 0; i < 50000; i++) {
    const a = `1.${i % 30}.${i % 7}`;
    const b = `1.${(i + 1) % 30}.0`;
    const cmp = compareCliVersions(a, b);
    assert.ok(cmp >= -1 && cmp <= 1);
    const check = checkCliUpdate(a, `v${b}`);
    assert.equal(check.updateAvailable, cmp < 0);
  }
  const elapsed = Date.now() - started;
  assert.ok(elapsed < 4000, `50k comparisons took ${elapsed} ms`);
});
