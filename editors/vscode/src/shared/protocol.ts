export type StageId =
  | '01-problem'
  | '02-planning'
  | '03-implementation'
  | '04-testing'
  | '05-reflection';

export interface StageDef {
  id: StageId;
  title: string;
  hint: string;
}

export const STAGES: StageDef[] = [
  { id: '01-problem', title: 'Problem', hint: 'Goal, constraints, starting point' },
  { id: '02-planning', title: 'Planning', hint: 'Approach, steps, trade-offs' },
  { id: '03-implementation', title: 'Implementation', hint: 'Code structure and decisions' },
  { id: '04-testing', title: 'Testing', hint: 'Test strategy and verification' },
  { id: '05-reflection', title: 'Reflection', hint: 'What worked, improvements, lessons learned' },
];

export const STAGE_IDS: StageId[] = STAGES.map((s) => s.id);

export const HARNESSES = ['claude', 'cursor', 'codex', 'gemini', 'vscode', 'agents'] as const;
export type Harness = (typeof HARNESSES)[number];

export function isStageId(value: string): value is StageId {
  return (STAGE_IDS as string[]).includes(value);
}

export type CliSource = 'config' | 'bundled' | 'managed' | 'path' | 'common' | null;

export type UpdatePolicy = 'off' | 'prompt' | 'auto';

export type CliVersionRelation = 'missing' | 'unknown' | 'match' | 'older' | 'newer';

export interface VersionStatus {
  extensionVersion: string;
  /** CLI release this extension was tested with; newer CLIs are still compatible. */
  testedCliVersion: string;
  minCliVersion: string;
  cliVersion?: string;
  latestCliVersion?: string;
  latestExtensionVersion?: string;
  cliFound: boolean;
  relation: CliVersionRelation;
  incompatible: boolean;
  cliUpdateAvailable: boolean;
  cliUpdateTarget?: string;
  extensionUpdateAvailable: boolean;
  canAutoUpdateCli: boolean;
  messages: string[];
  checkedAt?: string;
  error?: string;
}

export interface CliInfo {
  found: boolean;
  path?: string;
  source?: CliSource;
  version?: string;
}

export interface Lesson {
  line: number;
  timestamp: string;
  stage: string;
  pinned: boolean;
  text: string;
}

export interface DoctorCheck {
  status: 'ok' | 'fail' | 'info' | 'other';
  label: string;
}

export interface DoctorResult {
  ok: boolean;
  checks: DoctorCheck[];
  raw: string;
}

export interface GraphInfo {
  exists: boolean;
  nodes: number;
  edges: number;
  updatedAt?: string;
}

export interface AutoInfo {
  enabled: boolean;
  memoryEnabled: boolean;
  cleanupEnabled: boolean;
  maxLines: number;
  decayDays: number;
}

export interface StageState extends StageDef {
  file: string;
  exists: boolean;
  updatedAt?: string;
}

export type McpTargetId = 'vscode' | 'cursor' | 'claude' | 'gemini';

export type ConnectionState =
  | 'available'
  | 'configured'
  | 'verified'
  | 'needs-attention'
  | 'not-present'
  | 'removed';

export interface McpArtifactState {
  id: string;
  title: string;
  path: string;
  exists: boolean;
  createdByIcm: boolean;
  custom: boolean;
  requiresOptIn: boolean;
}

export interface McpLastTest {
  ok: boolean;
  at: string;
  ms?: number;
  serverVersion?: string;
  protocolVersion?: string;
  tools?: string[];
  recallOk?: boolean;
  error?: string;
}

export interface McpAgentState {
  id: string;
  title: string;
  state: ConnectionState;
  stateLabel: string;
  evidence: string[];
  artifacts: McpArtifactState[];
  configPath?: string;
  configActive?: boolean;
  configured: boolean;
  providerActive?: boolean;
  providerSupported?: boolean;
  command?: string;
  args?: string[];
  issue?: string;
  fix?: string;
  lastTest?: McpLastTest;
  canConnect?: boolean;
  canRemove?: boolean;
  manual?: boolean;
}

export interface McpRuleState {
  path: string;
  exists: boolean;
  createdByIcm: boolean;
  custom: boolean;
}

