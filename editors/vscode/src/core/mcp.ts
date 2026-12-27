import path from 'node:path';
import type { McpTargetId } from '../shared/protocol';
import { getMcpAgent, projectMcpAgents } from '../shared/agents';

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
  /** Editor provider is the default for VS Code. */
  providerDefault: boolean;
}

/** MCP config files the extension can manage inside the project folder. */
export const MCP_TARGETS: McpTargetDef[] = projectMcpAgents().map((agent) => ({
  id: agent.mcp!.id as McpTargetId,
  title: agent.title,
  configRel: agent.mcp!.configRel,
  key: agent.mcp!.key as 'servers' | 'mcpServers',
  entryType: agent.mcp!.entryType,
  harnesses: [agent.harness],
  providerDefault: agent.mcp!.kind === 'provider',
}));

export const MCP_SERVER_KEY = 'icm';

export function getMcpTarget(id: string): McpTargetDef | undefined {
  return MCP_TARGETS.find((t) => t.id === id) ?? (getMcpAgent(id) ? MCP_TARGETS.find((t) => t.id === getMcpAgent(id)?.mcp?.id) : undefined);
}

export function currentMcpTarget(appName: string): McpTargetId {
  return /cursor/i.test(appName) ? 'cursor' : 'vscode';
}

/**
 * Command that MCP clients should run.
 * A CLI found on PATH stays portable ("icm"). A bundled or managed binary
 * needs its absolute path, because it is not on PATH. The managed path is
 * stable across CLI updates.
 */
export function mcpServerCommand(info: { found: boolean; path?: string; source?: string | null }): string | null {
  if (!info.found || !info.path) return null;
  if (info.source === 'path' || info.source === 'common') {
    const base = info.path.split(/[\\/]/).pop()?.toLowerCase() ?? '';
    return base === 'icm.exe' ? 'icm.exe' : 'icm';
  }
  return info.path;
}

/** Args pin the workspace root, so clients with another cwd still find the repo. */
export function mcpServerArgs(root: string): string[] {
  return ['mcp', '--root', root];
}

export interface McpConfigEntry {
  type?: string;
  command: string;
  args: string[];
}

export interface McpEntryReadResult {
  ok: boolean;
  missing?: boolean;
  entry?: McpConfigEntry;
  error?: string;
}

