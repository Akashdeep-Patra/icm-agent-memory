import fs from 'node:fs';
import nodePath from 'node:path';
import { AGENTS, getAgent, type AgentDef } from '../shared/agents';
import type { McpPlanAgent, McpPlanFile } from '../shared/protocol';
import { connectMcpConfig, MCP_TARGETS, type McpTargetDef } from './mcp';
import { expandHomePath } from './paths';
import { detectAgentEvidence } from './workspace';
import { ruleTemplate } from './rules';

export interface PlannedFile extends McpPlanFile {
  before?: string;
  after: string;
  markdown?: string;
}

export interface ConnectPlan {
  agents: McpPlanAgent[];
  selectedAgents: string[];
  includeGlobal: boolean;
  files: PlannedFile[];
  warnings: string[];
  errors: string[];
}

export interface BuildPlanInput {
  root: string;
  home: string;
  env?: NodeJS.ProcessEnv;
  extensionIds?: string[];
  command: string;
  agentIds: string[];
  includeGlobal?: boolean;
  /** VS Code provider is active; do not add project config unless explicitly requested. */
  providerActive?: boolean;
  /** Explicit opt-in for repo-shared .vscode/mcp.json. */
  allowVscodeProject?: boolean;
}

function unifiedDiff(label: string, before: string | undefined, after: string): string {
  if (before === after) return '';
  const a = (before ?? '').split(/\r?\n/);
  const b = after.split(/\r?\n/);
  const lines: string[] = [`--- ${before === undefined ? '/dev/null' : `a/${label}`}`, `+++ b/${label}`];
  // Small stable line diff: show removed and added lines around changed regions.
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  let aEnd = a.length;
  let bEnd = b.length;
  while (aEnd > start && bEnd > start && a[aEnd - 1] === b[bEnd - 1]) {
    aEnd--;
    bEnd--;
  }
  const context = 2;
  const from = Math.max(0, start - context);
  const toA = Math.min(a.length, aEnd + context);
  const toB = Math.min(b.length, bEnd + context);
  lines.push(`@@ -${from + 1},${Math.max(1, toA - from)} +${from + 1},${Math.max(1, toB - from)} @@`);
  for (let i = from; i < start; i++) lines.push(` ${a[i] ?? ''}`);
  for (let i = start; i < aEnd; i++) lines.push(`-${a[i] ?? ''}`);
  for (let i = start; i < bEnd; i++) lines.push(`+${b[i] ?? ''}`);
  for (let i = aEnd; i < toA; i++) lines.push(` ${a[i] ?? ''}`);
  return `${lines.join('\n')}\n`;
}

function readOptional(file: string): string | undefined {
  try {
    return fs.readFileSync(file, 'utf8');
  } catch {
    return undefined;
  }
}

function targetFor(agent: AgentDef): McpTargetDef | undefined {
  if (!agent.mcp) return undefined;
  return MCP_TARGETS.find((t) => t.id === agent.mcp?.id);
}

function isAbsoluteCommand(command: string): boolean {
  return nodePath.isAbsolute(command) || /^[A-Za-z]:[\\/]/.test(command);
}

function displayPath(file: string, root: string): string {
  const rel = nodePath.relative(root, file);
  if (rel && !rel.startsWith('..') && !nodePath.isAbsolute(rel)) return rel.split(nodePath.sep).join('/');
  return file;
}

