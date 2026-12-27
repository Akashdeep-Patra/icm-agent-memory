import nodePath from 'node:path';
import type { McpProbe } from './mcpClient';

export interface VerifyOptions {
  expectedRoot: string;
  expectedTools: string[];
  cliVersion?: string;
  minVersion?: string;
}

export interface VerifyResult {
  ok: boolean;
  error?: string;
}

export function isComparableVersion(version: string | undefined): boolean {
  if (!version) return false;
  const value = version.trim();
  if (/dev|dirty/i.test(value)) return false;
  return /^v?\d+\.\d+\.\d+(?:[-+].*)?$/.test(value);
}

export function compareSemver(a: string, b: string): number {
  const clean = (v: string) => v.trim().replace(/^v/i, '').split(/[+-]/)[0] ?? '';
  const pa = clean(a).split('.').map((n) => Number.parseInt(n, 10));
  const pb = clean(b).split('.').map((n) => Number.parseInt(n, 10));
  for (let i = 0; i < 3; i++) {
    const av = Number.isFinite(pa[i]) ? (pa[i] as number) : 0;
    const bv = Number.isFinite(pb[i]) ? (pb[i] as number) : 0;
    if (av !== bv) return av > bv ? 1 : -1;
  }
  return 0;
}

/**
 * Verify a real probe: handshake, expected tools, read-only recall, server
 * version, workspace root, and response time. The agent session itself is not
 * claimed active; only the MCP server handshake is proven.
 */
export function evaluateProbe(probe: McpProbe, options: VerifyOptions): VerifyResult {
  if (!probe.ok) return { ok: false, error: probe.error ?? 'MCP server failed to start' };
  const toolNames = new Set(probe.tools.map((t) => t.name));
  const missing = options.expectedTools.filter((name) => !toolNames.has(name));
  if (missing.length > 0) {
    return { ok: false, error: `Missing expected tools: ${missing.join(', ')}` };
  }
  if (probe.recallOk !== true) {
    return { ok: false, error: `recall_lessons failed: ${probe.recallError ?? 'no result'}` };
  }
  if (!probe.workspaceRoot) {
    return { ok: false, error: 'Server did not report the workspace root' };
  }
  if (nodePath.resolve(probe.workspaceRoot) !== nodePath.resolve(options.expectedRoot)) {
    return { ok: false, error: `Wrong workspace: server reported ${probe.workspaceRoot}` };
  }
  if (!probe.serverVersion) {
    return { ok: false, error: 'Server did not report its version' };
  }
  if (options.minVersion && isComparableVersion(probe.serverVersion) && compareSemver(probe.serverVersion, options.minVersion) < 0) {
    return { ok: false, error: `Server version ${probe.serverVersion} is older than ${options.minVersion}` };
  }
  if (
    options.cliVersion &&
    probe.serverVersion !== options.cliVersion &&
    isComparableVersion(options.cliVersion) &&
    isComparableVersion(probe.serverVersion) &&
    compareSemver(probe.serverVersion, options.cliVersion) !== 0
  ) {
    return {
      ok: false,
      error: `Server version ${probe.serverVersion} does not match CLI version ${options.cliVersion}`,
    };
  }
  if (probe.latencyMs > 6000) {
    return { ok: false, error: `Server response took ${probe.latencyMs} ms` };
  }
  return { ok: true };
}