export function buildMcpEntry(
  target: McpTargetDef,
  command: string,
  root: string,
): Record<string, unknown> {
  const entry: Record<string, unknown> = {};
  if (target.entryType) entry.type = target.entryType;
  entry.command = command;
  entry.args = mcpServerArgs(root);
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

/** Remove comments and trailing commas so JSON.parse can validate JSONC. */
export function stripJsonc(text: string): string {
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
  return noTrailing;
}

/**
 * Parse JSON or JSONC (comments and trailing commas, as VS Code allows).
 * Returns an empty object for empty or missing text.
 */
export function parseMcpConfig(text: string | undefined): ParsedConfig {
  if (text === undefined || text.trim() === '') return { data: {} };
  try {
    const data = JSON.parse(stripJsonc(text)) as unknown;
    if (!data || typeof data !== 'object' || Array.isArray(data)) {
      return { error: 'MCP config must be a JSON object' };
    }
    return { data: data as Record<string, unknown> };
  } catch (err) {
    return { error: `MCP config is not valid JSON: ${err instanceof Error ? err.message : String(err)}` };
  }
}

/** Used only when a new file is created. Existing files keep their format. */
export function formatMcpConfig(data: Record<string, unknown>): string {
  return `${JSON.stringify(data, null, 2)}\n`;
}

// ---------- Format-preserving JSONC edits ----------

interface JsoncProperty {
  key: string;
  keyStart: number;
  valueStart: number;
  valueEnd: number;
  commaPos?: number;
}

interface JsoncObject {
  start: number;
  end: number;
  properties: JsoncProperty[];
}

class JsoncScanner {
  constructor(private readonly text: string) {}

  private skipTrivia(pos: number): number {
    let i = pos;
    while (i < this.text.length) {
      const ch = this.text[i] ?? '';
      if (/\s/.test(ch)) {
        i++;
        continue;
      }
      if (ch === '/' && this.text[i + 1] === '/') {
        i += 2;
        while (i < this.text.length && this.text[i] !== '\n') i++;
        continue;
      }
      if (ch === '/' && this.text[i + 1] === '*') {
        i += 2;
        while (i < this.text.length && !(this.text[i] === '*' && this.text[i + 1] === '/')) i++;
        i = Math.min(this.text.length, i + 2);
        continue;
      }
      break;
    }
    return i;
  }

  private parseString(pos: number): { value: string; end: number } {
    let i = pos;
    if (this.text[i] !== '"') throw new Error(`expected string at ${pos}`);
    i++;
    let raw = '"';
    let escaped = false;
    while (i < this.text.length) {
      const ch = this.text[i] ?? '';
      raw += ch;
      i++;
      if (escaped) {
        escaped = false;
        continue;
      }
      if (ch === '\\') {
        escaped = true;
        continue;
      }
      if (ch === '"') {
        return { value: JSON.parse(raw) as string, end: i };
      }
    }
    throw new Error('unterminated string');
  }

  private parseValue(pos: number): { start: number; end: number; object?: JsoncObject } {
    const i = this.skipTrivia(pos);
    const ch = this.text[i] ?? '';
    if (ch === '{') return this.parseObject(i);
    if (ch === '[') return this.parseArray(i);
    if (ch === '"') {
      const s = this.parseString(i);
      return { start: i, end: s.end };
    }
    let j = i;
    while (j < this.text.length && !/[\s,\]}]/.test(this.text[j] ?? '')) j++;
    if (j === i) throw new Error(`unexpected token at ${i}`);
    return { start: i, end: j };
  }

  private parseArray(pos: number): { start: number; end: number } {
    let i = pos + 1;
    for (;;) {
      i = this.skipTrivia(i);
      if (this.text[i] === ']') return { start: pos, end: i + 1 };
      const value = this.parseValue(i);
      i = this.skipTrivia(value.end);
      if (this.text[i] === ',') {
        i++;
        continue;
      }
      if (this.text[i] === ']') return { start: pos, end: i + 1 };
      throw new Error(`expected , or ] at ${i}`);
    }
  }

  private parseObject(pos: number): { start: number; end: number; object: JsoncObject } {
    const properties: JsoncProperty[] = [];
    let i = pos + 1;
    for (;;) {
      i = this.skipTrivia(i);
      if (this.text[i] === '}') return { start: pos, end: i + 1, object: { start: pos, end: i + 1, properties } };
      if (this.text[i] !== '"') throw new Error(`expected property name at ${i}`);
      const keyStart = i;
      const key = this.parseString(i);
      i = this.skipTrivia(key.end);
      if (this.text[i] !== ':') throw new Error(`expected : at ${i}`);
      const value = this.parseValue(i + 1);
      const prop: JsoncProperty = {
        key: key.value,
        keyStart,
        valueStart: value.start,
        valueEnd: value.end,
      };
      i = this.skipTrivia(value.end);
      if (this.text[i] === ',') {
        prop.commaPos = i;
        i = this.skipTrivia(i + 1);
        properties.push(prop);
        if (this.text[i] === '}') return { start: pos, end: i + 1, object: { start: pos, end: i + 1, properties } };
        continue;
      }
      properties.push(prop);
      if (this.text[i] === '}') return { start: pos, end: i + 1, object: { start: pos, end: i + 1, properties } };
      throw new Error(`expected , or } at ${i}`);
    }
  }

  parseRootObject(): JsoncObject {
    const start = this.skipTrivia(0);
    if (this.text[start] !== '{') throw new Error('root must be a JSON object');
    const parsed = this.parseObject(start);
    const end = this.skipTrivia(parsed.end);
    if (end !== this.text.length) throw new Error(`unexpected text at ${end}`);
    return parsed.object;
  }
}

