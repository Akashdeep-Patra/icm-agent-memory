import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  codexConfigSnippet,
  connectMcpConfig,
  disconnectMcpConfig,
  getMcpTarget,
  mcpServerArgs,
  parseCodexConfig,
  parseMcpConfig,
  readMcpEntry,
} from '../src/core/mcp';
import { buildConnectPlan, filesToProtocol, planToProtocol } from '../src/core/connectPlan';
import { computeConnectionStates, entrySignature, relativeTime } from '../src/core/connectionState';
import { acquireFileLock, contentHash, withFileLock, writeFileChecked } from '../src/core/fileLock';
import { readSharedRuleStatuses, ruleTemplate } from '../src/core/rules';
import { evaluateProbe } from '../src/core/verify';
import { SHARED_RULES, getAgent } from '../src/shared/agents';

function tempDir(prefix = 'icm-conn-'): string {
  return fs.mkdtempSync(path.join(os.tmpdir(), prefix));
}

function write(root: string, rel: string, content: string): void {
  const file = path.join(root, rel);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, content);
}

function seedRules(root: string): void {
  for (const rel of SHARED_RULES) {
    const template = ruleTemplate(rel);
    if (template !== undefined) write(root, rel, template);
  }
}

function target(id: string) {
  const def = getMcpTarget(id);
  assert.ok(def);
  return def;
}

