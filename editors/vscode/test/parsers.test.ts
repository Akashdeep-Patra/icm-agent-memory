import test from 'node:test';
import assert from 'node:assert/strict';
import {
  formatAge,
  parseDashboardUrl,
  parseDetect,
  parseDoctor,
  parseLessonLine,
  parseLessons,
  parseStatus,
  parseVersion,
  safeJsonParse,
  summarizeCliFailure,
} from '../src/core/parsers';

test('parseLessonLine parses a normal lesson', () => {
  const lesson = parseLessonLine('- [2026-12-16 10:30:00] [03-implementation] Run migrations before tests', 4);
  assert.deepEqual(lesson, {
    line: 4,
    timestamp: '2026-12-16 10:30:00',
    stage: '03-implementation',
    pinned: false,
    text: 'Run migrations before tests',
  });
});

test('parseLessonLine parses a pinned lesson and strips the marker', () => {
  const lesson = parseLessonLine('- [2026-12-16 10:30:00] [05-reflection] [pinned] Never delete production data', 2);
  assert.equal(lesson?.pinned, true);
  assert.equal(lesson?.text, 'Never delete production data');
  assert.equal(lesson?.stage, '05-reflection');
});

test('parseLessonLine treats [pinned] without a stage as a pinned lesson', () => {
  const lesson = parseLessonLine('- [2026-12-16 11:00:00] [pinned] Keep this forever', 3);
  assert.equal(lesson?.pinned, true);
  assert.equal(lesson?.stage, '');
  assert.equal(lesson?.text, 'Keep this forever');
});

test('parseLessonLine handles a lesson without stage', () => {
  const lesson = parseLessonLine('- [2026-11-01 00:00:00] Check PowerShell quoting on Windows', 5);
  assert.equal(lesson?.stage, '');
  assert.equal(lesson?.text, 'Check PowerShell quoting on Windows');
});

test('parseLessonLine handles CRLF line endings', () => {
  const lesson = parseLessonLine('- [2026-12-16 10:30:00] [01-problem] CRLF lesson\r', 1);
  assert.equal(lesson?.text, 'CRLF lesson');
});

test('parseLessonLine ignores non-lesson lines and malformed lines', () => {
  assert.equal(parseLessonLine('# Lessons Learned', 1), null);
  assert.equal(parseLessonLine('', 2), null);
  assert.equal(parseLessonLine('- [2026-12-16] missing time', 3), null);
  assert.equal(parseLessonLine('- not a timestamped lesson', 4), null);
  assert.equal(parseLessonLine('  - [2026-12-16 10:30:00] indented', 5), null);
});

test('parseLessonLine keeps brackets in the lesson text', () => {
  const lesson = parseLessonLine('- [2026-12-16 10:30:00] [02-planning] Use [alpha] and [beta] carefully', 6);
  assert.equal(lesson?.text, 'Use [alpha] and [beta] carefully');
  assert.equal(lesson?.stage, '02-planning');
});

test('parseLessons keeps line numbers and skips headers', () => {
  const md = ['# Lessons Learned', '', '- [2026-12-16 10:30:00] [01-problem] First', 'junk', '- [2026-12-16 10:31:00] Second'].join('\n');
  const lessons = parseLessons(md);
  assert.equal(lessons.length, 2);
  assert.equal(lessons[0]?.line, 3);
  assert.equal(lessons[1]?.line, 5);
  assert.equal(lessons[1]?.stage, '');
});

test('parseDoctor parses ok, FAIL, and info lines', () => {
  const out = [
    "ok   - ICM folders exist (run 'icm init' if missing)",
    'FAIL - harness rule files exist',
    'info - graph engine: built-in Go',
    'doctor: some checks failed',
  ].join('\n');
  const result = parseDoctor(out);
  assert.equal(result.ok, false);
  assert.equal(result.checks.length, 3);
  assert.deepEqual(result.checks[1], { status: 'fail', label: 'harness rule files exist' });
  assert.equal(result.checks[2]?.status, 'info');
});

test('parseDoctor reports ok for a passing run', () => {
  const out = ['ok   - ICM folders exist', 'doctor: all checks passed'].join('\r\n');
  const result = parseDoctor(out);
  assert.equal(result.ok, true);
  assert.equal(result.checks.length, 1);
});

