import test from 'node:test';
import assert from 'node:assert/strict';
import {
  TOOLS,
  TOOL_GROUPS,
  ToolInputError,
  buildToolArgs,
  getTool,
} from '../src/shared/tools';

test('tool ids are unique and every tool has a valid group', () => {
  const ids = new Set<string>();
  const groups = new Set(TOOL_GROUPS.map((g) => g.id));
  for (const tool of TOOLS) {
    assert.equal(ids.has(tool.id), false, `duplicate tool id ${tool.id}`);
    ids.add(tool.id);
    assert.equal(groups.has(tool.group), true, `unknown group ${tool.group}`);
    assert.ok(tool.title.length > 0);
    assert.ok(tool.description.length > 0);
  }
});

test('every input has options when the kind needs a picker', () => {
  for (const tool of TOOLS) {
    for (const input of tool.inputs) {
      if (['stage', 'harness', 'format', 'pin', 'trigger', 'choice'].includes(input.kind)) {
        assert.ok((input.options ?? []).length > 0, `${tool.id}.${input.key} has no options`);
        if (input.defaultValue) {
          assert.ok((input.options ?? []).includes(input.defaultValue), `${tool.id}.${input.key} default is not in options`);
        }
      }
    }
  }
});

test('remember builds normal, staged, and pinned arguments', () => {
  const tool = getTool('remember');
  assert.ok(tool);
  assert.deepEqual(buildToolArgs(tool, { text: 'Run migrations', stage: '03-implementation', pin: 'no' }), [
    'remember',
    'Run migrations',
    '03-implementation',
  ]);
  assert.deepEqual(buildToolArgs(tool, { text: 'Never delete data', stage: '05-reflection', pin: 'yes' }), [
    'remember',
    '--pin',
    'Never delete data',
    '05-reflection',
  ]);
  assert.deepEqual(buildToolArgs(tool, { text: 'No stage' }), ['remember', 'No stage']);
});

test('remember keeps shell characters inside one argument', () => {
  const tool = getTool('remember');
  assert.ok(tool);
  const text = 'Use "rm -rf" only with care; echo $(whoami) | cat';
  assert.deepEqual(buildToolArgs(tool, { text, stage: '05-reflection' }), ['remember', text, '05-reflection']);
});

test('required text inputs throw a readable error', () => {
  const tool = getTool('remember');
  assert.ok(tool);
  assert.throws(() => buildToolArgs(tool, { text: '   ', stage: '05-reflection' }), ToolInputError);
  const query = getTool('graph-query');
  assert.ok(query);
  assert.throws(() => buildToolArgs(query, { query: '' }), /Question is required/);
});

test('graph query includes the budget only when set', () => {
  const tool = getTool('graph-query');
  assert.ok(tool);
  assert.deepEqual(buildToolArgs(tool, { query: 'where is auth', budget: '600' }), [
    'graph',
    'query',
    '--budget',
    '600',
    '--',
    'where is auth',
  ]);
  assert.deepEqual(buildToolArgs(tool, { query: 'where is auth', budget: ' ' }), [
    'graph',
    'query',
    '--',
    'where is auth',
  ]);
});

test('graph affected includes depth only when set', () => {
  const tool = getTool('graph-affected');
  assert.ok(tool);
  assert.deepEqual(buildToolArgs(tool, { symbol: 'Handler', depth: '2' }), [
    'graph',
    'affected',
    '--depth',
    '2',
    '--',
    'Handler',
  ]);
  assert.deepEqual(buildToolArgs(tool, { symbol: 'Handler' }), ['graph', 'affected', '--', 'Handler']);
});

test('graph explain, path, and export build correct arguments', () => {
  const explain = getTool('graph-explain');
  const pathTool = getTool('graph-path');
  const exportTool = getTool('graph-export');
  assert.ok(explain && pathTool && exportTool);
  assert.deepEqual(buildToolArgs(explain, { symbol: 'Handler' }), ['graph', 'explain', '--', 'Handler']);
  assert.deepEqual(buildToolArgs(pathTool, { from: 'main', to: 'Handler' }), [
    'graph',
    'path',
    '--',
    'main',
    'Handler',
  ]);
  assert.deepEqual(buildToolArgs(exportTool, { format: 'svg', out: 'graphify-out/a.svg' }), [
    'graph',
    'export',
    'svg',
    '--out',
    'graphify-out/a.svg',
  ]);
  assert.deepEqual(buildToolArgs(exportTool, { format: 'json' }), ['graph', 'export', 'json']);
});

test('positional values that look like flags stay behind a -- separator', () => {
  const explain = getTool('graph-explain');
  const pathTool = getTool('graph-path');
  const query = getTool('graph-query');
  const affected = getTool('graph-affected');
  assert.ok(explain && pathTool && query && affected);
  for (const tool of [explain, pathTool, query, affected]) {
    const values: Record<string, string> = {
      symbol: '--graph=/etc/passwd',
      from: '--undirected',
      to: '--graph=/etc/passwd',
      query: '--seed=anything',
      budget: '10',
      depth: '1',
    };
    const args = buildToolArgs(tool, values);
    const sep = args.indexOf('--');
    assert.notEqual(sep, -1, `${tool.id} has no -- separator`);
    assert.equal(args[sep + 1]?.startsWith('--'), true, `${tool.id} positional is not after --`);
    // Only the documented --budget and --depth options appear before the separator.
    const before = args.slice(0, sep);
    for (let i = 0; i < before.length; i++) {
      const arg = before[i] as string;
      if (arg.startsWith('--')) {
        assert.ok(['--budget', '--depth'].includes(arg), `unexpected option ${arg}`);
        i += 1;
      }
    }
  }
});

