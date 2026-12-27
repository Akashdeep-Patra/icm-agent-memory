import fs from 'node:fs';
import nodePath from 'node:path';
import { AGENTS, DEFAULT_MCP_TOOLS, getAgent, MIN_MCP_CLI_VERSION, type AgentDef } from '../shared/agents';
import type {
  ConnectionState,
  McpAgentState,
  McpInfo,
  McpLastTest,
  McpTargetId,
  McpTargetState,
  McpArtifactState,
} from '../shared/protocol';
import { getMcpTarget, parseCodexConfig, readMcpEntry, MCP_TARGETS, type McpTargetDef } from './mcp';
import { expandHomePath } from './paths';
import { globalArtifactState, readRuleStatus } from './rules';
import { compareSemver, isComparableVersion } from './verify';
import { detectAgentEvidence } from './workspace';

export interface StoredTest {
  signature: string;
  test: McpLastTest;
}

export interface ConnectionStateInput {
  root: string | null;
  home: string;
  env?: NodeJS.ProcessEnv;
  extensionIds?: string[];
  configCommand: string | null;
  providerCommand?: string | null;
  cliFound: boolean;
  cliVersion?: string;
  providerSupported: boolean;
  providerRegistered: boolean;
  currentTarget: McpTargetId;
  lastTests?: Record<string, StoredTest>;
  removedAgents?: string[];
  now?: Date;
}

export interface ConnectionStateResult {
  agents: McpAgentState[];
  summary: { configured: number; verified: number; needsAttention: number };
  targets: McpTargetState[];
}

function readOptional(file: string): string | undefined {
  try {
    return fs.readFileSync(file, 'utf8');
  } catch {
    return undefined;
  }
}

export function entrySignature(
  command: string,
  args: string[],
  root: string,
  cliVersion?: string,
): string {
  return `${command}\u0000${args.join('\u0000')}\u0000${root}\u0000${cliVersion ?? ''}`;
}

