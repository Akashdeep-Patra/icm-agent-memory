import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  MCP_SERVER_KEY,
  parseMcpConfig,
  connectMcpConfig,
  disconnectMcpConfig,
  getMcpTarget,
  isMcpConnected,
  mcpServerCommand,
  currentMcpTarget,
} from '../src/core/mcp';
import {
  MCP_CLIENT_VERSION,
  MCP_MAX_BUFFER_CHARS,
  callMcpTool,
  probeMcpServer,
} from '../src/core/mcpClient';

function target(id: string) {
  const found = getMcpTarget(id);
  assert.ok(found, `missing MCP target ${id}`);
  return found;
}

test('connect writes the right config shape for each client', () => {
  const vscode = target('vscode');
  const res = connectMcpConfig(vscode, undefined, '/abs/icm', '/repo');
  assert.equal(res.ok, true);
  assert.equal(res.changed, true);
  const parsed = JSON.parse(res.content ?? '{}') as { servers?: Record<string, Record<string, unknown>> };
  assert.deepEqual(parsed.servers?.[MCP_SERVER_KEY], {
    type: 'stdio',
    command: '/abs/icm',
    args: ['mcp', '--root', '/repo'],
  });
  assert.equal(isMcpConnected(vscode, res.content), true);

  for (const id of ['cursor', 'claude', 'gemini']) {
    const def = target(id);
    const out = connectMcpConfig(def, undefined, 'icm', '/repo');
    assert.equal(out.ok, true, id);
    const data = JSON.parse(out.content ?? '{}') as Record<string, Record<string, Record<string, unknown>>>;
    assert.equal(data[def.key]?.[MCP_SERVER_KEY]?.command, 'icm', id);
    assert.deepEqual(data[def.key]?.[MCP_SERVER_KEY]?.args, ['mcp', '--root', '/repo'], id);
    if (id === 'claude') assert.equal(data[def.key]?.[MCP_SERVER_KEY]?.type, 'stdio');
    if (id === 'cursor' || id === 'gemini') assert.equal(data[def.key]?.[MCP_SERVER_KEY]?.type, undefined);
  }
});

test('connect preserves other servers, settings, comments, and is idempotent', () => {
  const def = target('vscode');
  const existing = `{
  // Team MCP settings
  "servers": {
    "other": { "type": "http", "url": "http://localhost:9000" },
  },
  "inputs": [],
}
`;
  const first = connectMcpConfig(def, existing, 'icm', '/repo');
  assert.equal(first.ok, true);
  assert.equal(first.changed, true);
  const data = parseMcpConfig(first.content).data as {
    servers: Record<string, unknown>;
    inputs: unknown[];
  };
  assert.deepEqual(data.servers.other, { type: 'http', url: 'http://localhost:9000' });
  assert.deepEqual(data.servers[MCP_SERVER_KEY], { type: 'stdio', command: 'icm', args: ['mcp', '--root', '/repo'] });
  assert.deepEqual(data.inputs, []);
  assert.match(first.content ?? '', /\/\/ Team MCP settings/);

  const second = connectMcpConfig(def, first.content, 'icm', '/repo');
  assert.equal(second.ok, true);
  assert.equal(second.changed, false);
  assert.equal(second.content, first.content);

  const moved = connectMcpConfig(def, first.content, '/opt/icm/bin/icm', '/repo');
  assert.equal(moved.ok, true);
  assert.equal(moved.changed, true);
  assert.match(moved.content ?? '', /\/opt\/icm\/bin\/icm/);
});

test('connect and disconnect refuse broken config files without losing them', () => {
  const def = target('claude');
  const broken = '{ "mcpServers": { "x": }';
  const connect = connectMcpConfig(def, broken, 'icm', '/repo');
  assert.equal(connect.ok, false);
  assert.equal(connect.changed, false);
  assert.equal(connect.content, undefined);
  assert.match(connect.error ?? '', /not valid JSON/);

  const wrongShape = '{ "mcpServers": [] }';
  const wrong = connectMcpConfig(def, wrongShape, 'icm', '/repo');
  assert.equal(wrong.ok, false);
  assert.match(wrong.error ?? '', /must be a JSON object/);

  const rootArray = '[]';
  const arrayResult = connectMcpConfig(def, rootArray, 'icm', '/repo');
  assert.equal(arrayResult.ok, false);
  assert.match(arrayResult.error ?? '', /must be a JSON object/);

  const removeBroken = disconnectMcpConfig(def, broken);
  assert.equal(removeBroken.ok, false);
  assert.equal(removeBroken.changed, false);
});

