import fs from 'node:fs';
import path from 'node:path';
import icmRules from '../../../../ICM_RULES.md';
import agentsMd from '../../../../AGENTS.md';
import claudeMd from '../../../../CLAUDE.md';
import geminiMd from '../../../../GEMINI.md';
import skillMd from '../../../../SKILL.md';
import harnessesMd from '../../../../HARNESSES.md';
import cursorRule from '../../../../.cursor/rules/icm-agent-memory.mdc';
import copilotRule from '../../../../.github/copilot-instructions.md';
import { SHARED_RULES } from '../shared/agents';
import type { McpArtifactState, McpRuleState } from '../shared/protocol';
import { expandHomePath } from './paths';

const RULE_ASSETS: Record<string, string> = {
  'ICM_RULES.md': icmRules,
  'AGENTS.md': agentsMd,
  'CLAUDE.md': claudeMd,
  'GEMINI.md': geminiMd,
  'SKILL.md': skillMd,
  'HARNESSES.md': harnessesMd,
  '.cursor/rules/icm-agent-memory.mdc': cursorRule,
  '.github/copilot-instructions.md': copilotRule,
};

export function ruleTemplate(rel: string): string | undefined {
  return RULE_ASSETS[rel];
}

export function readRuleStatus(root: string, rel: string): McpRuleState {
  const file = path.join(root, rel);
  let exists = false;
  let content = '';
  try {
    content = fs.readFileSync(file, 'utf8');
    exists = true;
  } catch {
    // missing
  }
  const template = ruleTemplate(rel);
  const createdByIcm = exists && template !== undefined && content === template;
  return {
    path: rel,
    exists,
    createdByIcm,
    custom: exists && !createdByIcm,
  };
}

export function readSharedRuleStatuses(root: string): McpRuleState[] {
  return SHARED_RULES.map((rel) => readRuleStatus(root, rel));
}

/** Global artifact state for an adapter (for example the Claude skill). */
export function globalArtifactState(
  home: string,
  def: { id: string; title: string; path: string; asset: string; requiresOptIn: boolean },
): McpArtifactState {
  const file = expandHomePath(def.path, home);
  let exists = false;
  let content = '';
  try {
    content = fs.readFileSync(file, 'utf8');
    exists = true;
  } catch {
    // missing
  }
  const template = ruleTemplate(def.asset);
  const createdByIcm = exists && template !== undefined && content === template;
  return {
    id: def.id,
    title: def.title,
    path: def.path,
    exists,
    createdByIcm,
    custom: exists && !createdByIcm,
    requiresOptIn: def.requiresOptIn,
  };
}