test('format-preserving JSONC keeps comments, key order, and unrelated settings', () => {
  const def = target('vscode');
  const existing = `{
  // Team settings stay here
  "servers": {
    /* keep this inline comment */
    "other": { "type": "http", "url": "http://localhost:9000" }
  },
  "inputs": [], // trailing note
}
`;
  const added = connectMcpConfig(def, existing, 'icm', '/work/repo');
  assert.equal(added.ok, true, added.error);
  assert.equal(added.changed, true);
  assert.match(added.content ?? '', /\/\/ Team settings stay here/);
  assert.match(added.content ?? '', /\/\* keep this inline comment \*\//);
  assert.match(added.content ?? '', /\/\/ trailing note/);
  const parsed = parseMcpConfig(added.content).data as {
    servers: Record<string, unknown>;
    inputs: unknown[];
  };
  assert.deepEqual(parsed.servers.icm, { type: 'stdio', command: 'icm', args: ['mcp', '--root', '/work/repo'] });
  assert.deepEqual(parsed.servers.other, { type: 'http', url: 'http://localhost:9000' });
  assert.deepEqual(parsed.inputs, []);
  assert.ok((added.content ?? '').indexOf('"other"') < (added.content ?? '').indexOf('"icm"'));

  const moved = connectMcpConfig(def, added.content, '/opt/icm/bin/icm', '/other/root');
  assert.equal(moved.ok, true, moved.error);
  assert.match(moved.content ?? '', /\/\/ Team settings stay here/);
  const movedData = parseMcpConfig(moved.content).data as { servers: Record<string, Record<string, unknown>> };
  assert.deepEqual(movedData.servers.icm?.args, ['mcp', '--root', '/other/root']);
  assert.deepEqual(movedData.servers.other, { type: 'http', url: 'http://localhost:9000' });

  const removed = disconnectMcpConfig(def, moved.content);
  assert.equal(removed.ok, true, removed.error);
  assert.equal(removed.changed, true);
  assert.match(removed.content ?? '', /\/\/ Team settings stay here/);
  const removedData = parseMcpConfig(removed.content).data as { servers: Record<string, unknown> };
  assert.equal('icm' in removedData.servers, false);
  assert.deepEqual(removedData.servers.other, { type: 'http', url: 'http://localhost:9000' });
});

test('JSONC edits add the server map when missing and keep no-trailing-comma files valid', () => {
  const def = target('cursor');
  const existing = `{
  "unrelated": { "b": 2, "a": 1 }
}`;
  const added = connectMcpConfig(def, existing, 'icm', '/repo');
  assert.equal(added.ok, true, added.error);
  assert.match(added.content ?? '', /"unrelated": \{ "b": 2, "a": 1 \}/);
  const parsed = parseMcpConfig(added.content).data as { mcpServers?: Record<string, unknown> };
  assert.ok(parsed.mcpServers?.icm);
});

test('readMcpEntry reads the real command and args, and rejects bad shapes', () => {
  const def = target('claude');
  const good = '{"mcpServers":{"icm":{"type":"stdio","command":"/bin/icm","args":["mcp","--root","/repo"]}}}';
  const read = readMcpEntry(def, good);
  assert.equal(read.ok, true);
  assert.deepEqual(read.entry, { type: 'stdio', command: '/bin/icm', args: ['mcp', '--root', '/repo'] });
  assert.equal(readMcpEntry(def, '{"mcpServers":{}}').missing, true);
  assert.match(readMcpEntry(def, '{"mcpServers":{"icm":{"command":""}}}').error ?? '', /no command/);
  assert.match(readMcpEntry(def, '{"mcpServers":{"icm":{"command":"icm","args":"mcp"}}}').error ?? '', /array/);
  assert.deepEqual(mcpServerArgs('/repo'), ['mcp', '--root', '/repo']);
});

test('Codex snippet parses back with pinned workspace root and never needs a global write', () => {
  const snippet = codexConfigSnippet('/bin/icm', '/work/repo');
  assert.match(snippet, /\[mcp_servers\.icm\]/);
  const parsed = parseCodexConfig(snippet);
  assert.equal(parsed.ok, true);
  assert.deepEqual(parsed.entry, { command: '/bin/icm', args: ['mcp', '--root', '/work/repo'] });
  const withComment = parseCodexConfig('# note\n[mcp_servers.icm]\ncommand = "icm"\nargs = ["mcp", "--root", "/repo"]\n[other]\ncommand = "x"\n');
  assert.equal(withComment.ok, true);
  assert.deepEqual(withComment.entry?.args, ['mcp', '--root', '/repo']);
});

test('connection states separate Configured, Verified, Available, Needs attention, Removed, and Not present', () => {
  const root = tempDir();
  const home = tempDir('icm-home-');
  try {
    seedRules(root);
    const cursor = target('cursor');
    const cursorConfig = path.join(root, '.cursor', 'mcp.json');
    const entry = { command: 'icm', args: ['mcp', '--root', root] };
    write(root, '.cursor/mcp.json', JSON.stringify({ mcpServers: { icm: entry } }, null, 2));
    const signature = entrySignature('icm', entry.args, root, '1.5.2');
    const now = new Date('2026-12-27T12:05:00Z');
    const base = {
      root,
      home,
      env: {},
      extensionIds: [],
      configCommand: 'icm',
      providerCommand: null,
      cliFound: true,
      cliVersion: '1.5.2',
      providerSupported: false,
      providerRegistered: false,
      currentTarget: 'vscode' as const,
      now,
    };
    const configured = computeConnectionStates(base);
    const cursorConfigured = configured.agents.find((a) => a.id === 'cursor');
    assert.equal(cursorConfigured?.state, 'configured');
    assert.equal(cursorConfigured?.stateLabel, 'Configured — not tested');
    assert.equal(configured.summary.configured, 1);
    assert.equal(configured.summary.verified, 0);

    const verified = computeConnectionStates({
      ...base,
      lastTests: {
        [`${root}|cursor`]: {
          signature,
          test: { ok: true, at: '2026-12-27T12:03:00Z', ms: 42, serverVersion: '1.5.2' },
        },
      },
    });
    const cursorVerified = verified.agents.find((a) => a.id === 'cursor');
    assert.equal(cursorVerified?.state, 'verified');
    assert.equal(cursorVerified?.stateLabel, 'Verified 2 minutes ago');
    assert.equal(verified.summary.verified, 1);
    assert.equal(relativeTime('2026-12-27T12:03:00Z', now), '2 minutes ago');

    const stale = computeConnectionStates({ ...base, configCommand: '/new/bin/icm' });
    const cursorStale = stale.agents.find((a) => a.id === 'cursor');
    assert.equal(cursorStale?.state, 'needs-attention');
    assert.match(cursorStale?.issue ?? '', /different or stale CLI/);
    assert.match(cursorStale?.fix ?? '', /Repair/);

    // Missing --root needs repair.
    write(root, '.cursor/mcp.json', JSON.stringify({ mcpServers: { icm: { command: 'icm', args: ['mcp'] } } }));
    const unpinned = computeConnectionStates(base).agents.find((a) => a.id === 'cursor');
    assert.equal(unpinned?.state, 'needs-attention');
    assert.match(unpinned?.issue ?? '', /not pinned/);

    // A shell or unrelated executable in the config needs attention and is never tested.
    write(root, '.cursor/mcp.json', JSON.stringify({ mcpServers: { icm: { command: process.execPath, args: ['mcp', '--root', root] } } }));
    const nonIcm = computeConnectionStates(base).agents.find((a) => a.id === 'cursor');
    assert.equal(nonIcm?.state, 'needs-attention');
    assert.match(nonIcm?.issue ?? '', /non-ICM command/);
    assert.match(nonIcm?.fix ?? '', /Repair/);

    // Missing "mcp" args also needs attention.
    write(root, '.cursor/mcp.json', JSON.stringify({ mcpServers: { icm: { command: 'icm', args: ['serve', '--root', root] } } }));
    const badArgs = computeConnectionStates(base).agents.find((a) => a.id === 'cursor');
    assert.equal(badArgs?.state, 'needs-attention');
    assert.match(badArgs?.issue ?? '', /must start with "mcp"/);

    // Missing rule file needs attention.
    write(root, '.cursor/mcp.json', JSON.stringify({ mcpServers: { icm: entry } }));
    fs.rmSync(path.join(root, '.cursor/rules/icm-agent-memory.mdc'));
    const missingRule = computeConnectionStates(base).agents.find((a) => a.id === 'cursor');
    assert.equal(missingRule?.state, 'needs-attention');
    assert.match(missingRule?.issue ?? '', /Missing rule file/);

    // Evidence without config is Available, not Configured or Verified.
    const available = computeConnectionStates({ ...base, env: { CLAUDECODE: '1' } });
    const claudeAvailable = available.agents.find((a) => a.id === 'claude');
    assert.equal(claudeAvailable?.state, 'available');
    assert.deepEqual(claudeAvailable?.evidence, ['CLAUDECODE is set']);

    // No evidence and no config is Not present.
    const absent = computeConnectionStates(base).agents.find((a) => a.id === 'claude');
    assert.equal(absent?.state, 'not-present');

    // Removed marker shows Removed, not Available.
    const removed = computeConnectionStates({ ...base, env: { CLAUDECODE: '1' }, removedAgents: ['claude'] });
    assert.equal(removed.agents.find((a) => a.id === 'claude')?.state, 'removed');
    assert.match(removed.agents.find((a) => a.id === 'claude')?.stateLabel ?? '', /no ICM entry remains/);

    // VS Code provider is separate from .vscode/mcp.json; both at once is a duplicate.
    seedRules(root);
    const provider = computeConnectionStates({
      ...base,
      providerSupported: true,
      providerRegistered: true,
      providerCommand: '/bin/icm',
    });
    const vscodeProvider = provider.agents.find((a) => a.id === 'vscode');
    assert.equal(vscodeProvider?.state, 'configured');
    assert.equal(vscodeProvider?.providerActive, true);
    assert.match(vscodeProvider?.stateLabel ?? '', /editor provider/);
    assert.equal(provider.summary.configured, 2);

    write(root, '.vscode/mcp.json', JSON.stringify({ servers: { icm: { type: 'stdio', command: 'icm', args: ['mcp', '--root', root] } } }));
    const duplicate = computeConnectionStates({
      ...base,
      providerSupported: true,
      providerRegistered: true,
      providerCommand: '/bin/icm',
    }).agents.find((a) => a.id === 'vscode');
    assert.equal(duplicate?.state, 'needs-attention');
    assert.match(duplicate?.issue ?? '', /registered twice/);

    // Codex is manual TOML with explicit snippet.
    write(home, '.codex/config.toml', codexConfigSnippet('icm', root));
    const codex = computeConnectionStates(base).agents.find((a) => a.id === 'codex');
    assert.equal(codex?.state, 'configured');
    assert.equal(codex?.manual, true);
    write(home, '.codex/config.toml', `[mcp_servers.icm]\ncommand = "icm"\nargs = ["mcp"]\n`);
    const codexStale = computeConnectionStates(base).agents.find((a) => a.id === 'codex');
    assert.equal(codexStale?.state, 'needs-attention');
    assert.match(codexStale?.issue ?? '', /not pinned with --root/);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
    fs.rmSync(home, { recursive: true, force: true });
  }
});

test('rule status reports Created by ICM only for exact template matches', () => {
  const root = tempDir();
  try {
    seedRules(root);
    let statuses = readSharedRuleStatuses(root);
    assert.equal(statuses.every((s) => s.exists && s.createdByIcm && !s.custom), true);
    fs.writeFileSync(path.join(root, 'AGENTS.md'), '# my custom rules\n');
    statuses = readSharedRuleStatuses(root);
    const agents = statuses.find((s) => s.path === 'AGENTS.md');
    assert.equal(agents?.createdByIcm, false);
    assert.equal(agents?.custom, true);
    fs.rmSync(path.join(root, 'GEMINI.md'));
    const gemini = readSharedRuleStatuses(root).find((s) => s.path === 'GEMINI.md');
    assert.equal(gemini?.exists, false);
    assert.equal(gemini?.createdByIcm, false);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('connect plan lists files and diffs, keeps VS Code provider default, and opts in to global paths', () => {
  const root = tempDir();
  const home = tempDir('icm-home-');
  try {
    seedRules(root);
    write(home, '.claude/existing', 'yes');
    const plan = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['claude', 'cursor'],
      includeGlobal: false,
    });
    assert.deepEqual(plan.selectedAgents, ['claude', 'cursor']);
    const paths = plan.files.map((f) => f.displayPath);
    assert.ok(paths.includes('.mcp.json'));
    assert.ok(paths.includes('.cursor/mcp.json'));
    assert.equal(paths.some((p) => p.includes('.claude')), false);
    const claudeFile = plan.files.find((f) => f.displayPath === '.mcp.json');
    assert.match(claudeFile?.diff ?? '', /\+.*"icm"/);
    assert.equal(filesToProtocol(plan.files).some((f) => 'after' in f), false);

    const withGlobal = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['claude'],
      includeGlobal: true,
    });
    const globalFile = withGlobal.files.find((f) => f.global);
    assert.equal(globalFile?.displayPath, '~/.claude/skills/icm-guide/SKILL.md');
    assert.equal(globalFile?.requiresOptIn, true);

    write(home, '.claude/skills/icm-guide/SKILL.md', 'custom skill\n');
    const custom = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['claude'],
      includeGlobal: true,
    });
    assert.equal(custom.files.some((f) => f.global), false);
    assert.match(custom.errors.join(' '), /custom content/);

    // Provider active: selecting VS Code does not write .vscode/mcp.json unless explicitly requested.
    const providerDefault = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['vscode'],
      providerActive: true,
      allowVscodeProject: false,
    });
    assert.equal(providerDefault.files.some((f) => f.displayPath === '.vscode/mcp.json'), false);
    const explicit = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['vscode-project'],
      providerActive: true,
      allowVscodeProject: true,
    });
    assert.equal(explicit.files.some((f) => f.displayPath === '.vscode/mcp.json'), true);
    fs.rmSync(path.join(root, 'AGENTS.md'));
    const explicitWithRules = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['vscode-project'],
      providerActive: true,
      allowVscodeProject: true,
    });
    assert.equal(explicitWithRules.files.some((f) => f.displayPath === 'AGENTS.md'), true);

    // Missing rule files are created only from templates; custom files are untouched.
    write(root, 'CLAUDE.md', '# custom claude rules\n');
    fs.rmSync(path.join(root, '.cursor/rules/icm-agent-memory.mdc'));
    const missingRules = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['claude', 'cursor'],
    });
    const paths2 = missingRules.files.map((f) => f.displayPath);
    assert.equal(paths2.includes('CLAUDE.md'), false);
    assert.equal(paths2.includes('.cursor/rules/icm-agent-memory.mdc'), true);

    // Absolute commands (such as a managed or bundled CLI) warn in the plan preview.
    const homeCommand = path.join(home, '.local', 'bin', 'icm');
    const absolutePlan = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: homeCommand,
      agentIds: ['claude'],
      includeGlobal: false,
    });
    assert.equal(absolutePlan.warnings.length, 1);
    assert.match(absolutePlan.warnings[0] ?? '', /absolute path/);
    assert.ok(absolutePlan.warnings[0]?.includes(homeCommand));
    assert.deepEqual(planToProtocol(absolutePlan).warnings, absolutePlan.warnings);
    const portablePlan = buildConnectPlan({
      root,
      home,
      env: {},
      extensionIds: [],
      command: 'icm',
      agentIds: ['claude'],
      includeGlobal: false,
    });
    assert.deepEqual(portablePlan.warnings, []);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
    fs.rmSync(home, { recursive: true, force: true });
  }
});