function lineIndentAt(text: string, pos: number): string {
  const lineStart = text.lastIndexOf('\n', Math.max(0, pos - 1)) + 1;
  let i = lineStart;
  while (i < text.length && (text[i] === ' ' || text[i] === '\t')) i++;
  return text.slice(lineStart, i);
}

function detectIndentUnit(text: string): string {
  const match = /\n([ \t]+)"/.exec(text);
  return match?.[1] ?? '  ';
}

function indentJson(value: string, indent: string): string {
  return value.replace(/\n/g, `\n${indent}`);
}

function insertIntoObject(
  text: string,
  object: JsoncObject,
  propertyText: string,
  indent: string,
): string {
  const close = object.end - 1;
  const closeIndent = lineIndentAt(text, close);
  const lastProp = object.properties[object.properties.length - 1];
  const needsComma = lastProp !== undefined && lastProp.commaPos === undefined;
  // Find the start of the closing brace line so indentation stays clean.
  let insertAt = close;
  const lineStart = text.lastIndexOf('\n', close - 1) + 1;
  if (text.slice(lineStart, close).trim() === '') insertAt = lineStart;
  let before = text.slice(0, insertAt);
  if (needsComma && lastProp && lastProp.valueEnd <= before.length) {
    before = before.slice(0, lastProp.valueEnd) + ',' + before.slice(lastProp.valueEnd);
  }
  const after = text.slice(insertAt);
  const hasLineBreak = before.endsWith('\n') || before.length === 0;
  if (hasLineBreak) {
    return `${before}${indent}${indentJson(propertyText, indent)}\n${after}`;
  }
  return `${before}\n${indent}${indentJson(propertyText, indent)}\n${closeIndent}${after}`;
}

function replacePropertyValue(text: string, prop: JsoncProperty, entry: Record<string, unknown>): string {
  const indent = lineIndentAt(text, prop.keyStart);
  const value = JSON.stringify(entry, null, 2);
  return text.slice(0, prop.valueStart) + indentJson(value, indent) + text.slice(prop.valueEnd);
}

function removeProperty(text: string, object: JsoncObject, prop: JsoncProperty): string {
  const index = object.properties.indexOf(prop);
  const lineStart = text.lastIndexOf('\n', prop.keyStart - 1) + 1;
  const onlyWhitespaceBeforeKey = text.slice(lineStart, prop.keyStart).trim() === '';
  if (prop.commaPos !== undefined) {
    let end = prop.commaPos + 1;
    // Remove the rest of the line if nothing but whitespace follows the comma.
    while (end < text.length && (text[end] === ' ' || text[end] === '\t')) end++;
    if (text[end] === '\n') end++;
    const start = onlyWhitespaceBeforeKey ? lineStart : prop.keyStart;
    return text.slice(0, start) + text.slice(end);
  }
  if (index > 0) {
    const prev = object.properties[index - 1]!;
    // Remove from previous comma through this value, plus trailing line break.
    let end = prop.valueEnd;
    while (end < text.length && (text[end] === ' ' || text[end] === '\t')) end++;
    if (text[end] === '\n') end++;
    const start = prev.commaPos ?? prev.valueEnd;
    return text.slice(0, start) + text.slice(end);
  }
  let end = prop.valueEnd;
  while (end < text.length && (text[end] === ' ' || text[end] === '\t')) end++;
  if (text[end] === '\n') end++;
  const start = onlyWhitespaceBeforeKey ? lineStart : prop.keyStart;
  return text.slice(0, start) + text.slice(end);
}