test('picker values are checked against their option lists', () => {
  const exportTool = getTool('graph-export');
  const init = getTool('init');
  const connect = getTool('connect');
  const trigger = getTool('auto-trigger');
  const remember = getTool('remember');
  const query = getTool('graph-query');
  const affected = getTool('graph-affected');
  const limit = getTool('graph-god-nodes');
  assert.ok(exportTool && init && connect && trigger && remember && query && affected && limit);
  assert.throws(() => buildToolArgs(exportTool, { format: 'svg; rm -rf /' }), ToolInputError);
  assert.throws(() => buildToolArgs(exportTool, { format: '--out=/tmp/x' }), ToolInputError);
  assert.throws(() => buildToolArgs(init, { harness: 'auto --bad' }), ToolInputError);
  assert.throws(() => buildToolArgs(connect, { harness: '../../etc' }), ToolInputError);
  assert.throws(() => buildToolArgs(trigger, { trigger: 'manual --json' }), ToolInputError);
  assert.throws(() => buildToolArgs(remember, { text: 'x', stage: '99-bogus' }), ToolInputError);
  assert.throws(() => buildToolArgs(remember, { text: 'x', stage: '05-reflection', pin: 'maybe' }), ToolInputError);
  assert.throws(() => buildToolArgs(query, { query: 'x', budget: '10 --dfs' }), ToolInputError);
  assert.throws(() => buildToolArgs(query, { query: 'x', budget: '-1' }), ToolInputError);
  assert.throws(() => buildToolArgs(query, { query: 'x', budget: '0' }), ToolInputError);
  assert.throws(() => buildToolArgs(affected, { symbol: 'x', depth: '2; echo' }), ToolInputError);
  assert.throws(() => buildToolArgs(limit, { limit: '999999999999' }), ToolInputError);
  // Valid optional fields default cleanly.
  assert.deepEqual(buildToolArgs(trigger, {}), ['auto', 'run', '--trigger', 'manual', '--json']);
  assert.deepEqual(buildToolArgs(limit, { limit: ' 15 ' }), ['graph', 'god-nodes', '--limit', '15']);
});

test('init and connect use the selected harness', () => {
  const init = getTool('init');
  const connect = getTool('connect');
  assert.ok(init && connect);
  assert.deepEqual(buildToolArgs(init, {}), ['init', '--harness', 'auto']);
  assert.deepEqual(buildToolArgs(init, { harness: 'cursor' }), ['init', '--harness', 'cursor']);
  assert.deepEqual(buildToolArgs(connect, { harness: 'claude' }), ['connect', 'claude']);
  assert.deepEqual(buildToolArgs(connect, { harness: 'vscode' }), ['connect', 'vscode']);
  assert.deepEqual(buildToolArgs(connect, {}), ['connect', 'auto']);
});

test('no-input tools build their documented commands', () => {
  const expected: Record<string, string[]> = {
    session: ['session'],
    recall: ['recall'],
    guide: ['guide'],
    clean: ['clean'],
    status: ['status'],
    doctor: ['doctor'],
    detect: ['detect'],
    'graph-update': ['graph', 'update', '.'],
    'graph-status': ['graph', 'status'],
    'graph-tree': ['graph', 'tree'],
    'graph-cluster-only': ['graph', 'cluster-only', '.'],
    'graph-label': ['graph', 'label', '.'],
    'graph-benchmark': ['graph', 'benchmark', '--json'],
    'auto-status': ['auto', 'status', '--json'],
    'auto-run-dry': ['auto', 'run', '--dry-run', '--json'],
    'auto-enable': ['auto', 'enable'],
    'auto-disable': ['auto', 'disable'],
    'hook-install': ['hook', 'install'],
    'hook-uninstall': ['hook', 'uninstall'],
    version: ['version'],
    'mcp-info': ['mcp', '--help'],
  };
  for (const [id, args] of Object.entries(expected)) {
    const tool = getTool(id);
    assert.ok(tool, `missing tool ${id}`);
    assert.deepEqual(tool.build({}), args, `wrong args for ${id}`);
  }
});

test('destructive and setup tools have confirmation text', () => {
  for (const id of ['guide', 'clean', 'init', 'connect', 'hook-install']) {
    assert.ok(getTool(id)?.confirm, `${id} should ask for confirmation`);
  }
});

test('all command palette tools map to existing definitions', async () => {
  const { readFile } = await import('node:fs/promises');
  const path = await import('node:path');
  const source = await readFile(path.join(process.cwd(), 'src', 'vscode', 'commands.ts'), 'utf8');
  const matches = [...source.matchAll(/'icm\.[A-Za-z]+': '([a-z-]+)'/g)];
  assert.ok(matches.length > 15);
  for (const match of matches) {
    assert.ok(getTool(match[1] ?? ''), `command maps to unknown tool ${match[1]}`);
  }
});
