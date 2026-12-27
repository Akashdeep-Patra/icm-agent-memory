import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import * as vscode from 'vscode';
import {
  HARNESSES,
  STAGES,
  isStageId,
  type CliInfo,
  type IcmState,
  type LastResult,
  type McpAgentState,
  type McpInfo,
  type McpLastTest,
  type McpTargetId,
  type StageId,
  type UpdatePolicy,
  type VersionStatus,
  type ViewModel,
  type WebviewMessage,
} from '../shared/protocol';
import { DEFAULT_MCP_TOOLS, getAgent, MIN_MCP_CLI_VERSION, type AgentDef } from '../shared/agents';
import { CLI_COMPATIBLE_VERSION, EXTENSION_ID, EXTENSION_VERSION } from '../shared/version';
import { getTool, buildToolArgs } from '../shared/tools';
import { installCliBinary, latestReleaseTags } from '../core/install';
import { extensionVersionFromTag } from '../core/releases';
import { cleanVersion, evaluateVersionStatus } from '../core/versionStatus';
import { configuredCliPath, locateIcm, type LocatedCli } from '../core/locator';
import { summarizeCliFailure } from '../core/parsers';
import {
  FULL_SETUP_PROMPT_KEY,
  fullSetupConsentMessage,
  fullSetupPromptDecision,
  fullSetupStartDecision,
} from '../core/setup';
import {
  codexConfigSnippet,
  connectMcpConfig,
  currentMcpTarget,
  disconnectMcpConfig,
  getMcpTarget,
  mcpServerArgs,
  mcpServerCommand,
  parseCodexConfig,
  readMcpEntry,
  type McpTargetDef,
} from '../core/mcp';
import { probeMcpServer, type McpProbe } from '../core/mcpClient';
import { entryTrust } from '../core/mcpTrust';
import { buildConnectPlan, planToProtocol, type ConnectPlan, type PlannedFile } from '../core/connectPlan';
import { withFileLock, writeFileChecked } from '../core/fileLock';
import { expandHomePath } from '../core/paths';
import { readSharedRuleStatuses, ruleTemplate } from '../core/rules';
import { computeConnectionStates, entrySignature, type StoredTest } from '../core/connectionState';
import { evaluateProbe } from '../core/verify';
import { nodeRunner, type CliResult } from '../core/runner';
import { collectState } from '../core/state';
import type { McpProviderHandle } from './mcpProvider';
import {
  GRAPH_HTML_REL,
  LESSONS_REL,
  isFile,
  resolveWorkspaceRoot,
} from '../core/workspace';

const WS_MCP_TESTS = 'icm.mcpLastTests';
const WS_MCP_UNDO = 'icm.mcpUndo';
const WS_MCP_REMOVED = 'icm.mcpRemoved';
const GLOBAL_UPDATE_LAST_CHECK = 'icm.lastUpdateCheckAt';
const GLOBAL_UPDATE_PROMPTED = 'icm.updatePrompted';
/** Startup update checks run at most once per day. */
export const UPDATE_CHECK_INTERVAL_MS = 24 * 60 * 60 * 1000;

interface UndoFile {
  path: string;
  displayPath: string;
  before?: string;
  after: string;
  global: boolean;
  deleted?: boolean;
}

interface UndoRecord {
  at: string;
  label: string;
  files: UndoFile[];
}

function repoLockPath(root: string): string {
  return path.join(root, 'graphify-out', '.icm.lock');
}

export const INSTALL_DOCS_URL = 'https://github.com/Akashdeep-Patra/icm-agent-memory/blob/main/docs/installation.md';

export interface GraphPanelLike {
  open(root: string, mode: 'snapshot' | 'live'): Promise<void>;
  reload(): Promise<void>;
}