function editJsonc(
  existing: string | undefined,
  targetKey: string,
  serverKey: string,
  entry: Record<string, unknown> | null,
): McpConfigResult {
  const text = existing ?? '';
  if (text.trim() === '') {
    if (!entry) return { ok: true, changed: false, content: text };
    const root: Record<string, unknown> = { [targetKey]: { [serverKey]: entry } };
    return { ok: true, changed: true, content: formatMcpConfig(root) };
  }
  const parsed = parseMcpConfig(text);
  if (parsed.error || !parsed.data) return { ok: false, changed: false, error: parsed.error ?? 'invalid config' };
  let scanner: JsoncScanner;
  let root: JsoncObject;
  try {
    scanner = new JsoncScanner(text);
    root = scanner.parseRootObject();
  } catch (err) {
    return { ok: false, changed: false, error: `Cannot edit JSONC: ${err instanceof Error ? err.message : String(err)}` };
  }
  const mapProp = root.properties.find((p) => p.key === targetKey);
  if (!mapProp) {
    if (!entry) {
      return { ok: true, changed: false, content: text };
    }
    const unit = detectIndentUnit(text);
    const closeIndent = lineIndentAt(text, root.end - 1);
    const nested = {
      [serverKey]: entry,
    };
    const valueText = indentJson(JSON.stringify(nested, null, 2), closeIndent + unit);
    const simpleProperty = `${JSON.stringify(targetKey)}: ${valueText}`;
    const next = insertIntoObject(text, root, simpleProperty, closeIndent + unit);
    const check = parseMcpConfig(next);
    if (check.error) return { ok: false, changed: false, error: check.error };
    return { ok: true, changed: true, content: next };
  }
  // Validate that the target key is an object by using parsed data.
  const rawMap = parsed.data[targetKey];
  if (rawMap !== undefined && rawMap !== null && (typeof rawMap !== 'object' || Array.isArray(rawMap))) {
    return { ok: false, changed: false, error: `"${targetKey}" must be a JSON object` };
  }
  const mapNode = findObjectNode(text, mapProp.valueStart);
  if (!mapNode) return { ok: false, changed: false, error: `"${targetKey}" must be a JSON object` };
  const icmProp = mapNode.properties.find((p) => p.key === serverKey);
  if (!entry) {
    if (!icmProp) return { ok: true, changed: false, content: text };
    const next = removeProperty(text, mapNode, icmProp);
    const check = parseMcpConfig(next);
    if (check.error) return { ok: false, changed: false, error: check.error };
    return { ok: true, changed: true, content: next };
  }
  if (icmProp) {
    const next = replacePropertyValue(text, icmProp, entry);
    const check = parseMcpConfig(next);
    if (check.error) return { ok: false, changed: false, error: check.error };
    return { ok: true, changed: true, content: next };
  }
  const mapIndent = lineIndentAt(text, mapNode.end - 1);
  const unit = detectIndentUnit(text);
  const propertyText = `${JSON.stringify(serverKey)}: ${indentJson(JSON.stringify(entry, null, 2), mapIndent + unit)}`;
  const next = insertIntoObject(text, mapNode, propertyText, mapIndent + unit);
  const check = parseMcpConfig(next);
  if (check.error) return { ok: false, changed: false, error: check.error };
  return { ok: true, changed: true, content: next };
}

function findObjectNode(text: string, valueStart: number): JsoncObject | null {
  const scanner = new JsoncScanner(text) as unknown as {
    parseValue(pos: number): { object?: JsoncObject };
  };
  try {
    const node = scanner.parseValue(valueStart);
    return node.object ?? null;
  } catch {
    return null;
  }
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
    } else if (av !== bv) return false;
  }
  return true;
}

/** Add or update the icm MCP server entry. Comments and other settings stay unchanged. */
export function connectMcpConfig(
  target: McpTargetDef,
  existing: string | undefined,
  command: string,
  root: string,
): McpConfigResult {
  const entry = buildMcpEntry(target, command, root);
  const parsed = parseMcpConfig(existing);
  if (parsed.error || !parsed.data) return { ok: false, changed: false, error: parsed.error ?? 'invalid config' };
  if (parsed.data && parsed.data[target.key] && typeof parsed.data[target.key] === 'object') {
    const map = parsed.data[target.key] as Record<string, unknown>;
    if (sameEntry(map[MCP_SERVER_KEY], entry)) {
      return { ok: true, changed: false, content: existing };
    }
  }
  return editJsonc(existing, target.key, MCP_SERVER_KEY, entry);
}

