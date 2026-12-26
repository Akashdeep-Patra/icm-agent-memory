import { STAGES } from './protocol';

export type ToolGroup = 'workflow' | 'memory' | 'graph' | 'automation' | 'maintenance';

export interface ToolInput {
  key: string;
  label: string;
  placeholder?: string;
  required?: boolean;
  kind: 'text' | 'stage' | 'harness' | 'format' | 'pin' | 'trigger' | 'choice';
  options?: string[];
  defaultValue?: string;
}

export interface ToolDef {
  id: string;
  title: string;
  description: string;
  group: ToolGroup;
  inputs: ToolInput[];
  confirm?: string;
  /** Build CLI arguments (without the binary). Throws a ToolInputError when input is invalid. */
  build(values: Record<string, string>): string[];
}

export class ToolInputError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ToolInputError';
  }
}

const STAGE_OPTIONS = STAGES.map((s) => s.id);
const HARNESS_OPTIONS = ['auto', 'claude', 'cursor', 'codex', 'gemini', 'vscode', 'agents'];
const FORMAT_OPTIONS = ['html', 'callflow-html', 'svg', 'graphml', 'neo4j', 'falkordb', 'wiki', 'obsidian', 'json'];
const TRIGGER_OPTIONS = ['manual', 'post-commit', 'post-merge', 'pre-push'];

function need(values: Record<string, string>, key: string, label: string): string {
  const value = (values[key] ?? '').trim();
  if (!value) throw new ToolInputError(`${label} is required.`);
  return value;
}

function optional(values: Record<string, string>, key: string): string {
  return (values[key] ?? '').trim();
}

/** Reject any option value that is not in the documented list (blocks argument injection). */
function choice(value: string, options: string[], label: string): string {
  if (!options.includes(value)) {
    throw new ToolInputError(`${label} must be one of: ${options.join(', ')}.`);
  }
  return value;
}

/** Accept only a whole number inside a safe range. */
function wholeNumber(value: string, label: string, min = 0, max = 1_000_000): string {
  if (!/^\d{1,9}$/.test(value)) throw new ToolInputError(`${label} must be a whole number.`);
  const n = Number(value);
  if (!Number.isSafeInteger(n) || n < min || n > max) {
    throw new ToolInputError(`${label} must be between ${min} and ${max}.`);
  }
  return String(n);
}

const stageInput: ToolInput = { key: 'stage', label: 'Stage', kind: 'stage', options: STAGE_OPTIONS, defaultValue: '05-reflection' };
const harnessInput: ToolInput = { key: 'harness', label: 'Agent harness', kind: 'harness', options: HARNESS_OPTIONS, defaultValue: 'auto' };

