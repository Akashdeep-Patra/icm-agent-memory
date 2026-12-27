import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { commandTrustIssue, entryTrust, mcpArgsIssue } from '../src/core/mcpTrust';

test('MCP command trust rejects shells, interpreters, and other executables', () => {
  for (const command of ['sh', 'bash', 'node', 'python3', '/bin/sh', process.execPath]) {
    const issue = commandTrustIssue(command, 'icm', true);
    assert.ok(issue, `expected ${command} to be rejected`);
    assert.match(issue ?? '', /non-ICM command|different or stale CLI/);
    const trust = entryTrust({
      command,
      args: ['mcp', '--root', '/repo'],
      root: '/repo',
      configCommand: 'icm',
      cliFound: true,
    });
    assert.equal(trust.ok, false);
  }
});

test('MCP command trust accepts bare icm only when it is the selected PATH CLI', () => {
  assert.equal(commandTrustIssue('icm', 'icm', true), undefined);
  assert.equal(commandTrustIssue('icm.exe', 'icm.exe', true), undefined);
  assert.match(commandTrustIssue('icm', 'icm', false) ?? '', /not found/);
  assert.match(commandTrustIssue('icm', '/opt/icm/bin/icm', true) ?? '', /stale CLI/);
  assert.match(commandTrustIssue('icm', null, true) ?? '', /not found/);
});

test('MCP command trust accepts the selected absolute CLI only', () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-trust-'));
  try {
    const selectedDir = path.join(root, 'selected');
    const staleDir = path.join(root, 'stale');
    fs.mkdirSync(selectedDir);
    fs.mkdirSync(staleDir);
    const managed = path.join(selectedDir, 'icm');
    const stale = path.join(staleDir, 'icm');
    fs.writeFileSync(managed, '');
    fs.writeFileSync(stale, '');
    assert.equal(commandTrustIssue(managed, managed, true), undefined);
    assert.match(commandTrustIssue(stale, managed, true) ?? '', /different or stale CLI/);
    assert.match(commandTrustIssue(managed, 'icm', true) ?? '', /different or stale CLI/);
    // A path with the icm basename that does not exist is reported as missing.
    const missing = path.join(root, 'missing', 'icm');
    assert.match(commandTrustIssue(missing, missing, true) ?? '', /Command path is missing/);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('MCP args must start with mcp and pin exactly this workspace root', () => {
  assert.equal(mcpArgsIssue(['mcp', '--root', '/repo'], '/repo'), undefined);
  assert.equal(mcpArgsIssue(['mcp', '--root=/repo'], '/repo'), undefined);
  assert.match(mcpArgsIssue(['serve', '--root', '/repo'], '/repo') ?? '', /must start with "mcp"/);
  assert.match(mcpArgsIssue(['mcp'], '/repo') ?? '', /not pinned/);
  assert.match(mcpArgsIssue(['mcp', '--root', '/other'], '/repo') ?? '', /does not match this workspace/);
  assert.match(mcpArgsIssue(['mcp', '--root', '/repo', '--root', '/other'], '/repo') ?? '', /does not match/);
});