test('disconnect removes only the icm entry', () => {
  const def = target('cursor');
  const existing = JSON.stringify(
    {
      mcpServers: {
        other: { command: 'node', args: ['server.js'] },
        icm: { command: 'icm', args: ['mcp'] },
      },
    },
    null,
    2,
  );
  assert.equal(isMcpConnected(def, existing), true);
  const removed = disconnectMcpConfig(def, existing);
  assert.equal(removed.ok, true);
  assert.equal(removed.changed, true);
  const data = JSON.parse(removed.content ?? '{}') as { mcpServers: Record<string, unknown> };
  assert.equal('icm' in data.mcpServers, false);
  assert.deepEqual(data.mcpServers.other, { command: 'node', args: ['server.js'] });
  assert.equal(isMcpConnected(def, removed.content), false);

  const again = disconnectMcpConfig(def, removed.content);
  assert.equal(again.ok, true);
  assert.equal(again.changed, false);

  const missing = disconnectMcpConfig(def, undefined);
  assert.equal(missing.ok, true);
  assert.equal(missing.changed, false);
});

test('mcp server command uses PATH name when portable and absolute path otherwise', () => {
  assert.equal(mcpServerCommand({ found: true, path: '/usr/local/bin/icm', source: 'path' }), 'icm');
  assert.equal(mcpServerCommand({ found: true, path: 'C:\\tools\\icm.exe', source: 'path' }), 'icm.exe');
  assert.equal(mcpServerCommand({ found: true, path: '/home/u/.local/bin/icm', source: 'common' }), 'icm');
  assert.equal(
    mcpServerCommand({ found: true, path: '/managed/bin/icm', source: 'managed' }),
    '/managed/bin/icm',
  );
  assert.equal(
    mcpServerCommand({ found: true, path: '/ext/bin/linux-x64/icm', source: 'bundled' }),
    '/ext/bin/linux-x64/icm',
  );
  assert.equal(mcpServerCommand({ found: true, path: '/custom/icm', source: 'config' }), '/custom/icm');
  assert.equal(mcpServerCommand({ found: false }), null);
  assert.equal(currentMcpTarget('Cursor'), 'cursor');
  assert.equal(currentMcpTarget('Visual Studio Code'), 'vscode');
});

function makeFakeServer(mode: string): { dir: string; command: string; args: string[] } {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-mcp-fake-'));
  const script = path.join(dir, 'server.cjs');
  fs.writeFileSync(
    script,
    `const readline = require('node:readline');
const mode = process.argv[2] || 'ok';
if (mode === 'exit') {
  process.stderr.write('fake server failed to start\\n');
  process.exit(3);
}
if (mode === 'garbage') process.stdout.write('not json at all\\n');
if (mode === 'huge') process.stdout.write('x'.repeat(5 * 1024 * 1024) + '\\n');
const rl = readline.createInterface({ input: process.stdin });
rl.on('line', (line) => {
  if (!line.trim()) return;
  let req;
  try { req = JSON.parse(line); } catch { return; }
  if (req.id === undefined) return;
  const send = (obj) => process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id: req.id, ...obj }) + '\\n');
  if (mode === 'timeout') return;
  if (mode === 'rpcerror') { send({ error: { code: -32601, message: 'method not found' } }); return; }
  if (req.method === 'initialize') {
    send({ result: { protocolVersion: req.params.protocolVersion, capabilities: { tools: {} }, serverInfo: { name: 'fake', version: '9.9.9' } } });
    return;
  }
  if (req.method === 'tools/list') {
    send({ result: { tools: [
      { name: 'recall_lessons', description: 'read', inputSchema: { type: 'object' } },
      { name: 'remember_lesson', description: 'write', inputSchema: { type: 'object' } },
      { name: 'graph_query', description: 'query', inputSchema: { type: 'object' } },
    ] } });
    return;
  }
  if (req.method === 'tools/call') {
    const name = req.params && req.params.name;
    const args = (req.params && req.params.arguments) || {};
    if (name === 'recall_lessons') {
      if (mode === 'recallfail') send({ result: { isError: true, content: [{ type: 'text', text: 'no lessons' }] } });
      else send({ result: { isError: false, content: [{ type: 'text', text: '- lesson one\\n- lesson two' }] } });
      return;
    }
    if (name === 'remember_lesson') {
      if (!args.text || !String(args.text).trim()) send({ result: { isError: true, content: [{ type: 'text', text: 'error: text is required' }] } });
      else send({ result: { isError: false, content: [{ type: 'text', text: 'Saved lesson to LESSONS.md' }] } });
      return;
    }
    send({ result: { isError: true, content: [{ type: 'text', text: 'unknown tool: ' + name }] } });
    return;
  }
  send({ error: { code: -32601, message: 'method not found: ' + req.method } });
});
`,
    'utf8',
  );
  return { dir, command: process.execPath, args: [script, mode] };
}

