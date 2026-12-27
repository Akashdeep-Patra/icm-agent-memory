import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  STAGES,
  STAGE_IDS,
  isStageId,
  type AutoInfo,
  type GraphInfo,
  type Lesson,
  type StageState,
} from '../shared/protocol';
import { AGENTS } from '../shared/agents';
import { parseLessons, safeJsonParse } from './parsers';

export const LESSONS_REL = path.join('graphify-out', 'memory', 'LESSONS.md');
export const GRAPH_JSON_REL = path.join('graphify-out', 'graph.json');
export const GRAPH_HTML_REL = path.join('graphify-out', 'graph.html');
export const AUTO_JSON_REL = path.join('icm', 'auto.json');

export function isDirectory(p: string): boolean {
  try {
    return fs.statSync(p).isDirectory();
  } catch {
    return false;
  }
}

export function isFile(p: string): boolean {
  try {
    return fs.statSync(p).isFile();
  } catch {
    return false;
  }
}

export function fileMtimeIso(p: string): string | undefined {
  try {
    return fs.statSync(p).mtime.toISOString();
  } catch {
    return undefined;
  }
}

/** Walk up from startDir until a folder contains an "icm" directory. */
export function findIcmRoot(startDir: string, maxDepth = 40): string | null {
  let dir = path.resolve(startDir);
  for (let i = 0; i < maxDepth; i++) {
    if (isDirectory(path.join(dir, 'icm'))) return dir;
    const parent = path.dirname(dir);
    if (parent === dir) break;
    dir = parent;
  }
  return null;
}

/** An ICM repository is initialized when stage 01 exists. */
export function isInitialized(root: string): boolean {
  return isFile(path.join(root, 'icm', '01-problem', 'CONTEXT.md'));
}

export interface ResolvedWorkspace {
  root: string;
  initialized: boolean;
}

/**
 * Pick the project root from workspace folders and the active file.
 * Preference: ICM root above the active file, then an initialized folder,
 * then the folder that contains the active file, then the first folder.
 */
export function resolveWorkspaceRoot(opts: { folders: string[]; activeFile?: string }): ResolvedWorkspace | null {
  const folders = opts.folders.filter(Boolean);
  if (opts.activeFile) {
    const found = findIcmRoot(path.dirname(opts.activeFile));
    if (found) return { root: found, initialized: true };
  }
  for (const folder of folders) {
    if (isDirectory(path.join(folder, 'icm'))) return { root: folder, initialized: isInitialized(folder) };
  }
  if (folders.length > 0) return { root: folders[0] as string, initialized: false };
  if (opts.activeFile) return { root: path.dirname(opts.activeFile), initialized: false };
  return null;
}

export function readStages(root: string): StageState[] {
  return STAGES.map((stage) => {
    const rel = `icm/${stage.id}/CONTEXT.md`;
    const file = path.join(root, 'icm', stage.id, 'CONTEXT.md');
    const exists = isFile(file);
    return {
      ...stage,
      file: rel,
      exists,
      updatedAt: exists ? fileMtimeIso(file) : undefined,
    };
  });
}

export function readLessons(root: string): Lesson[] {
  try {
    const text = fs.readFileSync(path.join(root, LESSONS_REL), 'utf8');
    return parseLessons(text);
  } catch {
    return [];
  }
}

export function readAuto(root: string): AutoInfo | null {
  try {
    const text = fs.readFileSync(path.join(root, AUTO_JSON_REL), 'utf8');
    const data = safeJsonParse<Record<string, unknown>>(text);
    if (!data || typeof data !== 'object') return null;
    const memory = (data.memory ?? {}) as Record<string, unknown>;
    const cleanup = (data.cleanup ?? {}) as Record<string, unknown>;
    const maxLines = Number(memory.max_lines);
    const decayDays = Number(memory.decay_days);
    return {
      enabled: data.enabled !== false,
      memoryEnabled: memory.enabled !== false,
      cleanupEnabled: cleanup.enabled !== false,
      maxLines: Number.isFinite(maxLines) && maxLines > 0 ? maxLines : 100,
      decayDays: Number.isFinite(decayDays) && decayDays > 0 ? decayDays : 0,
    };
  } catch {
    return null;
  }
}

