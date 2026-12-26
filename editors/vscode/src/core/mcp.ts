import path from 'node:path';
import type { McpTargetId } from '../shared/protocol';

export interface McpTargetDef {
  id: McpTargetId;
  title: string;
  /** Project-relative config path. */
  configRel: string;
  /** Top-level key used by this client's config format. */
  key: 'servers' | 'mcpServers';
  /** Value for the entry "type" field. Some clients require it. */
  entryType?: 'stdio';
  /** Agent harness names used by detectAgents for this target. */
  harnesses: string[];
}

/** MCP config files the extension can manage inside the project folder. */
export const MCP_TARGETS: McpTargetDef[] = [
  {
    id: 'vscode',
    title: 'VS Code / Copilot',
    configRel: path.join('.vscode', 'mcp.json'),
    key: 'servers',
    entryType: 'stdio',
    harnesses: ['vscode'],
  },
  {
    id: 'cursor',
    title: 'Cursor',
    configRel: path.join('.cursor', 'mcp.json'),
    key: 'mcpServers',
    harnesses: ['cursor'],
  },
  {
    id: 'claude',
    title: 'Claude Code',
    configRel: '.mcp.json',
    key: 'mcpServers',
    entryType: 'stdio',
    harnesses: ['claude'],
  },
  {
    id: 'gemini',
    title: 'Gemini CLI',
    configRel: path.join('.gemini', 'settings.json'),
    key: 'mcpServers',
    harnesses: ['gemini'],
  },
];

export const MCP_SERVER_KEY = 'icm';

export function getMcpTarget(id: string): McpTargetDef | undefined {
  return MCP_TARGETS.find((t) => t.id === id);
}

export function currentMcpTarget(appName: string): McpTargetId {
  return /cursor/i.test(appName) ? 'cursor' : 'vscode';
}

/**
 * Command that MCP clients should run.
 * A CLI found on PATH stays portable ("icm"). A bundled or managed binary
 * needs its absolute path, because it is not on PATH.
 */
export function mcpServerCommand(info: { found: boolean; path?: string; source?: string | null }): string | null {
  if (!info.found || !info.path) return null;
  if (info.source === 'path' || info.source === 'common') {
    const base = info.path.split(/[\\/]/).pop()?.toLowerCase() ?? '';
    return base === 'icm.exe' ? 'icm.exe' : 'icm';
  }
  return info.path;
}

export function buildMcpEntry(
  target: McpTargetDef,
  command: string,
  args: string[] = ['mcp'],
): Record<string, unknown> {
  const entry: Record<string, unknown> = {};
  if (target.entryType) entry.type = target.entryType;
  entry.command = command;
  entry.args = args;
  return entry;
}

export interface McpConfigResult {
  ok: boolean;
  changed: boolean;
  content?: string;
  error?: string;
}

interface ParsedConfig {
  data?: Record<string, unknown>;
  error?: string;
}

/**
 * Parse JSON or JSONC (comments and trailing commas, as VS Code allows).
 * Returns an empty object for empty or missing text.
 */
export function parseMcpConfig(text: string | undefined): ParsedConfig {
  if (text === undefined || text.trim() === '') return { data: {} };
  let cleaned = '';
  let inString = false;
  let escaped = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i] ?? '';
    const next = text[i + 1] ?? '';
    if (inString) {
      cleaned += ch;
      if (escaped) escaped = false;
      else if (ch === '\\') escaped = true;
      else if (ch === '"') inString = false;
      continue;
    }
    if (ch === '"') {
      inString = true;
      cleaned += ch;
      continue;
    }
    if (ch === '/' && next === '/') {
      while (i < text.length && text[i] !== '\n') i++;
      cleaned += '\n';
      continue;
    }
    if (ch === '/' && next === '*') {
      i += 2;
      while (i < text.length && !(text[i] === '*' && text[i + 1] === '/')) {
        if (text[i] === '\n') cleaned += '\n';
        i++;
      }
      i++;
      continue;
    }
    cleaned += ch;
  }
  // Remove trailing commas outside strings.
  let noTrailing = '';
  inString = false;
  escaped = false;
  for (let i = 0; i < cleaned.length; i++) {
    const ch = cleaned[i] ?? '';
    if (inString) {
      noTrailing += ch;
      if (escaped) escaped = false;
      else if (ch === '\\') escaped = true;
      else if (ch === '"') inString = false;
      continue;
    }
    if (ch === '"') {
      inString = true;
      noTrailing += ch;
      continue;
    }
    if (ch === ',') {
      let j = i + 1;
      while (j < cleaned.length && /\s/.test(cleaned[j] ?? '')) j++;
      const after = cleaned[j];
      if (after === '}' || after === ']') continue;
    }
    noTrailing += ch;
  }
  try {
    const data = JSON.parse(noTrailing) as unknown;
    if (!data || typeof data !== 'object' || Array.isArray(data)) {
      return { error: 'MCP config must be a JSON object' };
    }
    return { data: data as Record<string, unknown> };
  } catch (err) {
    return { error: `MCP config is not valid JSON: ${err instanceof Error ? err.message : String(err)}` };
  }
}