test('evaluateProbe verifies handshake, tools, recall, root, version, and latency', () => {
  const good = {
    ok: true,
    protocolVersion: '2025-06-18',
    serverName: 'icm',
    serverVersion: '1.5.2',
    workspaceRoot: '/work/repo',
    tools: [{ name: 'recall_lessons' }, { name: 'remember_lesson' }, { name: 'graph_query' }],
    latencyMs: 50,
    recallOk: true,
  };
  const opts = {
    expectedRoot: '/work/repo',
    expectedTools: ['recall_lessons', 'remember_lesson', 'graph_query'],
    cliVersion: '1.5.2',
    minVersion: '1.3.3',
  };
  assert.deepEqual(evaluateProbe(good, opts), { ok: true });
  assert.match(evaluateProbe({ ...good, tools: good.tools.slice(0, 2) }, opts).error ?? '', /Missing expected tools/);
  assert.match(evaluateProbe({ ...good, recallOk: false }, opts).error ?? '', /recall_lessons failed/);
  assert.match(evaluateProbe({ ...good, workspaceRoot: '/other' }, opts).error ?? '', /Wrong workspace/);
  assert.match(evaluateProbe({ ...good, workspaceRoot: undefined }, opts).error ?? '', /workspace root/);
  assert.match(evaluateProbe({ ...good, serverVersion: '1.4.0' }, opts).error ?? '', /does not match CLI version/);
  assert.match(evaluateProbe({ ...good, serverVersion: '1.2.0' }, { ...opts, cliVersion: undefined }).error ?? '', /older than/);
  assert.match(evaluateProbe({ ...good, latencyMs: 7000 }, opts).error ?? '', /took 7000 ms/);
  assert.match(evaluateProbe({ ...good, ok: false, error: 'spawn failed' }, opts).error ?? '', /spawn failed/);
});

