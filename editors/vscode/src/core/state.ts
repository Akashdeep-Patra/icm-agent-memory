import os from 'node:os';
import {
  STAGES,
  type CliInfo,
  type DoctorResult,
  type IcmState,
  type Lesson,
  type StageState,
} from '../shared/protocol';
import {
  parseDetect,
  parseDoctor,
  parseStatus,
  parseVersion,
} from './parsers';
import type { Runner } from './runner';
import {
  activeStageFrom,
  detectAgents,
  isDirectory,
  isInitialized,
  readAuto,
  readGraph,
  readLessons,
  readStages,
} from './workspace';

export interface CollectInput {
  root: string | null;
  workspaceName?: string | null;
  cli: CliInfo;
  runner: Runner;
  trusted: boolean;
  platform: string;
  arch: string;
  home?: string;
  env?: NodeJS.ProcessEnv;
  extensionIds?: string[];
  now?: Date;
  timeoutMs?: number;
  /** Version already known for this binary path. Skips the version CLI call. */
  knownVersion?: string;
}

function emptyStages(): StageState[] {
  return STAGES.map((stage) => ({ ...stage, file: `icm/${stage.id}/CONTEXT.md`, exists: false }));
}

/**
 * Build the complete view state from files plus a few read-only CLI calls.
 * This never writes anything. All commands run with the project root as cwd.
 */
export async function collectState(input: CollectInput): Promise<IcmState> {
  const { root, runner, cli } = input;
  const base: IcmState = {
    cli: { ...cli },
    root,
    workspaceName: input.workspaceName ?? null,
    trusted: input.trusted,
    initialized: false,
    stages: emptyStages(),
    lessons: [],
    graph: { exists: false, nodes: 0, edges: 0 },
    auto: null,
    doctor: null,
    harness: null,
    detectedAgents: [],
    activeStage: '01-problem',
    platform: { os: input.platform, arch: input.arch },
    mcp: {
      serverAvailable: false,
      command: null,
      ideProviderSupported: false,
      ideProviderRegistered: false,
      ideName: '',
      currentTarget: 'vscode',
      tools: [],
      probeOk: null,
      targets: [],
      agents: [],
      rules: [],
      summary: { configured: 0, verified: 0, needsAttention: 0 },
      plan: null,
    },
  };

  if (!root || !isDirectory(root)) {
    base.detectedAgents = detectAgents({
      home: input.home,
      env: input.env,
      extensionIds: input.extensionIds,
    });
    return base;
  }

  base.initialized = isInitialized(root);
  base.stages = readStages(root);
  base.lessons = readLessons(root);
  base.auto = readAuto(root);
  base.graph = readGraph(root);
  base.activeStage = activeStageFrom(base.lessons);
  base.detectedAgents = detectAgents({
    root,
    home: input.home,
    env: input.env,
    extensionIds: input.extensionIds,
  });

  if (!cli.found || !cli.path) return base;

  const cwd = root;
  const timeout = input.timeoutMs ?? 6000;
  const versionPromise = input.knownVersion
    ? Promise.resolve(null)
    : runner.run(cli.path, ['version'], { cwd, timeoutMs: Math.min(timeout, 4000) });
  const [versionRes, statusRes, doctorRes] = await Promise.all([
    versionPromise,
    runner.run(cli.path, ['status'], { cwd, timeoutMs: timeout }),
    runner.run(cli.path, ['doctor'], { cwd, timeoutMs: timeout }),
  ]);

  const version = versionRes && versionRes.code === 0 ? parseVersion(versionRes.stdout) : null;
  base.cli.version = version ?? input.knownVersion ?? cli.version;

  if (statusRes.code === 0) {
    const parsed = parseStatus(statusRes.stdout);
    if (parsed.harness) base.harness = parsed.harness;
    if (parsed.graphBuilt || base.graph.exists) {
      base.graph = {
        ...base.graph,
        exists: base.graph.exists || parsed.graphBuilt,
        nodes: parsed.nodes,
        edges: parsed.edges,
      };
    }
  }

  // status already reports the harness. Only spend a detect process when
  // status gave no answer at all.
  if (!base.harness) {
    const detectRes = await runner.run(cli.path, ['detect'], { cwd, timeoutMs: Math.min(timeout, 3000) });
    if (detectRes.code === 0) {
      const detected = parseDetect(detectRes.stdout);
      if (detected) base.harness = detected;
    }
  }
  if (!base.harness) base.harness = 'unknown';

  if (doctorRes.code === 0 || doctorRes.code === 1) {
    const doctor: DoctorResult = parseDoctor(doctorRes.stdout);
    base.doctor = doctor;
    // A doctor failure for rule files or other checks does not mean the repo
    // is uninitialized. Only missing ICM stage folders clear initialized.
    if (
      !doctor.ok &&
      doctor.checks.some((check) => check.status === 'fail' && check.label.startsWith('ICM folders exist'))
    ) {
      base.initialized = false;
    }
  }

  // Keep lesson count authoritative from the file, but mark initialized when
  // doctor confirms the folders exist even if stage 01 is missing a heading.
  if (base.doctor?.ok) base.initialized = true;

  return base;
}

export function defaultHome(): string {
  return os.homedir();
}

export function countUnpinned(lessons: Lesson[]): number {
  return lessons.filter((l) => !l.pinned).length;
}