export function formatMcpConfig(data: Record<string, unknown>): string {
  return `${JSON.stringify(data, null, 2)}\n`;
}

function readServerMap(
  data: Record<string, unknown>,
  target: McpTargetDef,
): { map?: Record<string, unknown>; error?: string } {
  const existing = data[target.key];
  if (existing === undefined || existing === null) return { map: {} };
  if (typeof existing !== 'object' || Array.isArray(existing)) {
    return { error: `"${target.key}" must be a JSON object` };
  }
  return { map: { ...(existing as Record<string, unknown>) } };
}

function sameEntry(a: unknown, b: Record<string, unknown>): boolean {
  if (!a || typeof a !== 'object' || Array.isArray(a)) return false;
  const aObj = a as Record<string, unknown>;
  const aKeys = Object.keys(aObj).sort();
  const bKeys = Object.keys(b).sort();
  if (aKeys.length !== bKeys.length) return false;
  for (let i = 0; i < aKeys.length; i++) {
    if (aKeys[i] !== bKeys[i]) return false;
    const key = aKeys[i] as string;
    const av = aObj[key];
    const bv = b[key];
    if (key === 'args' && Array.isArray(av) && Array.isArray(bv)) {
      if (av.length !== bv.length || av.some((v, idx) => v !== bv[idx])) return false;
    } else if (av !== bv) {
      return false;
    }
  }
  return true;
}

/** Add or update the icm MCP server entry. Other entries stay unchanged. */
export function connectMcpConfig(target: McpTargetDef, existing: string | undefined, command: string): McpConfigResult {
  const parsed = parseMcpConfig(existing);
  if (parsed.error || !parsed.data) return { ok: false, changed: false, error: parsed.error };
  const data = parsed.data;
  const mapResult = readServerMap(data, target);
  if (mapResult.error || !mapResult.map) return { ok: false, changed: false, error: mapResult.error };
  const desired = buildMcpEntry(target, command);
  if (sameEntry(mapResult.map[MCP_SERVER_KEY], desired)) {
    return { ok: true, changed: false, content: existing };
  }
  mapResult.map[MCP_SERVER_KEY] = desired;
  data[target.key] = mapResult.map;
  return { ok: true, changed: true, content: formatMcpConfig(data) };
}

/** Remove only the icm entry. Returns ok:false when the file cannot be parsed. */
export function disconnectMcpConfig(target: McpTargetDef, existing: string | undefined): McpConfigResult {
  if (existing === undefined || existing.trim() === '') return { ok: true, changed: false, content: existing };
  const parsed = parseMcpConfig(existing);
  if (parsed.error || !parsed.data) return { ok: false, changed: false, error: parsed.error };
  const data = parsed.data;
  const mapResult = readServerMap(data, target);
  if (mapResult.error || !mapResult.map) return { ok: false, changed: false, error: mapResult.error };
  if (!(MCP_SERVER_KEY in mapResult.map)) {
    return { ok: true, changed: false, content: existing };
  }
  delete mapResult.map[MCP_SERVER_KEY];
  data[target.key] = mapResult.map;
  return { ok: true, changed: true, content: formatMcpConfig(data) };
}

/** True when the project config has an icm server entry. */
export function isMcpConnected(target: McpTargetDef, existing: string | undefined): boolean {
  const parsed = parseMcpConfig(existing);
  if (parsed.error || !parsed.data) return false;
  const mapResult = readServerMap(parsed.data, target);
  if (mapResult.error || !mapResult.map) return false;
  return MCP_SERVER_KEY in mapResult.map;
}