function emptyBase(platform: string, arch: string): IcmState {
  return {
    cli: { found: false },
    root: null,
    workspaceName: null,
    trusted: false,
    initialized: false,
    stages: STAGES.map((stage) => ({ ...stage, file: `icm/${stage.id}/CONTEXT.md`, exists: false })),
    lessons: [],
    graph: { exists: false, nodes: 0, edges: 0 },
    auto: null,
    doctor: null,
    harness: null,
    detectedAgents: [],
    activeStage: '01-problem',
    platform: { os: platform, arch },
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
}

function quoteArg(arg: string): string {
  return /^[A-Za-z0-9_./:@%+=,-]+$/.test(arg) ? arg : JSON.stringify(arg);
}

function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/** Turn a JSON tool result into one short, readable line for the result banner. */
function summarizeJsonResult(stdout: string): string | null {
  if (!stdout.startsWith('{')) return null;
  try {
    const data = JSON.parse(stdout) as Record<string, unknown>;
    if (!data || typeof data !== 'object') return null;
    if (typeof data.dry_run === 'boolean' && Array.isArray(data.saved) && Array.isArray(data.removed)) {
      const skipped = Array.isArray(data.skipped) ? data.skipped.length : 0;
      return `${data.dry_run ? 'preview' : 'run'}, trigger ${String(data.trigger ?? 'manual')}, saved ${data.saved.length}, skipped ${skipped}, removed ${data.removed.length}`;
    }
    if (typeof data.enabled === 'boolean' && data.hooks && typeof data.hooks === 'object') {
      const values = Object.values(data.hooks as Record<string, unknown>);
      const installed = values.filter((value) => value === 'installed').length;
      return `${data.enabled ? 'enabled' : 'disabled'}, lessons ${String(data.lessons ?? 0)}, hooks ${installed}/${values.length} installed`;
    }
    if (typeof data.iterations === 'number' && data.stats && typeof data.stats === 'object') {
      const stats = data.stats as Record<string, unknown>;
      return `${data.iterations} iterations, ${String(stats.nodes ?? 0)} nodes, ${String(stats.edges ?? 0)} edges`;
    }
  } catch {
    return null;
  }
  return null;
}

export class IcmController implements vscode.Disposable {
  private readonly output: vscode.OutputChannel;
  private readonly changeEmitter = new vscode.EventEmitter<ViewModel>();
  private baseState: IcmState;
  private busy: string | null = null;
  private lastResult: LastResult | null = null;
  private refreshing = false;
  private refreshQueued = false;
  private lastRefreshAt = 0;
  private readonly versionCache = new Map<string, string>();
  private refreshTimer: ReturnType<typeof setTimeout> | undefined;
  private graphPanel: GraphPanelLike | undefined;
  private mcpProvider: McpProviderHandle | undefined;
  private mcpProbeCache: { key: string; probe: McpProbe } | undefined;
  private mcpTests: Record<string, StoredTest> = {};
  private mcpUndo: UndoRecord | undefined;
  private mcpRemoved = new Set<string>();
  private pendingPlan: ConnectPlan | null = null;
  private disposed = false;
  private installInFlight = false;
  private fullSetupInFlight = false;
  private promptCheckInFlight = false;
  private updateCheckInFlight = false;
  private lastUpdateCheckAt = 0;
  private lastUpdateCheckedIso: string | undefined;
  private latestCliVersion: string | undefined;
  private latestExtensionVersion: string | undefined;
  private updateCheckError: string | undefined;

  readonly onDidChange = this.changeEmitter.event;

  constructor(private readonly context: vscode.ExtensionContext) {
    this.output = vscode.window.createOutputChannel('ICM Agent Memory');
    this.baseState = emptyBase(process.platform, process.arch);
    this.mcpTests = context.workspaceState.get<Record<string, StoredTest>>(WS_MCP_TESTS, {});
    this.mcpUndo = context.workspaceState.get<UndoRecord | undefined>(WS_MCP_UNDO, undefined);
    this.mcpRemoved = new Set(context.workspaceState.get<string[]>(WS_MCP_REMOVED, []));
    this.lastUpdateCheckAt = context.globalState.get<number>(GLOBAL_UPDATE_LAST_CHECK, 0) || 0;
  }

  dispose(): void {
    this.disposed = true;
    if (this.refreshTimer) clearTimeout(this.refreshTimer);
    this.changeEmitter.dispose();
    this.output.dispose();
  }

  get viewModel(): ViewModel {
    return { ...this.baseState, busy: this.busy, lastResult: this.lastResult, versionStatus: this.computeVersionStatus() };
  }

  private computeVersionStatus(): VersionStatus {
    return evaluateVersionStatus({
      extensionVersion: EXTENSION_VERSION,
      expectedCliVersion: CLI_COMPATIBLE_VERSION,
      minCliVersion: MIN_MCP_CLI_VERSION,
      cliFound: this.baseState.cli.found,
      cliVersion: this.baseState.cli.version,
      cliSource: this.baseState.cli.source,
      latestCliVersion: this.latestCliVersion,
      latestExtensionVersion: this.latestExtensionVersion,
      checkedAt: this.lastUpdateCheckedIso,
      error: this.updateCheckError,
    });
  }

  private updatePolicy(): UpdatePolicy {
    const value = this.config.get<string>('updatePolicy', 'prompt');
    return value === 'off' || value === 'auto' || value === 'prompt' ? value : 'prompt';
  }

  private async rememberUpdatePrompt(kind: 'extension' | 'cli', value: string): Promise<void> {
    const current = this.context.globalState.get<Record<string, string>>(GLOBAL_UPDATE_PROMPTED, {});
    if (current[kind] === value) return;
    await this.context.globalState.update(GLOBAL_UPDATE_PROMPTED, { ...current, [kind]: value });
  }

  async openExtensionPage(): Promise<void> {
    try {
      await vscode.commands.executeCommand('extension.open', EXTENSION_ID);
    } catch {
      await vscode.env.openExternal(
        vscode.Uri.parse(`https://marketplace.visualstudio.com/items?itemName=${EXTENSION_ID}`),
      );
    }
  }

  setGraphPanel(panel: GraphPanelLike): void {
    this.graphPanel = panel;
  }

  setMcpProvider(provider: McpProviderHandle): void {
    this.mcpProvider = provider;
  }

  showOutput(): void {
    this.output.show(true);
  }

  private emit(): void {
    if (this.disposed) return;
    this.changeEmitter.fire(this.viewModel);
  }

  private get config(): vscode.WorkspaceConfiguration {
    return vscode.workspace.getConfiguration('icm');
  }

  private workspaceFolders(): string[] {
    return (vscode.workspace.workspaceFolders ?? []).map((f) => f.uri.fsPath);
  }

  private activeFilePath(): string | undefined {
    return vscode.window.activeTextEditor?.document.uri.fsPath;
  }

  getRoot(): string | null {
    const resolved = resolveWorkspaceRoot({
      folders: this.workspaceFolders(),
      activeFile: this.activeFilePath(),
    });
    return resolved?.root ?? null;
  }

  workspaceName(root: string | null): string | null {
    if (!root) return null;
    return path.basename(root);
  }

  hasWorkspaceRoot(): boolean {
    return this.getRoot() !== null;
  }

  /** Only the user/machine icm.path value is used; workspace and folder values are ignored. */
  private configuredCliPath(): string {
    return configuredCliPath(this.config.inspect<string>('path'), vscode.workspace.isTrusted);
  }

  locateCli(): LocatedCli {
    const configured = this.configuredCliPath();
    return locateIcm({
      configured,
      bundledDir: path.join(this.context.extensionPath, 'bin'),
      managedDir: path.join(this.context.globalStorageUri.fsPath, 'bin'),
      envPath: process.env.PATH ?? process.env.Path ?? '',
      platform: process.platform,
      arch: process.arch,
      home: os.homedir(),
      exists: isFile,
    });
  }

  getSpawnInfo(): { binaryPath: string; root: string } | null {
    const located = this.locateCli();
    const root = this.getRoot();
    if (!located.found || !located.path || !root) return null;
    return { binaryPath: located.path, root };
  }

  /** Clear cached CLI metadata after a config change or a CLI install. */
  invalidateCliCache(): void {
    this.versionCache.clear();
  }

  /** Refresh only when the active editor points to a different project root. */
  refreshIfRootChanged(): void {
    if (this.getRoot() !== this.baseState.root) this.scheduleRefresh();
  }

  /** Re-run state collection. Coalesces overlapping requests. */
  async refresh(): Promise<void> {
    if (this.refreshing) {
      this.refreshQueued = true;
      return;
    }
    this.refreshing = true;
    try {
      do {
        this.refreshQueued = false;
        await this.refreshNow();
      } while (this.refreshQueued && !this.disposed);
    } finally {
      this.refreshing = false;
    }
  }

  scheduleRefresh(delayMs = 450): void {
    if (this.refreshTimer) clearTimeout(this.refreshTimer);
    this.refreshTimer = setTimeout(() => {
      this.refreshTimer = undefined;
      void this.refresh();
    }, delayMs);
  }

  private async refreshNow(): Promise<void> {
    const located = this.locateCli();
    const cli: CliInfo = located.found
      ? { found: true, path: located.path, source: located.source }
      : { found: false, source: located.source };
    let root = this.getRoot();
    if (root && !this.baseState.root) {
      const resolved = resolveWorkspaceRoot({ folders: this.workspaceFolders(), activeFile: this.activeFilePath() });
      root = resolved?.root ?? root;
    }
    const trusted = vscode.workspace.isTrusted;
    const knownVersion = located.found && located.path ? this.versionCache.get(located.path) : undefined;
    try {
      this.baseState = await collectState({
        root,
        workspaceName: this.workspaceName(root),
        cli,
        runner: nodeRunner,
        trusted,
        platform: process.platform,
        arch: process.arch,
        home: os.homedir(),
        env: process.env,
        extensionIds: vscode.extensions.all.map((e) => e.id),
        knownVersion,
      });
      const version = this.baseState.cli.version;
      if (version && located.path) this.versionCache.set(located.path, version);
      await this.applyMcp();
    } catch (err) {
      this.output.appendLine(`state refresh failed: ${errorMessage(err)}`);
    }
    this.mcpProvider?.refresh();
    this.lastRefreshAt = Date.now();
    this.emit();
  }

  private setResult(result: LastResult): void {
    this.lastResult = result;
    this.emit();
  }

  private setResultFromExec(label: string, res: CliResult): void {
    if (res.error && res.code === null) {
      const reason = res.timedOut ? `timed out` : res.error;
      this.setResult({ kind: 'error', text: `${label}: ${reason}` });
      return;
    }
    const raw = (res.stderr.trim() || res.stdout.trim()).trim();
    if (res.code === 0) {
      const summary = summarizeJsonResult(raw);
      const firstLine = res.stdout.split(/\r?\n/).map((l) => l.trim()).find(Boolean) ?? '';
      this.setResult({
        kind: 'success',
        text: summary ? `${label}: ${summary}` : firstLine ? `${label}: ${firstLine}` : `${label}: ok`,
        detail: raw.slice(0, 800) || undefined,
      });
      return;
    }
    if (res.code === 4) {
      this.setResult({ kind: 'info', text: `${label}: no match found in the graph.`, detail: raw.slice(0, 800) || undefined });
      return;
    }
    const detail = raw || res.error || `exit code ${res.code ?? 'unknown'}`;
    const summary = summarizeCliFailure(detail);
    this.setResult({ kind: 'error', text: `${label}: ${summary}`, detail: detail.slice(0, 800) });
  }

  private async exec(args: string[], label: string): Promise<CliResult> {
    const located = this.locateCli();
    if (!located.found || !located.path) {
      this.output.appendLine(`[${label}] icm CLI not found.`);
      return { code: null, stdout: '', stderr: '', timedOut: false, error: 'icm CLI not found' };
    }
    const root = this.getRoot();
    this.output.appendLine(`$ icm ${args.map(quoteArg).join(' ')}${root ? `  (cwd: ${root})` : ''}`);
    const res = await nodeRunner.run(located.path, args, { cwd: root ?? undefined, timeoutMs: 180_000 });
    if (res.stdout.trim()) this.output.appendLine(res.stdout.trimEnd());
    if (res.stderr.trim()) this.output.appendLine(res.stderr.trimEnd());
    if (res.error) this.output.appendLine(`error: ${res.error}`);
    this.output.appendLine(`exit: ${res.code ?? 'none'}`);
    return res;
  }

  private async withBusy<T>(label: string, fn: () => Promise<T>): Promise<T | undefined> {
    const started = Date.now();
    this.busy = label;
    this.emit();
    try {
      return await fn();
    } catch (err) {
      this.setResult({ kind: 'error', text: `${label}: ${errorMessage(err)}` });
      return undefined;
    } finally {
      this.busy = null;
      await this.refresh();
      if (Date.now() - started < 250) this.output.appendLine(`${label}: done`);
    }
  }

  private async confirm(message: string, action = 'Continue'): Promise<boolean> {
    const choice = await vscode.window.showWarningMessage(message, { modal: true }, action);
    return choice === action;
  }

  private requireRoot(): string | null {
    const root = this.getRoot();
    if (!root) {
      void vscode.window.showWarningMessage('Open a folder before you use ICM.');
      return null;
    }
    return root;
  }

  // ---------- Actions ----------

  /** Download one verified CLI binary into the extension-managed folder. */
  private async downloadCli(version: string): Promise<{ path: string; target: string; version: string }> {
    const destDir = path.join(this.context.globalStorageUri.fsPath, 'bin');
    const res = await vscode.window.withProgress(
      {
        location: vscode.ProgressLocation.Notification,
        title: 'Installing icm CLI',
        cancellable: false,
      },
      async (progress) => {
        progress.report({ message: `Downloading ${version} binary for ${process.platform}/${process.arch}` });
        return installCliBinary({
          version,
          destDir,
          platform: process.platform,
          arch: process.arch,
        });
      },
    );
    this.output.appendLine(`Installed icm ${res.version} (${res.target}) to ${res.path}`);
    this.versionCache.clear();
    this.mcpProbeCache = undefined;
    await this.refresh();
    return res;
  }

  async installCli(): Promise<void> {
    if (this.fullSetupInFlight || this.installInFlight) {
      void vscode.window.showInformationMessage('ICM setup is already running.');
      return;
    }
    this.installInFlight = true;
    try {
      await this.installCliInternal();
    } finally {
      this.installInFlight = false;
    }
  }

  private async installCliInternal(): Promise<void> {
    const located = this.locateCli();
    if (located.found) {
      void vscode.window.showInformationMessage(`icm is already available at ${located.path ?? 'PATH'}.`);
      return;
    }
    const configured = this.configuredCliPath();
    if (configured) {
      const pick = await vscode.window.showErrorMessage(
        `icm.path is "${configured}", but that file does not exist.`,
        'Open Settings',
      );
      if (pick === 'Open Settings') await vscode.commands.executeCommand('workbench.action.openSettings', 'icm.path');
      return;
    }
    const version = this.config.get<string>('releaseVersion', 'latest') || 'latest';
    try {
      const res = await this.downloadCli(version);
      if (this.baseState.cli.found) {
        const ver = this.baseState.cli.version ? ` v${this.baseState.cli.version}` : '';
        const pick = await vscode.window.showInformationMessage(`ICM CLI${ver} installed. Next: set up this repository.`, 'Set Up');
        if (pick === 'Set Up') await this.setupAll();
      } else {
        const pick = await vscode.window.showWarningMessage(
          'The binary was downloaded but did not run. Check the output for details.',
          'Show Output',
        );
        if (pick === 'Show Output') this.showOutput();
      }
    } catch (err) {
      const message = errorMessage(err);
      this.output.appendLine(`install failed: ${message}`);
      this.setResult({ kind: 'error', text: `Install failed: ${message}` });
      const pick = await vscode.window.showErrorMessage(`ICM CLI install failed: ${message}`, 'Open install docs', 'Set CLI path');
      if (pick === 'Open install docs') await vscode.env.openExternal(vscode.Uri.parse(INSTALL_DOCS_URL));
      else if (pick === 'Set CLI path') await vscode.commands.executeCommand('workbench.action.openSettings', 'icm.path');
    }
  }

  /** Download a verified CLI binary into the extension-managed folder and refresh state. */
  private async installManagedCliUpdate(
    version: string,
    title: string,
  ): Promise<{ path: string; target: string; version: string }> {
    const destDir = path.join(this.context.globalStorageUri.fsPath, 'bin');
    const res = await vscode.window.withProgress(
      {
        location: vscode.ProgressLocation.Notification,
        title,
        cancellable: false,
      },
      async (progress) => {
        progress.report({ message: `Downloading ${version} for ${process.platform}/${process.arch}` });
        return installCliBinary({
          version,
          destDir,
          platform: process.platform,
          arch: process.arch,
        });
      },
    );
    this.output.appendLine(`Updated icm ${res.version} (${res.target}) to ${res.path}`);
    this.versionCache.clear();
    this.mcpProbeCache = undefined;
    this.updateCheckError = undefined;
    await this.refresh();
    this.setResult({
      kind: 'success',
      text: `Updated icm CLI to v${cleanVersion(res.version)}`,
      detail: `Installed ${res.target} to ${res.path}.`,
    });
    return res;
  }

  /** Check for CLI and extension updates. Manual checks ignore the daily throttle. */
  async updateCli(): Promise<void> {
    await this.checkForUpdates('manual');
  }

  /** Check for updates on startup when icm.updatePolicy is prompt or auto. */
  async maybeCheckForUpdates(): Promise<void> {
    if (this.disposed || this.updateCheckInFlight) return;
    if (this.updatePolicy() === 'off') return;
    if (!this.baseState.trusted || !this.baseState.cli.found) return;
    if (this.lastUpdateCheckAt > 0 && Date.now() - this.lastUpdateCheckAt < UPDATE_CHECK_INTERVAL_MS) return;
    await this.checkForUpdates('startup');
  }

  private async checkForUpdates(mode: 'startup' | 'manual'): Promise<void> {
    if (this.updateCheckInFlight) return;
    const located = this.locateCli();
    if (!located.found || !located.path) {
      if (mode === 'manual') await this.installCli();
      return;
    }
    this.updateCheckInFlight = true;
    this.updateCheckError = undefined;
    this.lastUpdateCheckAt = Date.now();
    await this.context.globalState.update(GLOBAL_UPDATE_LAST_CHECK, this.lastUpdateCheckAt);
    try {
      const fetchUpdateTags = () => latestReleaseTags(globalThis.fetch);
      const tags =
        mode === 'manual'
          ? await vscode.window.withProgress(
              {
                location: vscode.ProgressLocation.Notification,
                title: 'Checking for ICM updates',
                cancellable: false,
              },
              fetchUpdateTags,
            )
          : await fetchUpdateTags();
      this.latestCliVersion = tags.cliTag ? cleanVersion(tags.cliTag) : undefined;
      this.latestExtensionVersion = tags.extensionTag ? extensionVersionFromTag(tags.extensionTag) : undefined;
      this.lastUpdateCheckedIso = new Date(this.lastUpdateCheckAt).toISOString();
      const status = this.computeVersionStatus();
      this.output.appendLine(
        `Update check: extension ${status.extensionVersion}, CLI ${status.cliVersion ?? 'unknown'} (expected ${status.expectedCliVersion}), ` +
          `latest CLI ${status.latestCliVersion ?? 'unknown'}, latest extension ${status.latestExtensionVersion ?? 'unknown'}`,
      );
      this.emit();
      await this.handleUpdateResult(status, mode, located);
    } catch (err) {
      const message = errorMessage(err);
      this.updateCheckError = message;
      this.output.appendLine(`update check failed: ${message}`);
      this.emit();
      if (mode === 'manual') {
        this.setResult({ kind: 'error', text: `Update check failed: ${message}` });
        const pick = await vscode.window.showErrorMessage(`ICM update check failed: ${message}`, 'Show Output');
        if (pick === 'Show Output') this.showOutput();
      }
    } finally {
      this.updateCheckInFlight = false;
    }
  }

  /** Show a non-modal update notification without blocking the update check. */
  private notifyWithActions(
    show: () => Thenable<string | undefined>,
    onPick: (pick: string | undefined) => Promise<void> | void,
  ): void {
    void Promise.resolve(show())
      .then(onPick)
      .catch((err) => {
        const message = errorMessage(err);
        this.output.appendLine(`update action failed: ${message}`);
        this.setResult({ kind: 'error', text: `Update failed: ${message}` });
      });
  }

  private async handleUpdateResult(
    status: VersionStatus,
    mode: 'startup' | 'manual',
    located: LocatedCli,
  ): Promise<void> {
    const policy = this.updatePolicy();
    const prompted = this.context.globalState.get<Record<string, string>>(GLOBAL_UPDATE_PROMPTED, {});
    const needsExtensionPrompt = status.extensionUpdateAvailable || status.relation === 'newer';
    const extensionPromptKey = status.latestExtensionVersion ?? status.cliVersion ?? 'newer';
    if (needsExtensionPrompt && (mode === 'manual' || prompted.extension !== extensionPromptKey)) {
      await this.rememberUpdatePrompt('extension', extensionPromptKey);
      let message: string;
      if (status.extensionUpdateAvailable && status.relation === 'newer') {
        message = `Extension v${status.latestExtensionVersion} is available (you have v${status.extensionVersion}). CLI v${status.cliVersion} is newer than this extension expects (v${status.expectedCliVersion}).`;
      } else if (status.extensionUpdateAvailable) {
        message = `Extension v${status.latestExtensionVersion} is available (you have v${status.extensionVersion}).`;
      } else {
        message = `CLI v${status.cliVersion} is newer than this extension expects (v${status.expectedCliVersion}). Update the extension.`;
      }
      this.notifyWithActions(
        () => vscode.window.showInformationMessage(message, 'Show Extension'),
        async (pick) => {
          if (pick === 'Show Extension') await this.openExtensionPage();
        },
      );
    }

    const target = status.cliUpdateTarget;
    const skipCliForNewer =
      status.relation === 'newer' || (status.extensionUpdateAvailable && policy === 'auto' && mode === 'startup');
    if (status.cliUpdateAvailable && target && !skipCliForNewer) {
      const targetClean = cleanVersion(target);
      const source = located.source ?? this.baseState.cli.source ?? 'auto';
      if (source === 'bundled') {
        if (mode === 'manual' || prompted.cli !== targetClean) {
          await this.rememberUpdatePrompt('cli', targetClean);
          this.notifyWithActions(
            () =>
              vscode.window.showInformationMessage(
                `The bundled CLI is v${status.cliVersion}. Update the extension to get CLI v${targetClean}.`,
                'Show Extension',
                'Open Install Docs',
              ),
            async (pick) => {
              if (pick === 'Show Extension') await this.openExtensionPage();
              else if (pick === 'Open Install Docs') await vscode.env.openExternal(vscode.Uri.parse(INSTALL_DOCS_URL));
            },
          );
        }
      } else if (source === 'config') {
        if (mode === 'manual' || prompted.cli !== targetClean) {
          await this.rememberUpdatePrompt('cli', targetClean);
          this.notifyWithActions(
            () =>
              vscode.window.showWarningMessage(
                `CLI v${status.cliVersion} is at ${located.path ?? 'icm.path'}. Update that file yourself, or clear icm.path to use the extension-managed CLI (v${targetClean} is available).`,
                'Open Settings',
                'Open Install Docs',
              ),
            async (pick) => {
              if (pick === 'Open Settings') await vscode.commands.executeCommand('workbench.action.openSettings', 'icm.path');
              else if (pick === 'Open Install Docs') await vscode.env.openExternal(vscode.Uri.parse(INSTALL_DOCS_URL));
            },
          );
        }
      } else if (policy === 'auto' && mode === 'startup') {
        const res = await this.installManagedCliUpdate(target, 'Updating icm CLI');
        void vscode.window.showInformationMessage(`Updated icm CLI to v${cleanVersion(res.version)}.`);
      } else if (mode === 'manual' || prompted.cli !== targetClean) {
        await this.rememberUpdatePrompt('cli', targetClean);
        const note =
          source === 'path' || source === 'common'
            ? 'The update installs into the extension-managed folder; your existing copy stays untouched.'
            : 'The download is checked against SHA256SUMS and installed to the extension-managed folder.';
        this.notifyWithActions(
          () =>
            vscode.window.showInformationMessage(
              `Update the icm CLI from v${status.cliVersion} to v${targetClean}? ${note}`,
              'Update',
              'Skip Version',
            ),
          async (pick) => {
            if (pick !== 'Update') return;
            const res = await this.installManagedCliUpdate(target, 'Updating icm CLI');
            void vscode.window.showInformationMessage(`Updated icm CLI to v${cleanVersion(res.version)}.`);
          },
        );
      }
    }

    if (mode === 'manual') {
      const available: string[] = [];
      if (status.cliUpdateAvailable && target) available.push(`CLI v${status.cliVersion} -> v${cleanVersion(target)}`);
      if (status.extensionUpdateAvailable) available.push(`extension v${status.extensionVersion} -> v${status.latestExtensionVersion}`);
      if (status.relation === 'newer') available.push(`CLI v${status.cliVersion} is newer than expected v${status.expectedCliVersion}`);
      if (available.length === 0) {
        const message = `ICM is up to date (extension v${status.extensionVersion}, CLI v${status.cliVersion ?? 'unknown'}).`;
        this.setResult({ kind: 'success', text: message });
        void vscode.window.showInformationMessage(message);
      } else {
        this.setResult({ kind: 'info', text: `Update check: ${available.join('; ')}.` });
      }
    }
  }

  /** Show the one-time prompt once per workspace when the CLI is missing. */
  async maybePromptFullSetup(): Promise<void> {
    if (this.disposed || this.promptCheckInFlight || this.fullSetupInFlight || this.installInFlight) return;
    const enabled = this.config.get<boolean>('promptFullSetup', true);
    const alreadyPrompted = this.context.workspaceState.get<boolean>(FULL_SETUP_PROMPT_KEY, false);
    const decision = fullSetupPromptDecision({
      trusted: this.baseState.trusted,
      enabled,
      root: this.baseState.root,
      cliFound: this.baseState.cli.found,
      cliSource: this.baseState.cli.source,
      alreadyPrompted,
      running: this.fullSetupInFlight || this.installInFlight,
    });
    if (!decision.prompt) return;
    this.promptCheckInFlight = true;
    try {
      await this.context.workspaceState.update(FULL_SETUP_PROMPT_KEY, true);
      await this.promptFullSetup();
    } catch (err) {
      this.output.appendLine(`full setup prompt failed: ${errorMessage(err)}`);
    } finally {
      this.promptCheckInFlight = false;
    }
  }

  private async pickHarness(harness?: string): Promise<string | undefined> {
    if (harness) {
      if ((HARNESSES as readonly string[]).includes(harness)) return harness;
      this.setResult({ kind: 'error', text: `Unknown harness: ${harness}` });
      return undefined;
    }
    const detected = this.baseState.detectedAgents;
    const preferred = detected[0];
    const items: (vscode.QuickPickItem & { harness: string })[] = [
      ...(preferred ? [{ label: preferred, description: 'detected in this workspace', harness: preferred }] : []),
      ...HARNESSES.filter((h) => h !== preferred).map((h) => ({
        label: h,
        description: h === 'agents' ? 'any agent that reads AGENTS.md' : undefined,
        harness: h,
      })),
    ];
    const picked = await vscode.window.showQuickPick(items, {
      placeHolder: 'Connect an agent harness (runs icm connect)',
      ignoreFocusOut: true,
    });
    return picked?.harness;
  }

  private async setupRepo(harness?: string): Promise<void> {
    const root = this.requireRoot();
    if (!root) return;
    await this.refresh();
    if (!this.baseState.initialized) {
      const ok = await this.confirm(
        `Initialize ICM in ${root}? This creates missing ICM folders, rule files, the lessons file, and auto config. Existing files are not overwritten.`,
        'Initialize',
      );
      if (!ok) return;
      await this.withBusy('Initializing ICM', async () => {
        const res = await this.exec(['init', '--harness', 'auto'], 'init');
        this.setResultFromExec('Initialized repository', res);
      });
      if (this.lastResult?.kind === 'error') {
        const pick = await vscode.window.showErrorMessage(`Setup failed: ${this.lastResult.text}`, 'Show Output');
        if (pick === 'Show Output') this.showOutput();
        return;
      }
    }
    const target = await this.pickHarness(harness);
    if (!target) return;
    await this.connectHarness(target, true);
    if (this.lastResult?.kind === 'error') return;
    await this.withBusy('Checking setup', async () => {
      const res = await this.exec(['doctor'], 'doctor');
      this.setResultFromExec('Setup check', res);
    });
    const result = this.lastResult;
    if (result?.kind === 'error') {
      const pick = await vscode.window.showErrorMessage(`ICM setup needs attention: ${result.text}`, 'Run Doctor', 'Show Output');
      if (pick === 'Run Doctor') await this.promptRunTool('doctor');
      else if (pick === 'Show Output') this.showOutput();
    } else {
      const pick = await vscode.window.showInformationMessage(
        'ICM setup is ready. Save your first lesson from the sidebar.',
        'Open Sidebar',
      );
      if (pick === 'Open Sidebar') await vscode.commands.executeCommand('icm.open');
    }
  }

  /** Ask for consent, then install the CLI and set up the repository in one path. */
  private async promptFullSetup(harness?: string): Promise<void> {
    const root = this.getRoot();
    const located = this.locateCli();
    const configured = this.configuredCliPath();
    const start = fullSetupStartDecision({
      trusted: vscode.workspace.isTrusted,
      root,
      cliFound: located.found,
      configuredMissing: Boolean(configured) && !located.found,
      running: this.fullSetupInFlight || this.installInFlight,
    });
    if (!start.ok) {
      if (start.reason === 'untrusted') void vscode.window.showWarningMessage('Trust this workspace before you use ICM.');
      else if (start.reason === 'no-folder') void vscode.window.showWarningMessage('Open a folder before you set up ICM.');
      else if (start.reason === 'invalid-config') {
        const pick = await vscode.window.showErrorMessage(
          `icm.path is "${configured}", but that file does not exist.`,
          'Open Settings',
        );
        if (pick === 'Open Settings') await vscode.commands.executeCommand('workbench.action.openSettings', 'icm.path');
      } else if (start.reason === 'running') void vscode.window.showInformationMessage('ICM setup is already running.');
      else if (start.reason === 'cli-found') await this.setupRepo(harness);
      return;
    }
    if (!root) return;
    this.fullSetupInFlight = true;
    try {
      const version = this.config.get<string>('releaseVersion', 'latest') || 'latest';
      const destDir = path.join(this.context.globalStorageUri.fsPath, 'bin');
      const answer = await vscode.window.showWarningMessage(
        fullSetupConsentMessage({
          root,
          initialized: this.baseState.initialized,
          platform: process.platform,
          arch: process.arch,
          version,
          managedDir: destDir,
        }),
        { modal: true },
        'Install and Set Up',
        'Install CLI Only',
      );
      if (answer === 'Install CLI Only') {
        await this.installCliInternal();
        return;
      }
      if (answer !== 'Install and Set Up') return;
      const target = await this.pickHarness(harness);
      if (!target) return;
      await this.runFullSetup(target, version, root);
    } finally {
      this.fullSetupInFlight = false;
    }
  }

  private async runFullSetup(target: string, version: string, root: string): Promise<void> {
    this.busy = 'Setting up ICM';
    this.emit();
    try {
      const res = await this.downloadCli(version);
      if (!this.baseState.cli.found) {
        throw new Error('The downloaded icm binary did not run. Check the output for details.');
      }
      this.output.appendLine(`Full setup: icm ${res.version} at ${res.path}`);
      if (!this.baseState.initialized) {
        const initRes = await this.exec(['init', '--harness', 'auto'], 'init');
        this.setResultFromExec('Initialized repository', initRes);
        if (initRes.code !== 0) {
          const pick = await vscode.window.showErrorMessage(
            `Setup failed: ${this.lastResult?.text ?? 'icm init failed'}`,
            'Show Output',
          );
          if (pick === 'Show Output') this.showOutput();
          return;
        }
        this.output.appendLine(`Full setup: initialized repository at ${root}`);
        await this.refresh();
      }
      const connectRes = await this.exec(['connect', target], 'connect');
      this.setResultFromExec(`Connected ${target}`, connectRes);
      if (connectRes.code !== 0) {
        const pick = await vscode.window.showErrorMessage(
          `Setup failed: ${this.lastResult?.text ?? `icm connect ${target} failed`}`,
          'Show Output',
        );
        if (pick === 'Show Output') this.showOutput();
        return;
      }
      const doctorRes = await this.exec(['doctor'], 'doctor');
      this.setResultFromExec('Setup check', doctorRes);
      if (this.lastResult?.kind === 'error') {
        const pick = await vscode.window.showErrorMessage(
          `ICM setup needs attention: ${this.lastResult.text}`,
          'Run Doctor',
          'Show Output',
        );
        if (pick === 'Run Doctor') await this.promptRunTool('doctor');
        else if (pick === 'Show Output') this.showOutput();
        return;
      }
      const ver = this.baseState.cli.version ? ` v${this.baseState.cli.version}` : '';
      const detail = this.lastResult?.detail ?? this.lastResult?.text;
      this.setResult({
        kind: 'success',
        text: `Full setup complete: icm CLI${ver} installed, repository initialized, agent ${target} connected.`,
        detail,
      });
      const pick = await vscode.window.showInformationMessage(
        'ICM full setup is ready. Save your first lesson from the sidebar.',
        'Open Sidebar',
      );
      if (pick === 'Open Sidebar') await vscode.commands.executeCommand('icm.open');
    } catch (err) {
      const message = errorMessage(err);
      this.output.appendLine(`full setup failed: ${message}`);
      this.setResult({ kind: 'error', text: `Full setup failed: ${message}` });
      const pick = await vscode.window.showErrorMessage(
        `ICM full setup failed: ${message}`,
        'Open install docs',
        'Show Output',
      );
      if (pick === 'Open install docs') await vscode.env.openExternal(vscode.Uri.parse(INSTALL_DOCS_URL));
      else if (pick === 'Show Output') this.showOutput();
    } finally {
      this.busy = null;
      await this.refresh();
    }
  }

  async setupAll(harness?: string): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      void vscode.window.showWarningMessage('Trust this workspace before you use ICM.');
      return;
    }
    const located = this.locateCli();
    if (!located.found) {
      await this.promptFullSetup(harness);
      return;
    }
    await this.setupRepo(harness);
  }

  async initRepo(harness = 'auto'): Promise<void> {
    const root = this.requireRoot();
    if (!root) return;
    const ok = await this.confirm(
      `Initialize ICM in ${root}? Existing files are not overwritten.`,
      'Initialize',
    );
    if (!ok) return;
    await this.withBusy('Initializing ICM', async () => {
      const args = ['init', '--harness', harness || 'auto'];
      const res = await this.exec(args, 'init');
      this.setResultFromExec('Initialized repository', res);
    });
  }

  async connectHarness(harness: string, skipConfirm = false): Promise<void> {
    const valid = harness === 'auto' || (HARNESSES as readonly string[]).includes(harness);
    if (!valid) {
      this.setResult({ kind: 'error', text: `Unknown harness: ${harness}` });
      return;
    }
    if (!skipConfirm) {
      const note =
        harness === 'claude'
          ? 'Connect claude? This adds missing rule files and copies SKILL.md to ~/.claude/skills/icm-guide/SKILL.md.'
          : `Connect ${harness}? This adds missing rule files and never overwrites existing files.`;
      const ok = await this.confirm(note, 'Connect');
      if (!ok) return;
    }
    await this.withBusy(`Connecting ${harness}`, async () => {
      const res = await this.exec(['connect', harness], 'connect');
      this.setResultFromExec(`Connected ${harness}`, res);
    });
  }

  async remember(text: string, stage: string, pin: boolean): Promise<CliResult | undefined> {
    const clean = text.replace(/\s+/g, ' ').trim();
    if (!clean) {
      this.setResult({ kind: 'error', text: 'Lesson text is empty.' });
      return undefined;
    }
    const args = ['remember'];
    if (pin) args.push('--pin');
    args.push(clean);
    if (stage) {
      if (!isStageId(stage)) {
        this.setResult({ kind: 'error', text: `Unknown stage: ${stage}` });
        return undefined;
      }
      args.push(stage);
    }
    let result: CliResult | undefined;
    await this.withBusy('Saving lesson', async () => {
      result = await this.exec(args, 'remember');
      this.setResultFromExec(pin ? 'Saved pinned lesson' : 'Saved lesson', result);
    });
    return result;
  }

  async promptRemember(prefill?: string): Promise<void> {
    const text = await vscode.window.showInputBox({
      title: 'ICM: Save a lesson',
      prompt: 'Lesson text. It is saved to graphify-out/memory/LESSONS.md as plain Markdown.',
      value: (prefill ?? '').replace(/\s+/g, ' ').trim().slice(0, 400),
      placeHolder: 'Run migrations before integration tests',
      ignoreFocusOut: true,
    });
    if (text === undefined) return;
    if (!text.trim()) {
      void vscode.window.showWarningMessage('Lesson text is empty. Nothing was saved.');
      return;
    }
    const stagePick = await vscode.window.showQuickPick(
      STAGES.map((s) => ({ label: s.id, description: s.title, detail: s.hint })),
      { placeHolder: 'Select the stage for this lesson', ignoreFocusOut: true },
    );
    if (!stagePick) return;
    const stage = isStageId(stagePick.label) ? stagePick.label : '05-reflection';
    const pinPick = await vscode.window.showQuickPick(
      [
        { label: 'Save normally', description: 'Subject to the lesson line cap', pin: false },
        { label: 'Save and pin', description: 'Kept during trimming', pin: true },
      ],
      { placeHolder: 'Pin this lesson?', ignoreFocusOut: true },
    );
    if (!pinPick) return;
    await this.remember(text, stage, pinPick.pin);
    if (this.lastResult?.kind === 'success') {
      const pick = await vscode.window.showInformationMessage(this.lastResult.text, 'Open Lessons');
      if (pick === 'Open Lessons') await this.openLessons();
    } else if (this.lastResult?.kind === 'error') {
      const pick = await vscode.window.showErrorMessage(this.lastResult.text, 'Show Output');
      if (pick === 'Show Output') this.showOutput();
    }
  }

  async rememberFromSelection(): Promise<void> {
    const editor = vscode.window.activeTextEditor;
    if (!editor) {
      void vscode.window.showWarningMessage('Open a file and select text first.');
      return;
    }
    const selection = editor.document.getText(editor.selection).replace(/\s+/g, ' ').trim();
    if (!selection) {
      void vscode.window.showWarningMessage('Select text first.');
      return;
    }
    await this.promptRemember(selection);
  }

  async runTool(
    toolId: string,
    values: Record<string, string> = {},
    opts: { skipConfirm?: boolean; quiet?: boolean; reloadGraph?: boolean } = {},
  ): Promise<CliResult | undefined> {
    const tool = getTool(toolId);
    if (!tool) {
      this.setResult({ kind: 'error', text: `Unknown tool: ${toolId}` });
      return undefined;
    }
    let args: string[];
    try {
      args = buildToolArgs(tool, values);
    } catch (err) {
      this.setResult({ kind: 'error', text: errorMessage(err) });
      return undefined;
    }
    if (tool.confirm && !opts.skipConfirm) {
      const ok = await this.confirm(tool.confirm);
      if (!ok) return undefined;
    }
    let result: CliResult | undefined;
    await this.withBusy(tool.title, async () => {
      result = await this.exec(args, tool.id);
      this.setResultFromExec(tool.title, result);
    });
    if (opts.reloadGraph && result?.code === 0 && this.graphPanel) {
      await this.graphPanel.reload();
    }
    if (!opts.quiet) await this.notifyResult();
    return result;
  }

  private async notifyResult(): Promise<void> {
    const result = this.lastResult;
    if (!result) return;
    if (result.kind === 'error') {
      const pick = await vscode.window.showErrorMessage(result.text, 'Show Output');
      if (pick === 'Show Output') this.showOutput();
    } else if (result.kind === 'success') {
      const pick = await vscode.window.showInformationMessage(result.text, 'Show Output');
      if (pick === 'Show Output') this.showOutput();
    } else {
      const pick = await vscode.window.showInformationMessage(result.text, 'Show Output');
      if (pick === 'Show Output') this.showOutput();
    }
  }

  async runToolWithUi(toolId: string): Promise<void> {
    const tool = getTool(toolId);
    if (!tool) return;
    if (tool.inputs.length > 0) {
      await this.promptRunTool(toolId);
      return;
    }
    await this.runTool(toolId, {}, { reloadGraph: toolId === 'graph-update' });
  }

  async promptRunTool(toolId: string): Promise<void> {
    const tool = getTool(toolId);
    if (!tool) return;
    if (toolId === 'remember') {
      await this.promptRemember();
      return;
    }
    const values: Record<string, string> = {};
    for (const input of tool.inputs) {
      if (input.kind === 'text') {
        const value = await vscode.window.showInputBox({
          title: `ICM: ${tool.title}`,
          prompt: input.label,
          placeHolder: input.placeholder,
          value: input.defaultValue ?? '',
          ignoreFocusOut: true,
        });
        if (value === undefined) return;
        values[input.key] = value;
      } else {
        const options = input.options ?? [];
        const picked = await vscode.window.showQuickPick(
          options.map((o) => ({
            label: o,
            description: input.defaultValue === o ? 'default' : undefined,
          })),
          { placeHolder: `Select ${input.label}`, ignoreFocusOut: true },
        );
        if (!picked) return;
        values[input.key] = picked.label;
      }
    }
    await this.runTool(toolId, values, { reloadGraph: toolId === 'graph-update' });
  }

  private symbolCandidate(): string {
    const editor = vscode.window.activeTextEditor;
    if (!editor) return '';
    const selected = editor.document.getText(editor.selection).trim();
    const match = /[A-Za-z_$][\w$]*/.exec(selected);
    return match ? match[0] : '';
  }

  async explainFromSelection(): Promise<void> {
    const candidate = this.symbolCandidate();
    const symbol = await vscode.window.showInputBox({
      title: 'ICM: Explain symbol in graph',
      prompt: 'Symbol name (runs icm graph explain)',
      value: candidate,
      placeHolder: 'Handler',
      ignoreFocusOut: true,
    });
    if (!symbol?.trim()) return;
    await this.runTool('graph-explain', { symbol: symbol.trim() });
  }

  async affectedFromSelection(): Promise<void> {
    const candidate = this.symbolCandidate();
    const symbol = await vscode.window.showInputBox({
      title: 'ICM: Show symbol impact',
      prompt: 'Symbol name (runs icm graph affected --depth 2)',
      value: candidate,
      placeHolder: 'Handler',
      ignoreFocusOut: true,
    });
    if (!symbol?.trim()) return;
    await this.runTool('graph-affected', { symbol: symbol.trim(), depth: '2' });
  }

  async promptOpenStage(): Promise<void> {
    const picked = await vscode.window.showQuickPick(
      this.baseState.stages.map((s) => ({
        label: s.id,
        description: s.title,
        detail: s.hint,
        stage: s.id,
      })),
      { placeHolder: 'Open a stage CONTEXT.md', ignoreFocusOut: true },
    );
    if (picked) await this.openStage(picked.stage);
  }

  async openStage(stage: string): Promise<void> {
    if (!isStageId(stage)) return;
    const root = this.requireRoot();
    if (!root) return;
    const rel = path.join('icm', stage, 'CONTEXT.md');
    if (!isFile(path.join(root, rel))) {
      const pick = await vscode.window.showWarningMessage(
        `Stage file not found: icm/${stage}/CONTEXT.md. Run ICM setup first.`,
        'Set Up',
      );
      if (pick === 'Set Up') await this.setupAll();
      return;
    }
    await this.openFileAtLine(rel, 1);
  }

  async openLessons(line?: number): Promise<void> {
    const root = this.requireRoot();
    if (!root) return;
    if (!isFile(path.join(root, LESSONS_REL))) {
      const pick = await vscode.window.showWarningMessage('No lessons file yet. Run ICM setup first.', 'Set Up');
      if (pick === 'Set Up') await this.setupAll();
      return;
    }
    await this.openFileAtLine(LESSONS_REL, line ?? 1);
  }

  async openFileAtLine(relPath: string, line: number): Promise<void> {
    const root = this.requireRoot();
    if (!root) return;
    const uri = vscode.Uri.file(path.join(root, relPath));
    try {
      const doc = await vscode.workspace.openTextDocument(uri);
      const editor = await vscode.window.showTextDocument(doc, { preview: false });
      const zero = Math.max(0, Math.min(doc.lineCount - 1, line - 1));
      const pos = new vscode.Position(zero, 0);
      editor.selection = new vscode.Selection(pos, pos);
      editor.revealRange(new vscode.Range(pos, pos), vscode.TextEditorRevealType.InCenterIfOutsideViewport);
    } catch (err) {
      void vscode.window.showErrorMessage(`Cannot open ${relPath}: ${errorMessage(err)}`);
    }
  }

  async searchLessons(): Promise<void> {
    const lessons = this.baseState.lessons;
    if (lessons.length === 0) {
      void vscode.window.showInformationMessage('No lessons saved yet.');
      return;
    }
    const picked = await vscode.window.showQuickPick(
      lessons
        .slice()
        .reverse()
        .map((lesson) => ({
          label: `${lesson.pinned ? '$(pin) ' : ''}${lesson.text}`,
          description: lesson.stage || 'no stage',
          detail: lesson.timestamp,
          line: lesson.line,
        })),
      { placeHolder: 'Search lessons', matchOnDescription: true, matchOnDetail: true },
    );
    if (picked) await this.openLessons(picked.line);
  }

  async openGraph(): Promise<void> {
    const root = this.requireRoot();
    if (!root || !this.graphPanel) return;
    await this.graphPanel.open(root, 'snapshot');
  }

  async openGraphLive(): Promise<void> {
    const root = this.requireRoot();
    if (!root || !this.graphPanel) return;
    await this.graphPanel.open(root, 'live');
  }

  async openGraphHtmlInEditor(): Promise<void> {
    const root = this.requireRoot();
    if (!root) return;
    if (!isFile(path.join(root, GRAPH_HTML_REL))) {
      void vscode.window.showWarningMessage('graph.html is not built yet. Run ICM: Update Graph.');
      return;
    }
    await vscode.window.showTextDocument(vscode.Uri.file(path.join(root, GRAPH_HTML_REL)), { preview: true });
  }

  async openSettings(): Promise<void> {
    await vscode.commands.executeCommand('workbench.action.openSettings', 'icm');
  }

  // ---------- MCP ----------

  private persistMcpState(): void {
    void this.context.workspaceState.update(WS_MCP_TESTS, this.mcpTests);
    void this.context.workspaceState.update(WS_MCP_UNDO, this.mcpUndo);
    void this.context.workspaceState.update(WS_MCP_REMOVED, Array.from(this.mcpRemoved));
  }

  private undoSummary(): McpInfo['undo'] {
    if (!this.mcpUndo) return undefined;
    return { at: this.mcpUndo.at, label: this.mcpUndo.label, files: this.mcpUndo.files.length };
  }

  /** Compute connection states, rule files, and the cached probe without writing. */
  private async applyMcp(): Promise<void> {
    const located = this.locateCli();
    const root = this.baseState.root;
    const appName = vscode.env.appName || 'VS Code';
    const currentTarget = currentMcpTarget(appName);
    const command = mcpServerCommand(located);
    const spawn = this.getSpawnInfo();
    const result = computeConnectionStates({
      root,
      home: os.homedir(),
      env: process.env,
      extensionIds: vscode.extensions.all.map((e) => e.id),
      configCommand: command,
      providerCommand: spawn?.binaryPath ?? located.path ?? null,
      cliFound: located.found,
      cliVersion: this.baseState.cli.version,
      providerSupported: this.mcpProvider?.supported ?? false,
      providerRegistered: this.mcpProvider?.registered ?? false,
      currentTarget,
      lastTests: this.mcpTests,
      removedAgents: Array.from(this.mcpRemoved),
    });
    const rules = root ? readSharedRuleStatuses(root) : [];
    const plan = this.pendingPlan ? planToProtocol(this.pendingPlan) : null;
    const mcp: McpInfo = {
      serverAvailable: Boolean(located.found && located.path),
      command,
      ideProviderSupported: this.mcpProvider?.supported ?? false,
      ideProviderRegistered: this.mcpProvider?.registered ?? false,
      ideName: appName,
      currentTarget,
      tools: [],
      probeOk: null,
      targets: result.targets,
      agents: result.agents,
      rules,
      summary: result.summary,
      plan,
      undo: this.undoSummary(),
    };
    if (located.found && located.path && root && this.baseState.trusted) {
      const args = mcpServerArgs(root);
      const key = `${located.path}|${args.join(' ')}|${this.baseState.cli.version ?? ''}`;
      let probe = this.mcpProbeCache?.key === key ? this.mcpProbeCache.probe : undefined;
      if (!probe) {
        probe = await probeMcpServer({
          command: located.path,
          args,
          cwd: root,
          env: process.env,
          timeoutMs: 6000,
          includeRecall: true,
        });
        this.mcpProbeCache = { key, probe };
      }
      mcp.probeOk = probe.ok;
      mcp.probeError = probe.error;
      mcp.probeMs = probe.latencyMs;
      mcp.recallOk = probe.recallOk;
      mcp.serverVersion = probe.serverVersion;
      mcp.tools = probe.tools.map((t) => t.name);
    } else if (!located.found) {
      mcp.probeError = 'icm CLI not found.';
    } else if (!root) {
      mcp.probeError = 'Open a folder first.';
    } else if (!this.baseState.trusted) {
      mcp.probeError = 'Trust this workspace first.';
    }
    this.baseState.mcp = mcp;
  }

  /** Test the local MCP server used by this editor. */
  async testMcp(): Promise<void> {
    const located = this.locateCli();
    if (!located.found || !located.path) {
      this.setResult({ kind: 'error', text: 'MCP server: icm CLI not found.' });
      return;
    }
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP server: trust this workspace first.' });
      return;
    }
    const root = this.getRoot();
    if (!root) {
      this.setResult({ kind: 'error', text: 'MCP server: open a folder first.' });
      return;
    }
    const args = mcpServerArgs(root);
    await this.withBusy('Testing MCP server', async () => {
      const probe = await probeMcpServer({
        command: located.path as string,
        args,
        cwd: root,
        env: process.env,
        timeoutMs: 6000,
        includeRecall: true,
      });
      this.mcpProbeCache = { key: `${located.path}|${args.join(' ')}|${this.baseState.cli.version ?? ''}`, probe };
      this.output.appendLine(
        `MCP probe: ${probe.ok ? 'ok' : 'failed'} · ${probe.latencyMs} ms · tools: ${probe.tools.map((t) => t.name).join(', ') || 'none'}${probe.error ? ` · ${probe.error}` : ''}`,
      );
      if (probe.ok) {
        const names = probe.tools.map((t) => t.name).join(', ') || 'none';
        const recall = probe.recallOk
          ? `recall_lessons ok (${probe.recallChars ?? 0} chars)`
          : `recall_lessons failed${probe.recallError ? `: ${probe.recallError}` : ''}`;
        const detail = `protocol ${probe.protocolVersion ?? 'unknown'} · server ${probe.serverName ?? 'icm'}${probe.serverVersion ? ` v${probe.serverVersion}` : ''} · ${probe.latencyMs} ms · root ${probe.workspaceRoot ?? 'not reported'}`;
        this.setResult({
          kind: 'success',
          text: `MCP server: ${probe.tools.length} tools (${names}), ${recall}`,
          detail,
        });
      } else {
        this.setResult({
          kind: 'error',
          text: `MCP server: ${probe.error ?? 'failed to start'}`,
          detail: `protocol ${probe.protocolVersion ?? 'unknown'} · ${probe.latencyMs} ms`,
        });
      }
    });
  }

  private agentById(agentId: string): AgentDef | undefined {
    return getAgent(agentId === 'vscode-project' ? 'vscode' : agentId);
  }

  private targetForAgent(agent: AgentDef): McpTargetDef | undefined {
    if (!agent.mcp) return undefined;
    return getMcpTarget(agent.mcp.id);
  }

  /** Actual command and args for one agent, read from its config or provider. */
  private agentCommand(agentId: string): { command: string; args: string[]; signature: string } | { error: string } {
    const root = this.getRoot();
    if (!root) return { error: 'Open a folder first.' };
    const located = this.locateCli();
    const agent = this.agentById(agentId);
    if (!agent || !agent.mcp) return { error: `Unknown agent: ${agentId}` };
    const target = this.targetForAgent(agent);
    if (agent.mcp.kind === 'manual') {
      const file = expandHomePath(agent.mcp.configRel, os.homedir());
      let text = '';
      try {
        text = fs.readFileSync(file, 'utf8');
      } catch {
        return { error: `${agent.title}: no config file at ${agent.mcp.configRel}.` };
      }
      const parsed = parseCodexConfig(text);
      if (!parsed.ok || !parsed.entry) return { error: `${agent.title}: ${parsed.error ?? 'no icm entry'}` };
      const trust = entryTrust({
        command: parsed.entry.command,
        args: parsed.entry.args,
        root,
        configCommand: mcpServerCommand(located),
        cliFound: located.found,
      });
      if (!trust.ok) return { error: `${agent.title}: ${trust.issue ?? 'entry does not use the selected icm CLI'}` };
      return {
        command: parsed.entry.command,
        args: parsed.entry.args,
        signature: entrySignature(parsed.entry.command, parsed.entry.args, root, this.baseState.cli.version),
      };
    }
    if (!target) return { error: `${agent.title} has no managed MCP config.` };
    const providerActive = target.providerDefault && Boolean(this.mcpProvider?.registered);
    if (providerActive) {
      const spawn = this.getSpawnInfo();
      if (!spawn) return { error: 'icm CLI not found.' };
      const args = mcpServerArgs(spawn.root);
      const trust = entryTrust({
        command: spawn.binaryPath,
        args,
        root: spawn.root,
        configCommand: spawn.binaryPath,
        cliFound: true,
      });
      if (!trust.ok) return { error: `${agent.title}: ${trust.issue ?? 'entry does not use the selected icm CLI'}` };
      return {
        command: spawn.binaryPath,
        args,
        signature: entrySignature(spawn.binaryPath, args, spawn.root, this.baseState.cli.version),
      };
    }
    const file = path.join(root, target.configRel);
    let text: string | undefined;
    try {
      text = fs.readFileSync(file, 'utf8');
    } catch {
      return { error: `${agent.title}: no MCP config file at ${target.configRel}.` };
    }
    const parsed = readMcpEntry(target, text);
    if (!parsed.ok || !parsed.entry) return { error: `${agent.title}: ${parsed.error ?? 'no icm entry'}` };
    const trust = entryTrust({
      command: parsed.entry.command,
      args: parsed.entry.args,
      root,
      configCommand: mcpServerCommand(located),
      cliFound: located.found,
    });
    if (!trust.ok) return { error: `${agent.title}: ${trust.issue ?? 'entry does not use the selected icm CLI'}` };
    return {
      command: parsed.entry.command,
      args: parsed.entry.args,
      signature: entrySignature(parsed.entry.command, parsed.entry.args, root, this.baseState.cli.version),
    };
  }

  /** Verify one agent by running the exact command from its config. */
  async testMcpAgent(agentId: string): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP test: trust this workspace first.' });
      return;
    }
    const root = this.getRoot();
    if (!root) {
      this.setResult({ kind: 'error', text: 'MCP test: open a folder first.' });
      return;
    }
    const agent = this.agentById(agentId);
    if (!agent) {
      this.setResult({ kind: 'error', text: `Unknown agent: ${agentId}` });
      return;
    }
    const resolved = this.agentCommand(agentId);
    if ('error' in resolved) {
      this.setResult({ kind: 'error', text: `MCP test: ${resolved.error}` });
      return;
    }
    await this.withBusy(`Testing ${agent.title} MCP`, async () => {
      const probe = await probeMcpServer({
        command: resolved.command,
        args: resolved.args,
        cwd: root,
        env: process.env,
        timeoutMs: 6000,
        includeRecall: true,
      });
      const verdict = evaluateProbe(probe, {
        expectedRoot: root,
        expectedTools: DEFAULT_MCP_TOOLS,
        cliVersion: this.baseState.cli.version,
        minVersion: MIN_MCP_CLI_VERSION,
      });
      const lastTest: McpLastTest = {
        ok: verdict.ok,
        at: new Date().toISOString(),
        ms: probe.latencyMs,
        serverVersion: probe.serverVersion,
        protocolVersion: probe.protocolVersion,
        tools: probe.tools.map((t) => t.name),
        recallOk: probe.recallOk,
        error: verdict.ok ? undefined : verdict.error,
      };
      this.mcpTests[`${root}|${agent.id}`] = { signature: resolved.signature, test: lastTest };
      this.persistMcpState();
      this.output.appendLine(
        `MCP ${agent.title} test: ${verdict.ok ? 'ok' : 'failed'} · ${resolved.command} ${resolved.args.join(' ')} · ${probe.latencyMs} ms${verdict.ok ? '' : ` · ${verdict.error ?? ''}`}`,
      );
      if (verdict.ok) {
        this.setResult({
          kind: 'success',
          text: `${agent.title}: MCP server verified (${probe.tools.length} tools, ${probe.latencyMs} ms).`,
          detail: `Command: ${resolved.command} ${resolved.args.join(' ')} · server v${probe.serverVersion ?? '?'} · root ${probe.workspaceRoot ?? '?'} · recall_lessons ok`,
        });
      } else {
        this.setResult({
          kind: 'error',
          text: `${agent.title}: MCP test failed: ${verdict.error ?? probe.error ?? 'unknown error'}`,
          detail: `Command: ${resolved.command} ${resolved.args.join(' ')} · ${probe.latencyMs} ms`,
        });
      }
    });
  }

  private buildMcpPlan(root: string, command: string, agentIds: string[], includeGlobal: boolean): ConnectPlan {
    const providerActive = Boolean(this.mcpProvider?.registered);
    const allowVscodeProject = agentIds.includes('vscode-project') || !providerActive;
    return buildConnectPlan({
      root,
      home: os.homedir(),
      env: process.env,
      extensionIds: vscode.extensions.all.map((e) => e.id),
      command,
      agentIds,
      includeGlobal,
      providerActive,
      allowVscodeProject,
    });
  }

  /** Build a visible plan with one checkbox per agent and a file diff. */
  async requestMcpPlan(agentIds?: string[], includeGlobal = false): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP setup: trust this workspace first.' });
      return;
    }
    const root = this.requireRoot();
    if (!root) return;
    const located = this.locateCli();
    const command = mcpServerCommand(located);
    if (!located.found || !command) {
      this.setResult({ kind: 'error', text: 'MCP setup: icm CLI not found.' });
      return;
    }
    let ids = agentIds && agentIds.length > 0 ? agentIds : [];
    if (ids.length === 0) {
      const detected = this.baseState.mcp.agents
        .filter((a) => a.evidence.length > 0 && a.canConnect !== false && a.id !== 'agents')
        .map((a) => a.id);
      ids = detected.length > 0 ? detected : this.baseState.mcp.agents.filter((a) => a.canConnect !== false && a.id !== 'agents').map((a) => a.id);
    }
    const plan = this.buildMcpPlan(root, command, ids, includeGlobal);
    this.pendingPlan = plan;
    this.baseState.mcp.plan = planToProtocol(plan);
    this.emit();
    const count = plan.files.length;
    this.setResult({
      kind: plan.errors.length > 0 ? 'error' : 'info',
      text: `MCP plan ready: ${count} file${count === 1 ? '' : 's'} to change${plan.errors.length > 0 ? `, ${plan.errors.length} problem${plan.errors.length === 1 ? '' : 's'}` : ''}.`,
      detail: plan.errors.join(' · ') || undefined,
    });
  }

  /** Open the plan for one agent instead of writing immediately. */
  async connectMcp(targetId: string): Promise<void> {
    const agent = this.agentById(targetId);
    if (!agent) {
      this.setResult({ kind: 'error', text: `Unknown MCP target: ${targetId}` });
      return;
    }
    if (agent.mcp?.kind === 'manual') {
      await this.copyCodexSnippet();
      return;
    }
    await this.requestMcpPlan([agent.id === 'vscode' ? (this.mcpProvider?.registered ? 'vscode-project' : 'vscode') : agent.id], false);
  }

  private undoFiles(files: UndoFile[], label: string): void {
    this.mcpUndo = { at: new Date().toISOString(), label, files };
    this.persistMcpState();
  }

  /** Apply the visible plan with a per-file lock and conflict check. */
  async applyMcpPlan(agentIds?: string[], includeGlobal = false): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP setup: trust this workspace first.' });
      return;
    }
    const root = this.requireRoot();
    if (!root) return;
    const located = this.locateCli();
    const command = mcpServerCommand(located);
    if (!located.found || !command) {
      this.setResult({ kind: 'error', text: 'MCP setup: icm CLI not found.' });
      return;
    }
    let plan = this.pendingPlan;
    if (plan) {
      const current = plan;
      const wanted = agentIds && agentIds.length > 0 ? Array.from(new Set(agentIds.filter((id) => id !== 'vscode-project'))) : current.selectedAgents;
      const sameAgents = wanted.length === current.selectedAgents.length && wanted.every((id) => current.selectedAgents.includes(id));
      const sameGlobal = Boolean(includeGlobal) === current.includeGlobal;
      if (!sameAgents || !sameGlobal) plan = null;
    }
    if (!plan) {
      const ids = agentIds && agentIds.length > 0 ? agentIds : this.pendingPlan?.selectedAgents ?? [];
      plan = this.buildMcpPlan(root, command, ids, includeGlobal);
    }
    if (!plan) {
      this.setResult({ kind: 'error', text: 'MCP setup: no plan selected.' });
      return;
    }
    const activePlan = plan;
    await this.withBusy('Connecting MCP agents', async () => {
      const written: UndoFile[] = [];
      const errors: string[] = [...activePlan.errors];
      for (const file of activePlan.files) {
        try {
          const lockOptions = file.global
            ? { maxAgeMs: 60_000 }
            : { lockPath: repoLockPath(root), maxAgeMs: 60_000 };
          await withFileLock(file.path, () => {
            writeFileChecked(file.path, file.after, file.before);
          }, lockOptions);
          written.push({ path: file.path, displayPath: file.displayPath, before: file.before, after: file.after, global: file.global });
          this.output.appendLine(`MCP plan wrote ${file.displayPath}`);
        } catch (err) {
          errors.push(`${file.displayPath}: ${errorMessage(err)}`);
          this.output.appendLine(`MCP plan failed ${file.displayPath}: ${errorMessage(err)}`);
        }
      }
      if (written.length > 0) {
        this.undoFiles(written, `Connect ${activePlan.selectedAgents.join(', ')}`);
        for (const id of activePlan.selectedAgents) this.mcpRemoved.delete(id);
        this.persistMcpState();
      }
      this.pendingPlan = null;
      this.baseState.mcp.plan = null;
      if (errors.length > 0 && written.length > 0) {
        this.setResult({
          kind: 'error',
          text: `MCP setup partial: ${written.length} file${written.length === 1 ? '' : 's'} written, ${errors.length} failed.`,
          detail: errors.join(' · '),
        });
      } else if (errors.length > 0) {
        this.setResult({ kind: 'error', text: `MCP setup failed: ${errors[0]}`, detail: errors.join(' · ') });
      } else if (written.length === 0) {
        this.setResult({ kind: 'info', text: 'MCP setup: no file changes needed.' });
      } else {
        this.setResult({
          kind: 'success',
          text: `Connected ${activePlan.selectedAgents.join(', ')}: ${written.length} file${written.length === 1 ? '' : 's'} written.`,
          detail: written.map((w) => w.displayPath).join(', '),
        });
      }
    });
  }

  async cancelMcpPlan(): Promise<void> {
    this.pendingPlan = null;
    this.baseState.mcp.plan = null;
    this.emit();
  }

  /** Undo the last connect or remove action, only if files still match. */
  async undoMcp(): Promise<void> {
    if (!this.mcpUndo) {
      this.setResult({ kind: 'info', text: 'MCP setup: nothing to undo.' });
      return;
    }
    const root = this.requireRoot();
    if (!root) return;
    const record = this.mcpUndo;
    await this.withBusy('Undoing MCP change', async () => {
      const errors: string[] = [];
      const restored: UndoFile[] = [];
      for (const file of [...record.files].reverse()) {
        try {
          const lockOptions = file.global
            ? { maxAgeMs: 60_000 }
            : { lockPath: repoLockPath(root), maxAgeMs: 60_000 };
          await withFileLock(file.path, () => {
            let current: string | undefined;
            try {
              current = fs.readFileSync(file.path, 'utf8');
            } catch {
              current = undefined;
            }
            if (file.deleted) {
              if (current !== undefined) throw new Error('file was recreated; not reverted');
              if (file.before !== undefined) {
                fs.mkdirSync(path.dirname(file.path), { recursive: true });
                fs.writeFileSync(file.path, file.before, 'utf8');
              }
            } else {
              if (current !== file.after) {
                throw new Error('file changed after the action; not reverted');
              }
              if (file.before === undefined) {
                fs.rmSync(file.path, { force: true });
              } else {
                writeFileChecked(file.path, file.before, file.after);
              }
            }
          }, lockOptions);
          restored.push(file);
        } catch (err) {
          errors.push(`${file.displayPath}: ${errorMessage(err)}`);
        }
      }
      if (errors.length === 0) this.mcpUndo = undefined;
      else if (restored.length > 0) {
        // Keep only files that failed, so a retry does not revert twice.
        const failed = new Set(errors.map((e) => e.split(':')[0]));
        this.mcpUndo = { ...record, files: record.files.filter((f) => failed.has(f.displayPath)) };
      }
      this.persistMcpState();
      if (errors.length > 0) {
        this.setResult({
          kind: 'error',
          text: `MCP undo partial: ${restored.length} file${restored.length === 1 ? '' : 's'} restored, ${errors.length} skipped.`,
          detail: errors.join(' · '),
        });
      } else {
        this.setResult({ kind: 'success', text: `Undid: ${record.label} (${restored.length} file${restored.length === 1 ? '' : 's'} restored).` });
      }
    });
  }

  private async removeOwnedGlobalArtifacts(agent: AgentDef): Promise<{ removed: string[]; kept: string[]; errors: string[] }> {
    const removed: string[] = [];
    const kept: string[] = [];
    const errors: string[] = [];
    for (const artifact of agent.globalArtifacts ?? []) {
      const file = expandHomePath(artifact.path, os.homedir());
      try {
        const content = fs.readFileSync(file, 'utf8');
        const template = ruleTemplate(artifact.asset);
        if (template !== undefined && content === template) {
          await withFileLock(file, () => {
            const current = fs.readFileSync(file, 'utf8');
            if (current !== template) throw new Error('file changed; kept custom content');
            fs.rmSync(file, { force: true });
          }, { maxAgeMs: 60_000 });
          removed.push(artifact.path);
        } else {
          kept.push(`${artifact.path} (custom content kept)`);
        }
      } catch (err) {
        if ((err as NodeJS.ErrnoException).code !== 'ENOENT') errors.push(`${artifact.path}: ${errorMessage(err)}`);
      }
    }
    return { removed, kept, errors };
  }

  private async writeMissingRules(agent: AgentDef, root: string): Promise<{ written: string[]; errors: string[] }> {
    const written: string[] = [];
    const errors: string[] = [];
    for (const rel of agent.rules) {
      if (rel === 'AGENTS.md' && agent.id === 'vscode') continue;
      const file = path.join(root, rel);
      if (isFile(file)) continue;
      const template = ruleTemplate(rel);
      if (template === undefined) continue;
      try {
        await withFileLock(file, () => {
          writeFileChecked(file, template, undefined);
        }, { lockPath: repoLockPath(root), maxAgeMs: 60_000 });
        written.push(rel);
      } catch (err) {
        errors.push(`${rel}: ${errorMessage(err)}`);
      }
    }
    return { written, errors };
  }

  private async repairAgentInternal(agentId: string, root: string, located: LocatedCli): Promise<{ actions: string[]; errors: string[] }> {
    const actions: string[] = [];
    const errors: string[] = [];
    const agent = this.agentById(agentId);
    if (!agent) return { actions, errors: [`Unknown agent: ${agentId}`] };
    if (!agent.mcp) return { actions, errors: [`${agent.title} has no managed MCP config.`] };
    if (agent.mcp.kind === 'manual') {
      return { actions, errors: [`${agent.title}: config is manual. Copy the Codex snippet and update ~/.codex/config.toml.`] };
    }
    const command = mcpServerCommand(located);
    if (!located.found || !command) return { actions, errors: ['icm CLI not found.'] };
    const target = this.targetForAgent(agent);
    if (!target) return { actions, errors: [`${agent.title}: unknown MCP target.`] };
    const file = path.join(root, target.configRel);
    const providerActive = target.providerDefault && Boolean(this.mcpProvider?.registered);
    let existing: string | undefined;
    try {
      existing = fs.readFileSync(file, 'utf8');
    } catch {
      existing = undefined;
    }
    if (providerActive) {
      if (existing !== undefined) {
        const parsed = readMcpEntry(target, existing);
        if (parsed.ok || !parsed.missing) {
          const result = disconnectMcpConfig(target, existing);
          if (!result.ok) {
            errors.push(`${target.configRel}: ${result.error ?? 'cannot remove duplicate entry'}`);
          } else if (result.changed) {
            try {
              await withFileLock(file, () => writeFileChecked(file, result.content ?? '', existing), { lockPath: repoLockPath(root), maxAgeMs: 60_000 });
              actions.push(`removed duplicate ${target.configRel} entry (provider is active)`);
            } catch (err) {
              errors.push(`${target.configRel}: ${errorMessage(err)}`);
            }
          }
        }
      }
    } else {
      const result = connectMcpConfig(target, existing, command, root);
      if (!result.ok) {
        errors.push(`${target.configRel}: ${result.error ?? 'cannot update config'}`);
      } else if (result.changed) {
        try {
          await withFileLock(file, () => writeFileChecked(file, result.content ?? '', existing), { lockPath: repoLockPath(root), maxAgeMs: 60_000 });
          actions.push(`${existing === undefined ? 'created' : 'updated'} ${target.configRel}`);
        } catch (err) {
          errors.push(`${target.configRel}: ${errorMessage(err)}`);
        }
      }
    }
    const rules = await this.writeMissingRules(agent, root);
    for (const rel of rules.written) actions.push(`wrote ${rel}`);
    errors.push(...rules.errors);
    delete this.mcpTests[`${root}|${agent.id}`];
    this.persistMcpState();
    return { actions, errors };
  }

  /** Repair one agent: stale path, missing --root, duplicate VS Code entry, missing rules. */
  async repairMcpAgent(agentId: string): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP repair: trust this workspace first.' });
      return;
    }
    const root = this.requireRoot();
    if (!root) return;
    const located = this.locateCli();
    const agent = this.agentById(agentId);
    await this.withBusy(`Repairing ${agent?.title ?? agentId} MCP`, async () => {
      const res = await this.repairAgentInternal(agentId, root, located);
      if (res.errors.length > 0) {
        this.setResult({
          kind: res.actions.length > 0 ? 'error' : 'error',
          text: `MCP repair${res.actions.length > 0 ? ' partial' : ''}: ${res.actions.length} action${res.actions.length === 1 ? '' : 's'}, ${res.errors.length} failed.`,
          detail: [...res.actions, ...res.errors].join(' · '),
        });
      } else if (res.actions.length === 0) {
        this.setResult({ kind: 'info', text: `${agent?.title ?? agentId}: nothing to repair.` });
      } else {
        this.setResult({ kind: 'success', text: `Repaired ${agent?.title ?? agentId}: ${res.actions.join(', ')}.` });
      }
    });
  }

  /** Repair all agents that need attention. */
  async repairAllMcp(): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP repair: trust this workspace first.' });
      return;
    }
    const root = this.requireRoot();
    if (!root) return;
    const located = this.locateCli();
    const targets = this.baseState.mcp.agents.filter((a) => a.state === 'needs-attention' && !a.manual);
    await this.withBusy('Repairing all MCP connections', async () => {
      const actions: string[] = [];
      const errors: string[] = [];
      for (const row of targets) {
        const res = await this.repairAgentInternal(row.id, root, located);
        actions.push(...res.actions.map((a) => `${row.title}: ${a}`));
        errors.push(...res.errors.map((e) => `${row.title}: ${e}`));
      }
      if (targets.length === 0) {
        this.setResult({ kind: 'info', text: 'MCP repair: no agent needs attention.' });
      } else if (errors.length > 0) {
        this.setResult({
          kind: 'error',
          text: `MCP repair partial: ${actions.length} action${actions.length === 1 ? '' : 's'}, ${errors.length} failed.`,
          detail: [...actions, ...errors].join(' · '),
        });
      } else {
        this.setResult({ kind: 'success', text: `Repaired ${targets.length} connection${targets.length === 1 ? '' : 's'}.`, detail: actions.join(' · ') });
      }
    });
  }

  /** Copy a ready-to-paste Codex TOML snippet. Never writes global config. */
  async copyCodexSnippet(): Promise<void> {
    const root = this.requireRoot();
    if (!root) return;
    const located = this.locateCli();
    const command = mcpServerCommand(located);
    if (!located.found || !command) {
      this.setResult({ kind: 'error', text: 'Codex snippet: icm CLI not found.' });
      return;
    }
    const snippet = codexConfigSnippet(command, root);
    await vscode.env.clipboard.writeText(snippet);
    this.setResult({
      kind: 'success',
      text: 'Codex snippet copied to the clipboard.',
      detail: snippet.trim(),
    });
  }

  /** Remove only ICM-owned entries and rule/skill copies that still match ICM. */
  async disconnectMcp(targetId: string): Promise<void> {
    const agent = this.agentById(targetId);
    if (!agent) {
      this.setResult({ kind: 'error', text: `Unknown MCP target: ${targetId}` });
      return;
    }
    if (agent.mcp?.kind === 'manual') {
      this.setResult({ kind: 'error', text: `${agent.title}: config is manual. Edit ~/.codex/config.toml yourself.` });
      return;
    }
    const target = this.targetForAgent(agent);
    if (!target) {
      this.setResult({ kind: 'error', text: `${agent.title}: no managed MCP config.` });
      return;
    }
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP setup: trust this workspace first.' });
      return;
    }
    const root = this.requireRoot();
    if (!root) return;
    await this.withBusy(`Removing ${agent.title} MCP`, async () => {
      const file = path.join(root, target.configRel);
      const removedFiles: UndoFile[] = [];
      const errors: string[] = [];
      let backupContent: string | undefined;
      if (isFile(file)) {
        let existing: string;
        try {
          existing = fs.readFileSync(file, 'utf8');
        } catch (err) {
          this.setResult({ kind: 'error', text: `MCP setup: cannot read ${target.configRel}: ${errorMessage(err)}` });
          return;
        }
        const res = disconnectMcpConfig(target, existing);
        if (!res.ok) {
          this.setResult({ kind: 'error', text: `MCP setup: ${target.configRel}: ${res.error ?? 'cannot update config'}` });
          return;
        }
        if (res.changed) {
          backupContent = res.content;
          try {
            await withFileLock(file, () => writeFileChecked(file, res.content ?? '', existing), { lockPath: repoLockPath(root), maxAgeMs: 60_000 });
            removedFiles.push({ path: file, displayPath: target.configRel, before: existing, after: res.content ?? '', global: false });
            this.output.appendLine(`MCP config updated: removed icm from ${target.configRel}`);
          } catch (err) {
            errors.push(`${target.configRel}: ${errorMessage(err)}`);
          }
        }
      }
      const globalResult = await this.removeOwnedGlobalArtifacts(agent);
      for (const artifact of agent.globalArtifacts ?? []) {
        if (!globalResult.removed.includes(artifact.path)) continue;
        removedFiles.push({
          path: expandHomePath(artifact.path, os.homedir()),
          displayPath: artifact.path,
          before: ruleTemplate(artifact.asset) ?? '',
          after: '',
          global: true,
          deleted: true,
        });
      }
      errors.push(...globalResult.errors);
      if (removedFiles.length > 0) {
        this.undoFiles(removedFiles, `Remove ${agent.title}`);
        this.mcpRemoved.add(agent.id);
        this.persistMcpState();
      }
      if (errors.length > 0) {
        this.setResult({
          kind: removedFiles.length > 0 ? 'error' : 'error',
          text: `Removed ICM from ${agent.title}${removedFiles.length > 0 ? ' partially' : ''}: ${errors.length} failed.`,
          detail: errors.join(' · '),
        });
      } else if (removedFiles.length === 0 && globalResult.kept.length === 0) {
        this.setResult({ kind: 'info', text: `${agent.title}: no ICM entry or owned rule copy was found.` });
      } else {
        const keptDetail = globalResult.kept.length > 0 ? `Kept custom files: ${globalResult.kept.join(', ')}` : undefined;
        this.setResult({
          kind: 'success',
          text: `Removed ICM from ${agent.title}: ${removedFiles.length + globalResult.removed.length} item${removedFiles.length + globalResult.removed.length === 1 ? '' : 's'}.`,
          detail: keptDetail ?? (backupContent !== undefined ? `Only the server entry "icm" was removed from ${target.configRel}. Other servers, comments, and settings are unchanged.` : undefined),
        });
      }
    });
  }

  async openMcpConfig(targetId: string): Promise<void> {
    const agent = this.agentById(targetId);
    if (!agent?.mcp) return;
    const root = this.requireRoot();
    if (!root) return;
    if (agent.mcp.kind === 'manual') {
      const file = expandHomePath(agent.mcp.configRel, os.homedir());
      if (!isFile(file)) {
        void vscode.window.showWarningMessage(`No Codex config yet at ${agent.mcp.configRel}. Copy the snippet first.`);
        return;
      }
      await vscode.window.showTextDocument(vscode.Uri.file(file), { preview: true });
      return;
    }
    const target = this.targetForAgent(agent);
    if (!target) return;
    if (!isFile(path.join(root, target.configRel))) {
      void vscode.window.showWarningMessage(`No MCP config file yet for ${agent.title}. Connect it first.`);
      return;
    }
    await this.openFileAtLine(target.configRel, 1);
  }

  async promptConnectMcp(): Promise<void> {
    if (!this.baseState.trusted) {
      void vscode.window.showWarningMessage('Trust this workspace before you use ICM.');
      return;
    }
    const targets = this.baseState.mcp.agents.filter((a) => a.canConnect !== false && a.id !== 'agents');
    if (targets.length === 0) {
      void vscode.window.showWarningMessage('Open a folder before you connect an MCP client.');
      return;
    }
    const picked = await vscode.window.showQuickPick(
      targets.map((a) => ({
        label: a.title,
        description: `${a.configPath ?? ''} · ${a.stateLabel}`.trim(),
        detail: a.evidence.length > 0 ? a.evidence.join(' · ') : 'No external evidence found',
        agent: a.id,
      })),
      { placeHolder: 'Choose an agent to plan and preview the connection', ignoreFocusOut: true },
    );
    if (picked) await this.connectMcp(picked.agent);
  }

  async promptDisconnectMcp(): Promise<void> {
    const targets = this.baseState.mcp.agents.filter((a) => a.canRemove || (a.artifacts.some((x) => x.createdByIcm && x.requiresOptIn)));
    if (targets.length === 0) {
      void vscode.window.showInformationMessage('No ICM MCP entry or owned rule copy is present.');
      return;
    }
    const picked = await vscode.window.showQuickPick(
      targets.map((a) => ({ label: a.title, description: `${a.configPath ?? ''} · ${a.stateLabel}`.trim(), agent: a.id })),
      { placeHolder: 'Remove ICM entries for one agent', ignoreFocusOut: true },
    );
    if (picked) await this.disconnectMcp(picked.agent);
  }

  /** Refresh state for an explicit user action and show a confirmation. */
  async refreshFromUser(): Promise<void> {
    await this.refresh();
    this.setResult({ kind: 'success', text: 'State refreshed.' });
  }

  /** Force a new MCP probe and refresh the editor provider. */
  async refreshMcp(): Promise<void> {
    this.mcpProbeCache = undefined;
    await this.refresh();
    const probe = this.baseState.mcp.probeOk;
    const registered = this.baseState.mcp.ideProviderRegistered;
    this.setResult({
      kind: probe === true || registered ? 'success' : 'info',
      text: `MCP connection refreshed: server ${probe === true ? 'ready' : probe === false ? 'failed' : 'not tested'}, editor provider ${registered ? 'registered' : 'not registered'}.`,
    });
  }

  /** Handle one message from the React sidebar. */
  async handleMessage(msg: WebviewMessage): Promise<void> {
    try {
      switch (msg.type) {
        case 'ready':
          // The provider may send a state right after activation refreshed it.
          // Skip the extra CLI round trip when the data is fresh, but always
          // send the current state: the webview may load after the first post.
          if (Date.now() - this.lastRefreshAt > 800) await this.refresh();
          else this.emit();
          break;
        case 'refresh':
          await this.refreshFromUser();
          break;
        case 'installCli':
          await this.installCli();
          break;
        case 'fullSetup':
          await this.promptFullSetup();
          break;
        case 'setupAll':
          await this.setupAll(msg.harness);
          break;
        case 'init':
          await this.initRepo(msg.harness);
          break;
        case 'connect':
          await this.connectHarness(msg.harness);
          break;
        case 'openStage':
          await this.openStage(msg.stage);
          break;
        case 'openLessons':
          await this.openLessons(msg.line);
          break;
        case 'remember':
          await this.remember(msg.text, msg.stage, msg.pin);
          break;
        case 'runTool':
          await this.runTool(msg.tool, msg.args ?? {}, { quiet: true, reloadGraph: msg.tool === 'graph-update' });
          break;
        case 'openGraph':
          await this.openGraph();
          break;
        case 'openGraphLive':
          await this.openGraphLive();
          break;
        case 'updateGraph':
          await this.runTool('graph-update', {}, { quiet: true, reloadGraph: true });
          break;
        case 'updateCli':
        case 'checkUpdates':
          await this.updateCli();
          break;
        case 'openExtension':
          await this.openExtensionPage();
          break;
        case 'mcpTest':
          await this.testMcp();
          break;
        case 'mcpConnect':
          await this.connectMcp(msg.target);
          break;
        case 'mcpDisconnect':
          await this.disconnectMcp(msg.target);
          break;
        case 'mcpOpenConfig':
          await this.openMcpConfig(msg.target);
          break;
        case 'mcpRefresh':
          await this.refreshMcp();
          break;
        case 'mcpTestAgent':
          await this.testMcpAgent(msg.agent);
          break;
        case 'mcpPlan':
          await this.requestMcpPlan(msg.agents, msg.includeGlobal ?? false);
          break;
        case 'mcpApplyPlan':
          await this.applyMcpPlan(msg.agents, msg.includeGlobal ?? false);
          break;
        case 'mcpCancelPlan':
          await this.cancelMcpPlan();
          break;
        case 'mcpUndo':
          await this.undoMcp();
          break;
        case 'mcpRepairAgent':
          await this.repairMcpAgent(msg.agent);
          break;
        case 'mcpRepairAll':
          await this.repairAllMcp();
          break;
        case 'mcpCopyCodexSnippet':
          await this.copyCodexSnippet();
          break;
        case 'openSettings':
          await this.openSettings();
          break;
        default: {
          const never: never = msg;
          this.output.appendLine(`unknown message: ${JSON.stringify(never)}`);
        }
      }
    } catch (err) {
      const message = errorMessage(err);
      this.output.appendLine(`message failed: ${message}`);
      this.setResult({ kind: 'error', text: message });
    }
  }
}