export function readGraph(root: string): GraphInfo {
  const file = path.join(root, GRAPH_JSON_REL);
  const exists = isFile(file);
  return {
    exists,
    nodes: 0,
    edges: 0,
    updatedAt: exists ? fileMtimeIso(file) : undefined,
  };
}

export function activeStageFrom(lessons: Lesson[]): (typeof STAGE_IDS)[number] {
  for (let i = lessons.length - 1; i >= 0; i--) {
    const stage = lessons[i]?.stage ?? '';
    if (isStageId(stage)) return stage;
  }
  return '01-problem';
}

export interface DetectAgentsInput {
  root?: string;
  home?: string;
  env?: NodeJS.ProcessEnv;
  extensionIds?: string[];
}

export interface AgentEvidence {
  id: string;
  harness: string;
  evidence: string[];
}

/**
 * Collect external evidence for each adapter from the shared registry.
 * Files created by ICM (CLAUDE.md, GEMINI.md, .cursor/rules, AGENTS.md,
 * .github/copilot-instructions.md) are never used as evidence.
 */
export function detectAgentEvidence(input: DetectAgentsInput): AgentEvidence[] {
  const root = input.root;
  const home = input.home ?? os.homedir();
  const env = input.env ?? process.env;
  const ids = (input.extensionIds ?? []).map((id) => id.toLowerCase());
  const term = (env.TERM_PROGRAM ?? '').toLowerCase();
  const results: AgentEvidence[] = [];
  for (const agent of AGENTS) {
    const evidence: string[] = [];
    for (const name of agent.evidence.envAny) {
      if (env[name]) evidence.push(`${name} is set`);
    }
    for (const program of agent.evidence.termProgram) {
      if (term === program.toLowerCase()) evidence.push(`TERM_PROGRAM=${program}`);
    }
    for (const needle of agent.evidence.extensions) {
      const match = ids.find((id) => id === needle.toLowerCase() || id.includes(needle.toLowerCase()));
      if (match) {
        const label = needle.toLowerCase().includes('copilot') ? 'VS Code Copilot extension installed' : `${match} extension installed`;
        if (!evidence.includes(label)) evidence.push(label);
      }
    }
    for (const dir of agent.evidence.homeDirs) {
      if (isDirectory(path.join(home, dir))) evidence.push(`~/${dir} exists`);
    }
    if (root) {
      for (const dir of agent.evidence.repoDirs) {
        if (isDirectory(path.join(root, dir))) evidence.push(`${dir}/ exists in this folder`);
      }
    }
    results.push({ id: agent.id, harness: agent.harness, evidence });
  }
  return results;
}

/** Detected harness names based only on external evidence. */
export function detectAgents(input: DetectAgentsInput): string[] {
  const detected: string[] = [];
  for (const item of detectAgentEvidence(input)) {
    if (item.evidence.length > 0 && !detected.includes(item.harness)) detected.push(item.harness);
  }
  return detected;
}

/** Write a small file atomically by renaming a temporary sibling into place. */
export function atomicWriteFileSync(file: string, content: string): void {
  const dir = path.dirname(file);
  fs.mkdirSync(dir, { recursive: true });
  const tmp = path.join(dir, `.${path.basename(file)}.icm-tmp-${process.pid}-${Date.now()}`);
  try {
    fs.writeFileSync(tmp, content, 'utf8');
    fs.renameSync(tmp, file);
  } catch (err) {
    try {
      fs.rmSync(tmp, { force: true });
    } catch {
      // best effort cleanup
    }
    throw err;
  }
}

/** Read a stage CONTEXT.md file. Returns null when missing. */
export function readStageContent(root: string, stage: string): string | null {
  if (!isStageId(stage)) return null;
  try {
    return fs.readFileSync(path.join(root, 'icm', stage, 'CONTEXT.md'), 'utf8');
  } catch {
    return null;
  }
}
