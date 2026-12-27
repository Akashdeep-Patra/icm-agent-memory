import registry from '../../../../agents.json';
import type { McpTargetId } from './protocol';

export interface AgentEvidenceDef {
  envAny: string[];
  termProgram: string[];
  extensions: string[];
  homeDirs: string[];
  repoDirs: string[];
}

export interface GlobalArtifactDef {
  id: string;
  title: string;
  path: string;
  asset: string;
  requiresOptIn: boolean;
}

export interface AgentMcpDef {
  kind: 'provider' | 'project' | 'manual';
  id: string;
  configRel: string;
  key: string;
  entryType?: 'stdio';
  format: 'jsonc' | 'toml';
}

export interface AgentDef {
  id: string;
  title: string;
  harness: string;
  primaryRule: string;
  rules: string[];
  globalArtifacts?: GlobalArtifactDef[];
  evidence: AgentEvidenceDef;
  mcp: AgentMcpDef | null;
}

export interface AgentRegistry {
  version: number;
  sharedRules: string[];
  defaultTools: string[];
  minCliVersion: string;
  agents: AgentDef[];
}

export const AGENT_REGISTRY = registry as AgentRegistry;
export const AGENTS: AgentDef[] = AGENT_REGISTRY.agents;
export const SHARED_RULES: string[] = AGENT_REGISTRY.sharedRules;
export const DEFAULT_MCP_TOOLS: string[] = AGENT_REGISTRY.defaultTools;
export const MIN_MCP_CLI_VERSION: string = AGENT_REGISTRY.minCliVersion;

export function getAgent(id: string): AgentDef | undefined {
  return AGENTS.find((agent) => agent.id === id);
}

export function getMcpAgent(id: string): AgentDef | undefined {
  return AGENTS.find((agent) => agent.mcp?.id === id);
}

/** Project MCP targets (VS Code, Cursor, Claude, Gemini). Codex is manual TOML. */
export function projectMcpAgents(): AgentDef[] {
  return AGENTS.filter((agent) => agent.mcp?.kind === 'project' || agent.mcp?.kind === 'provider');
}

/** Convert registry MCP ids to the legacy protocol id type. */
export function isMcpTargetId(id: string): id is McpTargetId {
  return projectMcpAgents().some((agent) => agent.mcp?.id === id);
}