test('probeMcpServer performs initialize, tools/list, and recall_lessons', async () => {
  const server = makeFakeServer('ok');
  try {
    const probe = await probeMcpServer({ command: server.command, args: server.args, timeoutMs: 3000 });
    assert.equal(probe.ok, true, probe.error);
    assert.equal(probe.protocolVersion, '2025-06-18');
    assert.equal(probe.serverName, 'fake');
    assert.equal(probe.serverVersion, '9.9.9');
    assert.deepEqual(
      probe.tools.map((t) => t.name),
      ['recall_lessons', 'remember_lesson', 'graph_query'],
    );
    assert.equal(probe.recallOk, true);
    assert.equal(probe.recallChars, '- lesson one\n- lesson two'.length);
  } finally {
    fs.rmSync(server.dir, { recursive: true, force: true });
  }
});

test('probeMcpServer reports a failing recall_lessons tool', async () => {
  const server = makeFakeServer('recallfail');
  try {
    const probe = await probeMcpServer({ command: server.command, args: server.args, timeoutMs: 3000 });
    assert.equal(probe.ok, true);
    assert.equal(probe.recallOk, false);
    assert.match(probe.recallError ?? '', /no lessons/);
  } finally {
    fs.rmSync(server.dir, { recursive: true, force: true });
  }
});

test('callMcpTool returns tool text and error results', async () => {
  const server = makeFakeServer('ok');
  try {
    const saved = await callMcpTool({
      command: server.command,
      args: server.args,
      name: 'remember_lesson',
      arguments: { text: 'Run migrations', stage: '04-testing' },
      timeoutMs: 3000,
    });
    assert.equal(saved.ok, true);
    assert.equal(saved.isError, false);
    assert.match(saved.text, /Saved lesson/);

    const rejected = await callMcpTool({
      command: server.command,
      args: server.args,
      name: 'remember_lesson',
      arguments: { text: '   ' },
      timeoutMs: 3000,
    });
    assert.equal(rejected.ok, false);
    assert.equal(rejected.isError, true);
    assert.match(rejected.text, /text is required/);
  } finally {
    fs.rmSync(server.dir, { recursive: true, force: true });
  }
});

test('probeMcpServer tolerates malformed output lines', async () => {
  const server = makeFakeServer('garbage');
  try {
    const probe = await probeMcpServer({ command: server.command, args: server.args, timeoutMs: 3000 });
    assert.equal(probe.ok, true, probe.error);
    assert.equal(probe.tools.length, 3);
  } finally {
    fs.rmSync(server.dir, { recursive: true, force: true });
  }
});

test('probeMcpServer reports JSON-RPC errors, early exit, timeouts, and missing commands', async () => {
  const rpc = makeFakeServer('rpcerror');
  const exits = makeFakeServer('exit');
  const slow = makeFakeServer('timeout');
  try {
    const rpcProbe = await probeMcpServer({ command: rpc.command, args: rpc.args, timeoutMs: 3000 });
    assert.equal(rpcProbe.ok, false);
    assert.match(rpcProbe.error ?? '', /method not found/);

    const exitProbe = await probeMcpServer({ command: exits.command, args: exits.args, timeoutMs: 3000 });
    assert.equal(exitProbe.ok, false);
    assert.ok((exitProbe.error ?? '').length > 0);

    const slowProbe = await probeMcpServer({ command: slow.command, args: slow.args, timeoutMs: 200 });
    assert.equal(slowProbe.ok, false);
    assert.match(slowProbe.error ?? '', /timed out/);

    const missing = await probeMcpServer({
      command: path.join(rpc.dir, 'does-not-exist'),
      args: [],
      timeoutMs: 1000,
    });
    assert.equal(missing.ok, false);
    assert.ok((missing.error ?? '').length > 0);
  } finally {
    fs.rmSync(rpc.dir, { recursive: true, force: true });
    fs.rmSync(exits.dir, { recursive: true, force: true });
    fs.rmSync(slow.dir, { recursive: true, force: true });
  }
});

test('MCP client version matches the extension package version', async () => {
  const { readFile } = await import('node:fs/promises');
  const pkg = JSON.parse(await readFile(path.join(process.cwd(), 'package.json'), 'utf8')) as { version: string };
  assert.equal(MCP_CLIENT_VERSION, pkg.version);
});

test('probeMcpServer caps server output without a newline', async () => {
  assert.equal(MCP_MAX_BUFFER_CHARS, 4 * 1024 * 1024);
  const server = makeFakeServer('huge');
  try {
    const probe = await probeMcpServer({ command: server.command, args: server.args, timeoutMs: 3000 });
    assert.equal(probe.ok, false);
    assert.match(probe.error ?? '', /exceeded/);
  } finally {
    fs.rmSync(server.dir, { recursive: true, force: true });
  }
});