test('parseDoctor fails closed when the final line is missing', () => {
  const result = parseDoctor('ok   - ICM folders exist');
  assert.equal(result.ok, false);
});

test('parseStatus parses a built graph and lessons', () => {
  const out = [
    'project: /tmp/demo',
    'harness: claude',
    'icm: 1.3.2',
    'graph: built-in (1028 nodes, 3668 edges)',
    'lessons file: /tmp/demo/graphify-out/memory/LESSONS.md (4 lessons)',
  ].join('\n');
  const parsed = parseStatus(out);
  assert.equal(parsed.project, '/tmp/demo');
  assert.equal(parsed.harness, 'claude');
  assert.equal(parsed.version, '1.3.2');
  assert.equal(parsed.graphBuilt, true);
  assert.equal(parsed.nodes, 1028);
  assert.equal(parsed.edges, 3668);
  assert.equal(parsed.lessonsCount, 4);
});

test('parseStatus handles an unbuilt graph and missing lessons file', () => {
  const out = [
    'project: C:\\work\\demo',
    'harness: unknown',
    "graph: built-in (not built yet; run 'icm graph update')",
    "lessons file: not created yet (run 'icm init')",
  ].join('\r\n');
  const parsed = parseStatus(out);
  assert.equal(parsed.graphBuilt, false);
  assert.equal(parsed.nodes, 0);
  assert.equal(parsed.lessonsCount, undefined);
  assert.equal(parsed.project, 'C:\\work\\demo');
});

test('parseStatus handles singular lesson wording', () => {
  const parsed = parseStatus('lessons file: /x (1 lesson)');
  assert.equal(parsed.lessonsCount, 1);
});

test('parseDetect returns the first non-empty line', () => {
  assert.equal(parseDetect('\nclaude\n'), 'claude');
  assert.equal(parseDetect('  \r\nunknown\r\n'), 'unknown');
  assert.equal(parseDetect(''), null);
});

test('parseVersion reads the icm version', () => {
  assert.equal(parseVersion('icm 1.3.2\n'), '1.3.2');
  assert.equal(parseVersion('icm 0.0.0-dev'), '0.0.0-dev');
  assert.equal(parseVersion('noise'), null);
});

test('parseDashboardUrl reads the graph serve URL and ignores other text', () => {
  const out = 'Graph dashboard: http://127.0.0.1:45678\nWatching for changes. Press Ctrl+C to stop.\n';
  assert.equal(parseDashboardUrl(out), 'http://127.0.0.1:45678');
  assert.equal(parseDashboardUrl('nothing here'), null);
});

test('safeJsonParse returns null for invalid json', () => {
  assert.deepEqual(safeJsonParse<{ a: number }>('{"a":1}'), { a: 1 });
  assert.equal(safeJsonParse('{broken'), null);
});

test('formatAge handles missing, recent, and old timestamps', () => {
  const now = new Date('2026-12-25T12:00:00Z');
  assert.equal(formatAge(undefined, now), 'not built');
  assert.equal(formatAge('not-a-date', now), 'unknown age');
  assert.equal(formatAge('2026-12-25T11:59:40Z', now), 'just now');
  assert.equal(formatAge('2026-12-25T11:45:00Z', now), '15m old');
  assert.equal(formatAge('2026-12-25T09:00:00Z', now), '3h old');
  assert.equal(formatAge('2026-12-22T12:00:00Z', now), '3d old');
  assert.equal(formatAge('2026-12-26T12:00:00Z', now), 'just now');
});

test('summarizeCliFailure picks the FAIL or error line instead of setup notes', () => {
  const raw = 'note: setup is incomplete\nFAIL - harness rule files exist\ndoctor: some checks failed';
  assert.equal(summarizeCliFailure(raw), 'FAIL - harness rule files exist');
  assert.equal(summarizeCliFailure('noise\nerror: permission denied\nmore'), 'error: permission denied');
  assert.equal(summarizeCliFailure('first line\nsecond line'), 'first line');
  assert.equal(summarizeCliFailure('   '), '');
});