/** Remove only the icm entry. Other servers, comments, and key order stay unchanged. */
export function disconnectMcpConfig(target: McpTargetDef, existing: string | undefined): McpConfigResult {
  if (existing === undefined || existing.trim() === '') return { ok: true, changed: false, content: existing ?? '' };
  return editJsonc(existing, target.key, MCP_SERVER_KEY, null);
}

/** Read the actual icm entry from a config file. */
export function readMcpEntry(target: McpTargetDef, existing: string | undefined): McpEntryReadResult {
  if (existing === undefined || existing.trim() === '') return { ok: false, missing: true, error: 'config file does not exist' };
  const parsed = parseMcpConfig(existing);
  if (parsed.error || !parsed.data) return { ok: false, error: parsed.error ?? 'invalid config' };
  const map = parsed.data[target.key];
  if (map === undefined) return { ok: false, missing: true, error: `no "${target.key}" object` };
  if (!map || typeof map !== 'object' || Array.isArray(map)) return { ok: false, error: `"${target.key}" must be a JSON object` };
  const raw = (map as Record<string, unknown>)[MCP_SERVER_KEY];
  if (raw === undefined) return { ok: false, missing: true, error: 'no icm entry' };
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return { ok: false, error: 'icm entry must be an object' };
  const entry = raw as Record<string, unknown>;
  if (typeof entry.command !== 'string' || entry.command.trim() === '') return { ok: false, error: 'icm entry has no command' };
  if (!Array.isArray(entry.args) || entry.args.some((a) => typeof a !== 'string')) {
    return { ok: false, error: 'icm entry args must be an array of strings' };
  }
  return {
    ok: true,
    entry: {
      type: typeof entry.type === 'string' ? entry.type : undefined,
      command: entry.command,
      args: entry.args as string[],
    },
  };
}

/** True when the project config has an icm server entry. */
export function isMcpConnected(target: McpTargetDef, existing: string | undefined): boolean {
  const parsed = parseMcpConfig(existing);
  if (parsed.error || !parsed.data) return false;
  const map = parsed.data[target.key];
  if (!map || typeof map !== 'object' || Array.isArray(map)) return false;
  return MCP_SERVER_KEY in (map as Record<string, unknown>);
}

/** Ready-to-paste Codex global config snippet. The extension never writes it automatically. */
export function codexConfigSnippet(command: string, root: string): string {
  const quote = (value: string) => JSON.stringify(value);
  return `[mcp_servers.icm]\ncommand = ${quote(command)}\nargs = [${mcpServerArgs(root).map(quote).join(', ')}]\n`;
}

export function parseCodexConfig(text: string): McpEntryReadResult {
  const lines = text.split(/\r?\n/);
  let inSection = false;
  let command: string | undefined;
  let args: string[] | undefined;
  for (const raw of lines) {
    const line = raw.trim();
    if (line.startsWith('[') && line.endsWith(']')) {
      inSection = line === '[mcp_servers.icm]';
      continue;
    }
    if (!inSection || line === '' || line.startsWith('#')) continue;
    const match = /^([A-Za-z0-9_-]+)\s*=\s*(.*)$/.exec(line);
    if (!match) continue;
    const key = match[1];
    const value = match[2] ?? '';
    if (key === 'command') {
      try {
        const parsed = JSON.parse(value) as unknown;
        if (typeof parsed === 'string') command = parsed;
      } catch {
        // ignore malformed value
      }
    }
    if (key === 'args') {
      try {
        const parsed = JSON.parse(value) as unknown;
        if (Array.isArray(parsed) && parsed.every((v) => typeof v === 'string')) args = parsed as string[];
      } catch {
        // ignore malformed value
      }
    }
  }
  if (!command) return { ok: false, missing: true, error: 'no [mcp_servers.icm] command' };
  return { ok: true, entry: { command, args: args ?? [] } };
}

export { path };
