import fs from 'node:fs';
import nodePath from 'node:path';

export interface EntryTrustInput {
  command: string;
  args: string[];
  root: string;
  configCommand: string | null;
  cliFound: boolean;
}

export interface EntryTrustResult {
  ok: boolean;
  issue?: string;
  fix?: string;
}

function isAbsoluteCommand(command: string): boolean {
  return nodePath.isAbsolute(command) || /^[A-Za-z]:[\\/]/.test(command);
}

function normalizeExe(file: string): string {
  const resolved = nodePath.resolve(file);
  return process.platform === 'win32' ? resolved.toLowerCase() : resolved;
}

/**
 * Check that an MCP entry runs the selected icm CLI. Any shell, interpreter,
 * or unrelated executable is rejected, even when that file exists.
 */
export function commandTrustIssue(
  command: string,
  configCommand: string | null,
  cliFound: boolean,
): string | undefined {
  const cmd = command.trim();
  if (!cmd) return 'Entry has no command.';
  const lower = cmd.toLowerCase();
  if (lower === 'icm' || lower === 'icm.exe') {
    if (!cliFound || !configCommand) return 'icm CLI was not found.';
    const expected = configCommand.trim().toLowerCase();
    if (expected !== 'icm' && expected !== 'icm.exe') {
      return `Entry points to a different or stale CLI: ${cmd}`;
    }
    return undefined;
  }
  if (isAbsoluteCommand(cmd)) {
    const base = nodePath.basename(cmd).toLowerCase();
    if (base !== 'icm' && base !== 'icm.exe') {
      return `Entry runs a non-ICM command: ${cmd}`;
    }
    let exists = false;
    try {
      exists = fs.statSync(cmd).isFile();
    } catch {
      exists = false;
    }
    if (!exists) return `Command path is missing: ${cmd}`;
    if (!configCommand) return 'icm CLI was not found.';
    if (isAbsoluteCommand(configCommand) && normalizeExe(cmd) === normalizeExe(configCommand)) {
      return undefined;
    }
    return `Entry points to a different or stale CLI: ${cmd}`;
  }
  return `Entry runs a non-ICM command: ${cmd}`;
}

/** Check that MCP args run the server and pin exactly this workspace root. */
export function mcpArgsIssue(args: string[], root: string): string | undefined {
  if (args[0] !== 'mcp') {
    return 'Entry does not run the icm MCP server (args must start with "mcp").';
  }
  let rootCount = 0;
  let matches = false;
  const expected = nodePath.resolve(root);
  for (let i = 1; i < args.length; i++) {
    const arg = args[i] ?? '';
    if (arg === '--root') {
      rootCount++;
      const value = args[i + 1];
      if (value === undefined) return 'Workspace root is not pinned with --root.';
      if (nodePath.resolve(value) === expected) matches = true;
      i++;
    } else if (arg.startsWith('--root=')) {
      rootCount++;
      if (nodePath.resolve(arg.slice('--root='.length)) === expected) matches = true;
    }
  }
  if (rootCount === 0) return 'Workspace root is not pinned with --root.';
  if (!matches || rootCount > 1) return 'Entry --root does not match this workspace.';
  return undefined;
}

/** Combined command and args trust check used before spawning an MCP server. */
export function entryTrust(input: EntryTrustInput): EntryTrustResult {
  const commandIssue = commandTrustIssue(input.command, input.configCommand, input.cliFound);
  if (commandIssue) {
    return { ok: false, issue: commandIssue, fix: 'Repair rewrites the entry to the current icm CLI.' };
  }
  const argsIssue = mcpArgsIssue(input.args, input.root);
  if (argsIssue) {
    return { ok: false, issue: argsIssue, fix: 'Repair rewrites the entry with --root <workspace>.' };
  }
  return { ok: true };
}