test('file lock includes PID/time/token, blocks concurrent writes, and reclaims stale locks', async () => {
  const dir = tempDir();
  try {
    const file = path.join(dir, 'config.json');
    writeFileChecked(file, 'one\n', undefined);
    const lock = await acquireFileLock(file, { timeoutMs: 100 });
    const raw = fs.readFileSync(lock.path, 'utf8');
    assert.match(raw, /pid=\d+/);
    assert.match(raw, /started=/);
    assert.match(raw, /token=/);
    await assert.rejects(() => withFileLock(file, () => 'x', { timeoutMs: 40, retryMs: 5 }), /locked/);
    lock.release();
    assert.equal(fs.existsSync(lock.path), false);

    // Stale lock with a dead PID is reclaimed.
    fs.writeFileSync(lock.path, 'pid=999999\nstarted=2020-01-01T00:00:00Z\ntoken=old\n');
    const reclaimed = await withFileLock(file, () => 'ok', { timeoutMs: 500 });
    assert.equal(reclaimed, 'ok');
    assert.equal(fs.existsSync(lock.path), false);

    // Conflict check refuses to overwrite a changed file.
    writeFileChecked(file, 'two\n', 'one\n');
    assert.throws(() => writeFileChecked(file, 'three\n', 'one\n'), /changed since it was read/);
    assert.equal(fs.readFileSync(file, 'utf8'), 'two\n');
    assert.equal(contentHash('two\n'), contentHash('two\n'));
    assert.notEqual(contentHash('two\n'), contentHash('three\n'));
  } finally {
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

test('registry shared rules cover every agent and keep external-only evidence', () => {
  assert.ok(getAgent('cursor'));
  assert.deepEqual(getAgent('cursor')?.evidence.repoDirs, []);
  assert.ok(getAgent('claude')?.globalArtifacts?.[0]?.requiresOptIn);
  assert.ok(getAgent('codex')?.evidence.homeDirs.includes('.codex'));
  assert.ok(SHARED_RULES.includes('AGENTS.md'));
});