export interface McpPlanAgent {
  id: string;
  title: string;
  evidence: string[];
  requiresGlobalOptIn?: boolean;
  selected?: boolean;
}

export interface McpPlanFile {
  path: string;
  displayPath: string;
  agentId: string;
  global: boolean;
  requiresOptIn: boolean;
  action: 'create' | 'update' | 'unchanged' | 'remove';
  diff: string;
  error?: string;
}

export interface McpPlan {
  agents: McpPlanAgent[];
  selectedAgents: string[];
  includeGlobal: boolean;
  files: McpPlanFile[];
  warnings?: string[];
  errors: string[];
}

export interface McpUndoInfo {
  at: string;
  label: string;
  files: number;
}

/** Legacy target shape kept for compatibility with older callers. */
export interface McpTargetState {
  id: McpTargetId;
  title: string;
  configPath: string;
  connected: boolean;
  currentIde: boolean;
  detected: boolean;
}

export interface McpInfo {
  serverAvailable: boolean;
  command: string | null;
  ideProviderSupported: boolean;
  ideProviderRegistered: boolean;
  ideName: string;
  currentTarget: McpTargetId;
  tools: string[];
  probeOk: boolean | null;
  probeError?: string;
  probeMs?: number;
  recallOk?: boolean;
  serverVersion?: string;
  targets: McpTargetState[];
  agents: McpAgentState[];
  rules: McpRuleState[];
  summary: { configured: number; verified: number; needsAttention: number };
  plan: McpPlan | null;
  undo?: McpUndoInfo;
}

export interface LastResult {
  kind: 'info' | 'success' | 'error';
  text: string;
  detail?: string;
}

export interface IcmState {
  cli: CliInfo;
  root: string | null;
  workspaceName: string | null;
  trusted: boolean;
  initialized: boolean;
  stages: StageState[];
  lessons: Lesson[];
  graph: GraphInfo;
  auto: AutoInfo | null;
  doctor: DoctorResult | null;
  harness: string | null;
  detectedAgents: string[];
  activeStage: StageId | null;
  platform: { os: string; arch: string };
  mcp: McpInfo;
}

export interface ViewModel extends IcmState {
  busy: string | null;
  lastResult: LastResult | null;
  versionStatus: VersionStatus;
}

export type WebviewMessage =
  | { type: 'ready' }
  | { type: 'refresh' }
  | { type: 'installCli' }
  | { type: 'fullSetup' }
  | { type: 'setupAll'; harness?: string }
  | { type: 'init'; harness?: string }
  | { type: 'connect'; harness: string }
  | { type: 'openStage'; stage: StageId }
  | { type: 'openLessons'; line?: number }
  | { type: 'remember'; text: string; stage: string; pin: boolean }
  | { type: 'runTool'; tool: string; args?: Record<string, string> }
  | { type: 'openGraph' }
  | { type: 'openGraphLive' }
  | { type: 'updateGraph' }
  | { type: 'updateCli' }
  | { type: 'checkUpdates' }
  | { type: 'openExtension' }
  | { type: 'mcpTest' }
  | { type: 'mcpConnect'; target: McpTargetId }
  | { type: 'mcpDisconnect'; target: string }
  | { type: 'mcpOpenConfig'; target: string }
  | { type: 'mcpRefresh' }
  | { type: 'mcpTestAgent'; agent: string }
  | { type: 'mcpPlan'; agents: string[]; includeGlobal?: boolean }
  | { type: 'mcpApplyPlan'; agents?: string[]; includeGlobal?: boolean }
  | { type: 'mcpCancelPlan' }
  | { type: 'mcpUndo' }
  | { type: 'mcpRepairAgent'; agent: string }
  | { type: 'mcpRepairAll' }
  | { type: 'mcpCopyCodexSnippet' }
  | { type: 'showOutput' }
  | { type: 'openSettings' };

export interface StageContentMessage {
  type: 'stageContent';
  stage: StageId;
  content: string;
  error?: string;
}

export type ExtensionMessage =
  | { type: 'state'; state: ViewModel }
  | StageContentMessage;