export function relativeTime(iso: string, now = new Date()): string {
  const seconds = Math.max(0, Math.floor((now.getTime() - Date.parse(iso)) / 1000));
  if (!Number.isFinite(seconds)) return 'just now';
  if (seconds < 60) return `${seconds} second${seconds === 1 ? '' : 's'} ago`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes} minute${minutes === 1 ? '' : 's'} ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} hour${hours === 1 ? '' : 's'} ago`;
  const days = Math.floor(hours / 24);
  return `${days} day${days === 1 ? '' : 's'} ago`;
}

function hasPinnedRoot(args: string[], root: string): boolean {
  if (args[0] !== 'mcp') return false;
  const idx = args.indexOf('--root');
  if (idx < 0 || idx + 1 >= args.length) return false;
  return nodePath.resolve(args[idx + 1] as string) === nodePath.resolve(root);
}

function commandIsValid(command: string, cliFound: boolean): boolean {
  if (command === 'icm' || command === 'icm.exe') return cliFound;
  if (nodePath.isAbsolute(command) || /^[A-Za-z]:[\\/]/.test(command)) {
    try {
      return fs.statSync(command).isFile();
    } catch {
      return false;
    }
  }
  return true;
}

function versionTooOld(cliVersion: string | undefined, minVersion: string): boolean {
  if (!isComparableVersion(cliVersion)) return false;
  return compareSemver(cliVersion as string, minVersion) < 0;
}

function artifactsForAgent(agent: AgentDef, root: string, home: string): McpArtifactState[] {
  const artifacts: McpArtifactState[] = [];
  for (const rel of agent.rules) {
    const status = readRuleStatus(root, rel);
    artifacts.push({
      id: rel,
      title: rel,
      path: rel,
      exists: status.exists,
      createdByIcm: status.createdByIcm,
      custom: status.custom,
      requiresOptIn: false,
    });
  }
  for (const def of agent.globalArtifacts ?? []) {
    artifacts.push(globalArtifactState(home, def));
  }
  return artifacts;
}

function targetFor(agent: AgentDef): McpTargetDef | undefined {
  if (!agent.mcp) return undefined;
  return getMcpTarget(agent.mcp.id);
}

function setState(
  agent: AgentDef,
  state: ConnectionState,
  stateLabel: string,
  base: Partial<McpAgentState>,
): McpAgentState {
  return {
    id: agent.id,
    title: agent.title,
    state,
    stateLabel,
    evidence: [],
    artifacts: [],
    configured: false,
    ...base,
  };
}

export function computeConnectionStates(input: ConnectionStateInput): ConnectionStateResult {
  const now = input.now ?? new Date();
  const { root, home, configCommand, providerCommand, cliFound, cliVersion } = input;
  const lastTests = input.lastTests ?? {};
  const removed = new Set(input.removedAgents ?? []);
  const evidenceRows = detectAgentEvidence({
    root: root ?? undefined,
    home,
    env: input.env,
    extensionIds: input.extensionIds,
  });
  const evidenceById = new Map(evidenceRows.map((row) => [row.id, row.evidence]));
  const agents: McpAgentState[] = [];

  for (const agent of AGENTS) {
    const evidence = evidenceById.get(agent.id) ?? [];
    if (!agent.mcp) {
      // Shared AGENTS.md adapter: no MCP entry of its own.
      agents.push(
        setState(agent, 'not-present', evidence.length > 0 ? 'Available (rule files only)' : 'Not present', {
          evidence,
          artifacts: root ? artifactsForAgent(agent, root, home) : [],
          canConnect: false,
        }),
      );
      continue;
    }
    if (agent.mcp.kind === 'manual') {
      const file = root ? expandHomePath(agent.mcp.configRel, home) : expandHomePath(agent.mcp.configRel, home);
      const content = readOptional(file);
      const parsed = content !== undefined ? parseCodexConfig(content) : { ok: false, missing: true, error: 'no config file' };
      const ruleArtifacts = root ? artifactsForAgent(agent, root, home) : [];
      if (parsed.ok && parsed.entry) {
        const pinned = hasPinnedRoot(parsed.entry.args, root ?? '');
        const commandOk = parsed.entry.command === configCommand || commandIsValid(parsed.entry.command, cliFound);
        const signature = entrySignature(parsed.entry.command, parsed.entry.args, root ?? '', cliVersion);
        const stored = lastTests[`${root ?? ''}|${agent.id}`];
        const lastTest = stored?.signature === signature ? stored.test : undefined;
        if (!pinned || !commandOk) {
          agents.push(
            setState(agent, 'needs-attention', 'Needs attention', {
              evidence,
              artifacts: ruleArtifacts,
              configPath: agent.mcp.configRel,
              configActive: true,
              issue: !commandOk
                ? 'Codex config points to a missing or different CLI.'
                : 'Codex config does not pin the workspace root with --root.',
              fix: 'Copy the Codex snippet again and replace [mcp_servers.icm].',
              manual: true,
              lastTest,
              command: parsed.entry.command,
              args: parsed.entry.args,
            }),
          );
        } else if (lastTest?.ok) {
          agents.push(
            setState(agent, 'verified', `Verified ${relativeTime(lastTest.at, now)}`, {
              evidence,
              artifacts: ruleArtifacts,
              configPath: agent.mcp.configRel,
              configActive: true,
              configured: true,
              manual: true,
              lastTest,
              command: parsed.entry.command,
              args: parsed.entry.args,
            }),
          );
        } else {
          agents.push(
            setState(agent, 'configured', 'Configured — not tested', {
              evidence,
              artifacts: ruleArtifacts,
              configPath: agent.mcp.configRel,
              configActive: true,
              configured: true,
              manual: true,
              lastTest,
              command: parsed.entry.command,
              args: parsed.entry.args,
            }),
          );
        }
      } else if (content !== undefined) {
        agents.push(
          setState(agent, 'needs-attention', 'Needs attention', {
            evidence,
            artifacts: ruleArtifacts,
            configPath: agent.mcp.configRel,
            issue: 'Codex config has no valid [mcp_servers.icm] section.',
            fix: 'Copy the Codex snippet and add it to ~/.codex/config.toml.',
            manual: true,
          }),
        );
      } else {
        agents.push(
          setState(
            agent,
            removed.has(agent.id) ? 'removed' : evidence.length > 0 ? 'available' : 'not-present',
            removed.has(agent.id) ? 'Removed — no ICM entry remains' : evidence.length > 0 ? 'Available' : 'Not present',
            {
              evidence,
              artifacts: ruleArtifacts,
              configPath: agent.mcp.configRel,
              manual: true,
            },
          ),
        );
      }
      continue;
    }

    const target = targetFor(agent);
    if (!target) continue;
    const ruleArtifacts = root ? artifactsForAgent(agent, root, home) : [];
    const missingRules = ruleArtifacts.filter((a) => !a.requiresOptIn && !a.exists).map((a) => a.path);
    const providerActive = target.providerDefault && input.providerRegistered;
    const configPath = target.configRel;
    const stateBase: Partial<McpAgentState> = {
      evidence,
      artifacts: ruleArtifacts,
      configPath,
      providerActive,
      providerSupported: target.providerDefault ? input.providerSupported : undefined,
    };

    if (!root) {
      agents.push(setState(agent, evidence.length > 0 ? 'available' : 'not-present', evidence.length > 0 ? 'Available' : 'Not present', stateBase));
      continue;
    }

    const file = nodePath.join(root, configPath);
    const content = readOptional(file);
    const entryResult = content !== undefined ? readMcpEntry(target, content) : { ok: false, missing: true };
    const hasEntry = entryResult.ok;

    if (target.providerDefault && providerActive && hasEntry) {
      agents.push(
        setState(agent, 'needs-attention', 'Needs attention', {
          ...stateBase,
          configActive: false,
          configured: true,
          issue: `ICM is registered twice: the ${input.currentTarget === 'cursor' ? 'Cursor' : 'VS Code'} provider and ${configPath}.`,
          fix: `Remove the project entry from ${configPath}, or disable the provider.`,
          canRemove: true,
          canConnect: false,
          lastTest: lastTests[`${root}|${agent.id}`]?.test,
        }),
      );
      continue;
    }

    if (target.providerDefault && providerActive && !hasEntry) {
      const command = providerCommand ?? configCommand ?? '';
      const args = ['mcp', '--root', root];
      const signature = entrySignature(command, args, root, cliVersion);
      const stored = lastTests[`${root}|${agent.id}`];
      const lastTest = stored?.signature === signature ? stored.test : undefined;
      const configBase: Partial<McpAgentState> = {
        ...stateBase,
        configActive: true,
        configured: true,
        canConnect: false,
        command,
        args,
        lastTest,
      };
      if (missingRules.length > 0) {
        agents.push(
          setState(agent, 'needs-attention', 'Needs attention', {
            ...configBase,
            issue: `Missing rule file: ${missingRules.join(', ')}`,
            fix: 'Repair writes the missing rule files.',
            canConnect: true,
          }),
        );
      } else if (lastTest?.ok) {
        agents.push(setState(agent, 'verified', `Verified ${relativeTime(lastTest.at, now)}`, configBase));
      } else if (lastTest && !lastTest.ok) {
        agents.push(
          setState(agent, 'needs-attention', 'Needs attention', {
            ...configBase,
            issue: `Last test failed: ${lastTest.error ?? 'unknown error'}`,
            fix: 'Test again, or Repair connection.',
            canConnect: true,
          }),
        );
      } else {
        agents.push(setState(agent, 'configured', 'Configured — editor provider, not tested', configBase));
      }
      continue;
    }

    if (hasEntry && entryResult.entry) {
      const entry = entryResult.entry;
      const commandOk = commandIsValid(entry.command, cliFound);
      const expectedOk = !configCommand || entry.command === configCommand;
      const pinned = hasPinnedRoot(entry.args, root);
      const oldVersion = versionTooOld(cliVersion, MIN_MCP_CLI_VERSION);
      const signature = entrySignature(entry.command, entry.args, root, cliVersion);
      const stored = lastTests[`${root}|${agent.id}`];
      const lastTest = stored?.signature === signature ? stored.test : undefined;
      const configBase: Partial<McpAgentState> = {
        ...stateBase,
        configActive: true,
        configured: true,
        canConnect: false,
        canRemove: true,
        command: entry.command,
        args: entry.args,
        lastTest,
      };
      let issue: string | undefined;
      let fix: string | undefined;
      if (!commandOk) {
        issue = entry.command === 'icm' || entry.command === 'icm.exe'
          ? 'icm CLI was not found.'
          : `Command path is missing: ${entry.command}`;
        fix = 'Repair rewrites the entry to the current CLI.';
      } else if (!expectedOk) {
        issue = `Entry points to a different or stale CLI: ${entry.command}`;
        fix = 'Repair rewrites the entry to the current CLI.';
      } else if (!pinned) {
        issue = 'Workspace root is not pinned with --root.';
        fix = 'Repair adds --root <workspace>.';
      } else if (oldVersion) {
        issue = `CLI version ${cliVersion} is older than ${MIN_MCP_CLI_VERSION}.`;
        fix = 'Update the icm CLI, then run Repair.';
      } else if (missingRules.length > 0) {
        issue = `Missing rule file: ${missingRules.join(', ')}`;
        fix = 'Repair writes the missing rule files.';
      }
      if (issue) {
        agents.push(setState(agent, 'needs-attention', 'Needs attention', { ...configBase, issue, fix }));
      } else if (lastTest?.ok) {
        agents.push(setState(agent, 'verified', `Verified ${relativeTime(lastTest.at, now)}`, configBase));
      } else if (lastTest && !lastTest.ok) {
        agents.push(
          setState(agent, 'needs-attention', 'Needs attention', {
            ...configBase,
            issue: `Last test failed: ${lastTest.error ?? 'unknown error'}`,
            fix: 'Test again, or Repair connection.',
          }),
        );
      } else {
        agents.push(setState(agent, 'configured', 'Configured — not tested', configBase));
      }
      continue;
    }

    if (content !== undefined && entryResult.error && !entryResult.missing) {
      agents.push(
        setState(agent, 'needs-attention', 'Needs attention', {
          ...stateBase,
          configActive: false,
          issue: `${configPath}: ${entryResult.error}`,
          fix: 'Fix the config file, or let Repair/Connect rewrite the icm entry.',
          canConnect: true,
          canRemove: true,
        }),
      );
      continue;
    }

    if (target.providerDefault && providerActive) {
      // Provider active, but missing rules already handled above; this branch
      // only runs when provider is active and config absent (handled earlier).
    }

    const isEmptyAvailable = evidence.length > 0 || content !== undefined;
    if (missingRules.length > 0 && content !== undefined) {
      agents.push(
        setState(agent, 'needs-attention', 'Needs attention', {
          ...stateBase,
          issue: `Missing rule file: ${missingRules.join(', ')}`,
          fix: 'Repair writes the missing rule files.',
          canConnect: true,
        }),
      );
    } else if (removed.has(agent.id)) {
      agents.push(
        setState(agent, 'removed', 'Removed — no ICM entry remains', {
          ...stateBase,
          canConnect: true,
        }),
      );
    } else if (isEmptyAvailable) {
      agents.push(
        setState(agent, 'available', 'Available', {
          ...stateBase,
          canConnect: true,
        }),
      );
    } else {
      agents.push(
        setState(agent, 'not-present', 'Not present', {
          ...stateBase,
          canConnect: true,
        }),
      );
    }
  }

  const summary = {
    configured: agents.filter((a) => a.state === 'configured' || a.state === 'verified').length,
    verified: agents.filter((a) => a.state === 'verified').length,
    needsAttention: agents.filter((a) => a.state === 'needs-attention').length,
  };

  const targets: McpTargetState[] = MCP_TARGETS.map((def) => {
    const row = agents.find((a) => {
      const adapter = getAgent(a.id);
      return adapter?.mcp?.id === def.id;
    });
    return {
      id: def.id,
      title: def.title,
      configPath: def.configRel,
      connected: Boolean(row && (row.state === 'configured' || row.state === 'verified')),
      currentIde: def.id === input.currentTarget,
      detected: Boolean(row && row.evidence.length > 0),
    };
  });

  return { agents, summary, targets };
}

export function mcpInfoWithConnections(
  base: Omit<McpInfo, 'agents' | 'rules' | 'summary' | 'targets' | 'plan' | 'undo'>,
  result: ConnectionStateResult,
  rules: McpInfo['rules'],
  plan: McpInfo['plan'],
  undo?: McpInfo['undo'],
): McpInfo {
  return {
    ...base,
    targets: result.targets,
    agents: result.agents,
    rules,
    summary: result.summary,
    plan,
    undo,
  };
}

export { DEFAULT_MCP_TOOLS };