export function buildConnectPlan(input: BuildPlanInput): ConnectPlan {
  const { root, home, command } = input;
  const includeGlobal = Boolean(input.includeGlobal);
  const rawSelectedIds = Array.from(new Set(input.agentIds));
  const wantsVscodeProject = rawSelectedIds.includes('vscode-project');
  const selectedIds = rawSelectedIds.filter((id) => id !== 'vscode-project');
  if (wantsVscodeProject && !selectedIds.includes('vscode')) selectedIds.push('vscode');
  const allowVscodeProject = Boolean(input.allowVscodeProject) || wantsVscodeProject;
  const evidenceRows = detectAgentEvidence({
    root,
    home,
    env: input.env,
    extensionIds: input.extensionIds,
  });
  const evidenceById = new Map(evidenceRows.map((row) => [row.id, row.evidence]));
  const agents: McpPlanAgent[] = AGENTS.filter(
    (agent) => agent.mcp?.kind === 'project' || agent.mcp?.kind === 'provider',
  ).map((agent) => ({
    id: agent.id,
    title: agent.title,
    evidence: evidenceById.get(agent.id) ?? [],
    requiresGlobalOptIn: (agent.globalArtifacts ?? []).some((a) => a.requiresOptIn),
    selected: selectedIds.includes(agent.id),
  }));
  const files: PlannedFile[] = [];
  const warnings: string[] = [];
  const errors: string[] = [];
  let projectConfigWithCommand = false;
  const pushFile = (file: PlannedFile) => {
    if (file.action === 'unchanged') return;
    files.push(file);
  };

  for (const rawId of selectedIds) {
    const vscodeProject = rawId === 'vscode' && wantsVscodeProject;
    const agent = getAgent(vscodeProject ? 'vscode' : rawId);
    if (!agent) {
      errors.push(`Unknown agent: ${rawId}`);
      continue;
    }
    if (agent.mcp?.kind === 'manual') {
      errors.push(`${agent.title} uses a global TOML file. Use "Copy Codex snippet" instead.`);
      continue;
    }
    const target = targetFor(agent);
    if (!target) {
      errors.push(`${agent.title} has no managed MCP config.`);
      continue;
    }
    if (target.providerDefault && input.providerActive && !allowVscodeProject && !vscodeProject) {
      // Provider is the default path for this editor. No project file is written.
    } else {
      const file = nodePath.join(root, target.configRel);
      const before = readOptional(file);
      const result = connectMcpConfig(target, before, command, root);
      if (!result.ok) {
        errors.push(`${target.configRel}: ${result.error ?? 'cannot update config'}`);
      } else {
        const after = result.content ?? '';
        if (after.includes(JSON.stringify(command))) projectConfigWithCommand = true;
        pushFile({
          path: file,
          displayPath: target.configRel.split(nodePath.sep).join('/'),
          agentId: agent.id,
          global: false,
          requiresOptIn: false,
          action: before === undefined ? 'create' : 'update',
          diff: unifiedDiff(target.configRel, before, after),
          before,
          after,
          markdown: after,
        });
      }
    }
    // Required rule files: create only when missing. Never overwrite custom files.
    for (const rel of agent.rules) {
      const file = nodePath.join(root, rel);
      const before = readOptional(file);
      if (before !== undefined) continue;
      const template = ruleTemplate(rel);
      if (template === undefined) continue;
      pushFile({
        path: file,
        displayPath: rel,
        agentId: agent.id,
        global: false,
        requiresOptIn: false,
        action: 'create',
        diff: unifiedDiff(rel, before, template),
        before,
        after: template,
        markdown: template,
      });
    }
    // Global artifacts (for example the Claude skill) need explicit opt-in.
    for (const artifact of agent.globalArtifacts ?? []) {
      if (artifact.requiresOptIn && !includeGlobal) continue;
      const file = expandHomePath(artifact.path, home);
      const before = readOptional(file);
      const template = ruleTemplate(artifact.asset);
      if (template === undefined) continue;
      if (before !== undefined && before !== template) {
        errors.push(`${artifact.path} exists with custom content. It was not changed.`);
        continue;
      }
      pushFile({
        path: file,
        displayPath: artifact.path,
        agentId: agent.id,
        global: true,
        requiresOptIn: artifact.requiresOptIn,
        action: before === undefined ? 'create' : 'unchanged',
        diff: unifiedDiff(artifact.path, before, template),
        before,
        after: template,
        markdown: template,
      });
    }
  }

  if (projectConfigWithCommand && isAbsoluteCommand(command)) {
    warnings.push(
      `The icm command uses an absolute path (${command}). A committed MCP config shares that local path; use icm on PATH for a portable config.`,
    );
  }

  return {
    agents,
    selectedAgents: selectedIds,
    includeGlobal,
    files,
    warnings,
    errors,
  };
}

export function filesToProtocol(files: PlannedFile[]): McpPlanFile[] {
  return files.map(({ before: _before, after: _after, markdown: _markdown, ...rest }) => rest);
}

export function planToProtocol(plan: ConnectPlan): import('../shared/protocol').McpPlan {
  return {
    agents: plan.agents,
    selectedAgents: plan.selectedAgents,
    includeGlobal: plan.includeGlobal,
    files: filesToProtocol(plan.files),
    warnings: plan.warnings,
    errors: plan.errors,
  };
}