export const TOOLS: ToolDef[] = [
  // Workflow
  {
    id: 'session',
    title: 'Session brief',
    description: 'Run icm session: harness, rule file, recent lessons, and stages.',
    group: 'workflow',
    inputs: [],
    build: () => ['session'],
  },
  {
    id: 'recall',
    title: 'Recall lessons',
    description: 'Print the full lessons file.',
    group: 'memory',
    inputs: [],
    build: () => ['recall'],
  },
  {
    id: 'guide',
    title: 'Guided workflow',
    description: 'Run icm guide: save two stage lessons and run configured cleanup.',
    group: 'workflow',
    inputs: [],
    confirm: 'icm guide saves two lessons and runs cleanup using cleanup.patterns from icm/auto.json. Continue?',
    build: () => ['guide'],
  },
  {
    id: 'remember',
    title: 'Save a lesson',
    description: 'Append a lesson to LESSONS.md with icm remember.',
    group: 'memory',
    inputs: [
      { key: 'text', label: 'Lesson text', placeholder: 'Run migrations before integration tests', required: true, kind: 'text' },
      stageInput,
      { key: 'pin', label: 'Keep during trimming', kind: 'pin', options: ['no', 'yes'], defaultValue: 'no' },
    ],
    build: (v) => {
      const text = need(v, 'text', 'Lesson text');
      const stage = optional(v, 'stage');
      const pin = choice(optional(v, 'pin') || 'no', ['no', 'yes'], 'Keep during trimming');
      const args = ['remember'];
      if (pin === 'yes') args.push('--pin');
      args.push(text);
      if (stage) args.push(choice(stage, STAGE_OPTIONS, 'Stage'));
      return args;
    },
  },
  // Graph
  {
    id: 'graph-update',
    title: 'Update graph',
    description: 'Build graph.json, GRAPH_REPORT.md, and graph.html.',
    group: 'graph',
    inputs: [],
    build: () => ['graph', 'update', '.'],
  },
  {
    id: 'graph-query',
    title: 'Query graph',
    description: 'Search the graph with a token budget.',
    group: 'graph',
    inputs: [
      { key: 'query', label: 'Question', placeholder: 'where is authentication handled', required: true, kind: 'text' },
      { key: 'budget', label: 'Token budget', placeholder: '600', kind: 'text', defaultValue: '600' },
    ],
    build: (v) => {
      const query = need(v, 'query', 'Question');
      const budget = optional(v, 'budget');
      const args = ['graph', 'query'];
      if (budget) args.push('--budget', wholeNumber(budget, 'Token budget', 1));
      // "--" keeps a question that starts with a dash from being read as a flag.
      args.push('--', query);
      return args;
    },
  },
  {
    id: 'graph-explain',
    title: 'Explain symbol',
    description: 'Show incoming and outgoing edges for one symbol.',
    group: 'graph',
    inputs: [{ key: 'symbol', label: 'Symbol', placeholder: 'Handler', required: true, kind: 'text' }],
    build: (v) => ['graph', 'explain', '--', need(v, 'symbol', 'Symbol')],
  },
  {
    id: 'graph-affected',
    title: 'Show impact',
    description: 'Find dependents of a symbol.',
    group: 'graph',
    inputs: [
      { key: 'symbol', label: 'Symbol', placeholder: 'Handler', required: true, kind: 'text' },
      { key: 'depth', label: 'Depth', placeholder: '2', kind: 'text', defaultValue: '2' },
    ],
    build: (v) => {
      const args = ['graph', 'affected'];
      const depth = optional(v, 'depth');
      if (depth) args.push('--depth', wholeNumber(depth, 'Depth', 0, 20));
      args.push('--', need(v, 'symbol', 'Symbol'));
      return args;
    },
  },
  {
    id: 'graph-path',
    title: 'Shortest path',
    description: 'Print the shortest path between two symbols.',
    group: 'graph',
    inputs: [
      { key: 'from', label: 'From symbol', placeholder: 'main', required: true, kind: 'text' },
      { key: 'to', label: 'To symbol', placeholder: 'Handler', required: true, kind: 'text' },
    ],
    build: (v) => ['graph', 'path', '--', need(v, 'from', 'From symbol'), need(v, 'to', 'To symbol')],
  },
  {
    id: 'graph-god-nodes',
    title: 'Top connected nodes',
    description: 'List the most connected nodes.',
    group: 'graph',
    inputs: [{ key: 'limit', label: 'Limit', placeholder: '15', kind: 'text', defaultValue: '15' }],
    build: (v) => {
      const args = ['graph', 'god-nodes'];
      const limit = optional(v, 'limit');
      if (limit) args.push('--limit', wholeNumber(limit, 'Limit', 1, 1000));
      return args;
    },
  },
  {
    id: 'graph-status',
    title: 'Graph status',
    description: 'Show the graph file location and counts.',
    group: 'graph',
    inputs: [],
    build: () => ['graph', 'status'],
  },
  {
    id: 'graph-tree',
    title: 'Graph tree',
    description: 'Print a compact hierarchy of the graph.',
    group: 'graph',
    inputs: [],
    build: () => ['graph', 'tree'],
  },
  {
    id: 'graph-export',
    title: 'Export graph',
    description: 'Export the graph to a file format.',
    group: 'graph',
    inputs: [
      { key: 'format', label: 'Format', kind: 'format', options: FORMAT_OPTIONS, defaultValue: 'html', required: true },
      { key: 'out', label: 'Output path (optional)', placeholder: 'graphify-out/export.html', kind: 'text' },
    ],
    build: (v) => {
      const format = choice(need(v, 'format', 'Format'), FORMAT_OPTIONS, 'Format');
      const args = ['graph', 'export', format];
      const out = optional(v, 'out');
      if (out) args.push('--out', out);
      return args;
    },
  },
  {
    id: 'graph-cluster-only',
    title: 'Recompute groups',
    description: 'Cluster the existing graph and rewrite outputs.',
    group: 'graph',
    inputs: [],
    build: () => ['graph', 'cluster-only', '.'],
  },
  {
    id: 'graph-label',
    title: 'Label groups',
    description: 'Assign readable community labels.',
    group: 'graph',
    inputs: [],
    build: () => ['graph', 'label', '.'],
  },
  {
    id: 'graph-benchmark',
    title: 'Graph benchmark',
    description: 'Measure graph load, query, explain, path, and export speed.',
    group: 'graph',
    inputs: [],
    build: () => ['graph', 'benchmark', '--json'],
  },
  // Automation
  {
    id: 'auto-status',
    title: 'Automation status',
    description: 'Show enabled state, config, hooks, lesson count, and audit log.',
    group: 'automation',
    inputs: [],
    build: () => ['auto', 'status', '--json'],
  },
  {
    id: 'auto-run-dry',
    title: 'Preview automatic run',
    description: 'Predict saved lessons and removals without changing files.',
    group: 'automation',
    inputs: [],
    build: () => ['auto', 'run', '--dry-run', '--json'],
  },
  {
    id: 'auto-enable',
    title: 'Enable automation',
    description: 'Set enabled to true in icm/auto.json.',
    group: 'automation',
    inputs: [],
    build: () => ['auto', 'enable'],
  },
  {
    id: 'auto-disable',
    title: 'Disable automation',
    description: 'Set enabled to false in icm/auto.json.',
    group: 'automation',
    inputs: [],
    build: () => ['auto', 'disable'],
  },
  {
    id: 'hook-install',
    title: 'Install git hooks',
    description: 'Install managed post-commit, post-merge, or pre-push hooks.',
    group: 'automation',
    inputs: [],
    confirm: 'Install the managed git hooks selected in icm/auto.json? A foreign hook is never overwritten.',
    build: () => ['hook', 'install'],
  },
  {
    id: 'hook-uninstall',
    title: 'Uninstall git hooks',
    description: 'Remove only the managed icm block from git hooks.',
    group: 'automation',
    inputs: [],
    build: () => ['hook', 'uninstall'],
  },
  // Maintenance
  {
    id: 'status',
    title: 'Status',
    description: 'Show project root, harness, version, graph, and lesson count.',
    group: 'maintenance',
    inputs: [],
    build: () => ['status'],
  },
  {
    id: 'doctor',
    title: 'Doctor',
    description: 'Check setup and guardrails.',
    group: 'maintenance',
    inputs: [],
    build: () => ['doctor'],
  },
  {
    id: 'detect',
    title: 'Detect harness',
    description: 'Print the detected agent harness.',
    group: 'maintenance',
    inputs: [],
    build: () => ['detect'],
  },
  {
    id: 'clean',
    title: 'Clean artifacts',
    description: 'Remove only artifacts selected by cleanup.patterns.',
    group: 'maintenance',
    inputs: [],
    confirm:
      'Remove only artifacts selected by cleanup.patterns in icm/auto.json? The command never touches .git, icm/, memory files, or tracked files.',
    build: () => ['clean'],
  },
  {
    id: 'init',
    title: 'Initialize repository',
    description: 'Create missing ICM folders, rule files, lessons file, and auto config.',
    group: 'workflow',
    inputs: [harnessInput],
    confirm: 'Create ICM files in this repository? Existing files are never overwritten.',
    build: (v) => {
      const harness = choice(optional(v, 'harness') || 'auto', HARNESS_OPTIONS, 'Agent harness');
      return ['init', '--harness', harness];
    },
  },
  {
    id: 'connect',
    title: 'Connect agent',
    description: 'Add missing rule files for one agent. claude also copies SKILL.md to ~/.claude/skills; vscode adds AGENTS.md and .github/copilot-instructions.md.',
    group: 'workflow',
    inputs: [harnessInput],
    confirm: 'Add missing rule files for the selected agent? For claude, icm connect also writes ~/.claude/skills/icm-guide/SKILL.md. For vscode, it adds .github/copilot-instructions.md.',
    build: (v) => ['connect', choice(optional(v, 'harness') || 'auto', HARNESS_OPTIONS, 'Agent harness')],
  },
  {
    id: 'version',
    title: 'CLI version',
    description: 'Print the icm version.',
    group: 'maintenance',
    inputs: [],
    build: () => ['version'],
  },
  {
    id: 'mcp-info',
    title: 'MCP server info',
    description: 'Show icm mcp usage. The server is optional and local (stdio).',
    group: 'maintenance',
    inputs: [],
    build: () => ['mcp', '--help'],
  },
  {
    id: 'auto-trigger',
    title: 'Run automation now',
    description: 'Run icm auto run for one trigger and show the JSON result.',
    group: 'automation',
    inputs: [{ key: 'trigger', label: 'Trigger', kind: 'trigger', options: TRIGGER_OPTIONS, defaultValue: 'manual' }],
    build: (v) => ['auto', 'run', '--trigger', choice(optional(v, 'trigger') || 'manual', TRIGGER_OPTIONS, 'Trigger'), '--json'],
  },
];

const byId = new Map(TOOLS.map((t) => [t.id, t]));

export function getTool(id: string): ToolDef | undefined {
  return byId.get(id);
}

export function buildToolArgs(tool: ToolDef, values: Record<string, string>): string[] {
  for (const input of tool.inputs) {
    if (input.required && !(values[input.key] ?? '').trim()) {
      throw new ToolInputError(`${input.label} is required.`);
    }
  }
  return tool.build(values);
}

export const TOOL_GROUPS: { id: ToolGroup; title: string }[] = [
  { id: 'workflow', title: 'Workflow' },
  { id: 'memory', title: 'Memory' },
  { id: 'graph', title: 'Graph' },
  { id: 'automation', title: 'Automation' },
  { id: 'maintenance', title: 'Maintenance' },
];
