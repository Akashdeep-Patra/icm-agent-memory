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
  type McpInfo,
  type McpTargetId,
  type McpTargetState,
  type StageId,
  type ViewModel,
  type WebviewMessage,
} from '../shared/protocol';
import { getTool, buildToolArgs } from '../shared/tools';
import { checkForCliUpdate, installCliBinary } from '../core/install';
import { locateIcm, type LocatedCli } from '../core/locator';
import {
  MCP_TARGETS,
  connectMcpConfig,
  currentMcpTarget,
  disconnectMcpConfig,
  getMcpTarget,
  isMcpConnected,
  mcpServerCommand,
} from '../core/mcp';
import { probeMcpServer, type McpProbe } from '../core/mcpClient';
import { nodeRunner, type CliResult } from '../core/runner';
import { collectState } from '../core/state';
import type { McpProviderHandle } from './mcpProvider';
import {
  GRAPH_HTML_REL,
  LESSONS_REL,
  atomicWriteFileSync,
  isFile,
  resolveWorkspaceRoot,
} from '../core/workspace';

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
  private disposed = false;

  readonly onDidChange = this.changeEmitter.event;

  constructor(private readonly context: vscode.ExtensionContext) {
    this.output = vscode.window.createOutputChannel('ICM Agent Memory');
    this.baseState = emptyBase(process.platform, process.arch);
  }

  dispose(): void {
    this.disposed = true;
    if (this.refreshTimer) clearTimeout(this.refreshTimer);
    this.changeEmitter.dispose();
    this.output.dispose();
  }

  get viewModel(): ViewModel {
    return { ...this.baseState, busy: this.busy, lastResult: this.lastResult };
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

  locateCli(): LocatedCli {
    const configured = vscode.workspace.isTrusted ? this.config.get<string>('path', '') : '';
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
    this.setResult({ kind: 'error', text: `${label}: ${detail.split(/\r?\n/)[0] ?? detail}`, detail: detail.slice(0, 800) });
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

  async installCli(): Promise<void> {
    const located = this.locateCli();
    if (located.found) {
      void vscode.window.showInformationMessage(`icm is already available at ${located.path ?? 'PATH'}.`);
      return;
    }
    const configured = vscode.workspace.isTrusted ? this.config.get<string>('path', '').trim() : '';
    if (configured) {
      const pick = await vscode.window.showErrorMessage(
        `icm.path is "${configured}", but that file does not exist.`,
        'Open Settings',
      );
      if (pick === 'Open Settings') await vscode.commands.executeCommand('workbench.action.openSettings', 'icm.path');
      return;
    }
    const version = this.config.get<string>('releaseVersion', 'latest') || 'latest';
    const destDir = path.join(this.context.globalStorageUri.fsPath, 'bin');
    try {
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
      await this.refresh();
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

  /** Check GitHub Releases for a newer stable CLI and install it into the managed folder. */
  async updateCli(): Promise<void> {
    const located = this.locateCli();
    if (!located.found || !located.path) {
      await this.installCli();
      return;
    }
    if (located.source === 'bundled') {
      void vscode.window.showInformationMessage(
        'The icm CLI in use is bundled with this extension. Update the extension (Extensions view: Update, or Install Another Version) to get a newer icm.',
      );
      return;
    }
    if (located.source === 'config') {
      void vscode.window.showInformationMessage(
        `icm.path points to ${located.path}. Update that file with your own install method, or clear icm.path to use the extension-managed copy.`,
      );
      return;
    }
    const current = this.baseState.cli.version ?? '';
    try {
      const check = await vscode.window.withProgress(
        {
          location: vscode.ProgressLocation.Notification,
          title: 'Checking for icm CLI updates',
          cancellable: false,
        },
        async () => checkForCliUpdate(current, globalThis.fetch),
      );
      if (!check.updateAvailable) {
        void vscode.window.showInformationMessage(`icm CLI is up to date (${current || check.latest}).`);
        this.output.appendLine(`CLI update check: current ${current || 'unknown'}, latest ${check.latestTag}`);
        return;
      }
      const ok = await this.confirm(
        `Update the icm CLI from ${current || 'the current build'} to ${check.latest}? The download is checked against SHA256SUMS and installed to the extension-managed folder.`,
        'Update',
      );
      if (!ok) return;
      const destDir = path.join(this.context.globalStorageUri.fsPath, 'bin');
      const res = await vscode.window.withProgress(
        {
          location: vscode.ProgressLocation.Notification,
          title: 'Updating icm CLI',
          cancellable: false,
        },
        async (progress) => {
          progress.report({ message: `Downloading ${check.latestTag} for ${process.platform}/${process.arch}` });
          return installCliBinary({
            version: check.latestTag,
            destDir,
            platform: process.platform,
            arch: process.arch,
          });
        },
      );
      this.output.appendLine(`Updated icm ${res.version} (${res.target}) to ${res.path}`);
      this.versionCache.clear();
      this.mcpProbeCache = undefined;
      await this.refresh();
      this.setResult({
        kind: 'success',
        text: `Updated icm CLI to ${res.version}`,
        detail: `Installed ${res.target} to ${res.path}.`,
      });
      void vscode.window.showInformationMessage(`icm CLI updated to ${res.version}.`);
    } catch (err) {
      const message = errorMessage(err);
      this.output.appendLine(`update check failed: ${message}`);
      this.setResult({ kind: 'error', text: `CLI update failed: ${message}` });
      const pick = await vscode.window.showErrorMessage(
        `ICM CLI update failed: ${message}`,
        'Open install docs',
        'Show Output',
      );
      if (pick === 'Open install docs') await vscode.env.openExternal(vscode.Uri.parse(INSTALL_DOCS_URL));
      else if (pick === 'Show Output') this.showOutput();
    }
  }

  async setupAll(harness?: string): Promise<void> {
    if (!vscode.workspace.isTrusted) {
      void vscode.window.showWarningMessage('Trust this workspace before you use ICM.');
      return;
    }
    let located = this.locateCli();
    if (!located.found) {
      const pick = await vscode.window.showWarningMessage(
        'The icm CLI was not found. Install it now?',
        'Install CLI',
        'Open install docs',
      );
      if (pick === 'Install CLI') await this.installCli();
      else if (pick === 'Open install docs') await vscode.env.openExternal(vscode.Uri.parse(INSTALL_DOCS_URL));
      else return;
      located = this.locateCli();
      if (!located.found) return;
    }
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
    let target = harness;
    if (!target) {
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
      if (!picked) return;
      target = picked.harness;
    }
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

  private mcpTargetStates(root: string | null, currentTarget: McpTargetId): McpTargetState[] {
    if (!root) return [];
    return MCP_TARGETS.map((def) => {
      const file = path.join(root, def.configRel);
      let connected = false;
      if (isFile(file)) {
        try {
          connected = isMcpConnected(def, fs.readFileSync(file, 'utf8'));
        } catch {
          connected = false;
        }
      }
      return {
        id: def.id,
        title: def.title,
        configPath: def.configRel,
        connected,
        currentIde: def.id === currentTarget,
        detected: def.harnesses.some((h) => this.baseState.detectedAgents.includes(h)),
      };
    });
  }

  /** Build MCP status from files, the editor API, and a cached server probe. */
  private async applyMcp(): Promise<void> {
    const located = this.locateCli();
    const root = this.baseState.root;
    const appName = vscode.env.appName || 'VS Code';
    const currentTarget = currentMcpTarget(appName);
    const command = mcpServerCommand(located);
    const mcp: McpInfo = {
      serverAvailable: Boolean(located.found && located.path),
      command,
      ideProviderSupported: this.mcpProvider?.supported ?? false,
      ideProviderRegistered: this.mcpProvider?.registered ?? false,
      ideName: appName,
      currentTarget,
      tools: [],
      probeOk: null,
      targets: this.mcpTargetStates(root, currentTarget),
    };
    if (located.found && located.path && root && this.baseState.trusted) {
      const key = `${located.path}|${root}|${this.baseState.cli.version ?? ''}`;
      let probe = this.mcpProbeCache?.key === key ? this.mcpProbeCache.probe : undefined;
      if (!probe) {
        probe = await probeMcpServer({
          command: located.path,
          args: ['mcp'],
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

  /** Start `icm mcp`, run initialize and tools/list, and call recall_lessons. */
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
    await this.withBusy('Testing MCP server', async () => {
      const probe = await probeMcpServer({
        command: located.path as string,
        args: ['mcp'],
        cwd: root,
        env: process.env,
        timeoutMs: 6000,
        includeRecall: true,
      });
      this.mcpProbeCache = { key: `${located.path}|${root}|${this.baseState.cli.version ?? ''}`, probe };
      this.output.appendLine(
        `MCP probe: ${probe.ok ? 'ok' : 'failed'} · ${probe.latencyMs} ms · tools: ${probe.tools.map((t) => t.name).join(', ') || 'none'}${probe.error ? ` · ${probe.error}` : ''}`,
      );
      if (probe.ok) {
        const names = probe.tools.map((t) => t.name).join(', ') || 'none';
        const recall = probe.recallOk
          ? `recall_lessons ok (${probe.recallChars ?? 0} chars)`
          : `recall_lessons failed${probe.recallError ? `: ${probe.recallError}` : ''}`;
        const detail = `protocol ${probe.protocolVersion ?? 'unknown'} · server ${probe.serverName ?? 'icm'}${probe.serverVersion ? ` v${probe.serverVersion}` : ''} · ${probe.latencyMs} ms`;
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

  /** Add or update the icm MCP server in one project config file. */
  async connectMcp(targetId: string): Promise<void> {
    const target = getMcpTarget(targetId);
    if (!target) {
      this.setResult({ kind: 'error', text: `Unknown MCP target: ${targetId}` });
      return;
    }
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
    await this.withBusy(`Connecting ${target.title} MCP`, async () => {
      const file = path.join(root, target.configRel);
      let existing: string | undefined;
      try {
        if (isFile(file)) existing = fs.readFileSync(file, 'utf8');
      } catch (err) {
        this.setResult({ kind: 'error', text: `MCP setup: cannot read ${target.configRel}: ${errorMessage(err)}` });
        return;
      }
      const res = connectMcpConfig(target, existing, command);
      if (!res.ok) {
        this.setResult({ kind: 'error', text: `MCP setup: ${target.configRel}: ${res.error ?? 'cannot update config'}` });
        return;
      }
      if (!res.changed) {
        this.setResult({ kind: 'info', text: `${target.title}: ICM MCP is already connected (${target.configRel}).` });
        return;
      }
      try {
        atomicWriteFileSync(file, res.content ?? '');
      } catch (err) {
        this.setResult({ kind: 'error', text: `MCP setup: cannot write ${target.configRel}: ${errorMessage(err)}` });
        return;
      }
      this.output.appendLine(`MCP config updated: ${target.configRel} (icm -> ${command} mcp)`);
      this.setResult({
        kind: 'success',
        text: `Connected ${target.title}: ${target.configRel}`,
        detail: `Added server "icm" (${command} mcp) to ${target.configRel}. Other servers and settings are unchanged.`,
      });
    });
  }

  /** Remove only the icm entry from one project MCP config file. */
  async disconnectMcp(targetId: string): Promise<void> {
    const target = getMcpTarget(targetId);
    if (!target) {
      this.setResult({ kind: 'error', text: `Unknown MCP target: ${targetId}` });
      return;
    }
    if (!vscode.workspace.isTrusted) {
      this.setResult({ kind: 'error', text: 'MCP setup: trust this workspace first.' });
      return;
    }
    const root = this.requireRoot();
    if (!root) return;
    await this.withBusy(`Removing ${target.title} MCP`, async () => {
      const file = path.join(root, target.configRel);
      if (!isFile(file)) {
        this.setResult({ kind: 'info', text: `${target.title}: no MCP config file yet (${target.configRel}).` });
        return;
      }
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
      if (!res.changed) {
        this.setResult({ kind: 'info', text: `${target.title}: icm is not in ${target.configRel}.` });
        return;
      }
      try {
        atomicWriteFileSync(file, res.content ?? '');
      } catch (err) {
        this.setResult({ kind: 'error', text: `MCP setup: cannot write ${target.configRel}: ${errorMessage(err)}` });
        return;
      }
      this.output.appendLine(`MCP config updated: removed icm from ${target.configRel}`);
      this.setResult({
        kind: 'success',
        text: `Removed ICM from ${target.title}: ${target.configRel}`,
        detail: `Only the server entry "icm" was removed. Other servers and settings are unchanged.`,
      });
    });
  }

  async openMcpConfig(targetId: string): Promise<void> {
    const target = getMcpTarget(targetId);
    if (!target) return;
    const root = this.requireRoot();
    if (!root) return;
    if (!isFile(path.join(root, target.configRel))) {
      void vscode.window.showWarningMessage(`No MCP config file yet for ${target.title}. Connect it first.`);
      return;
    }
    await this.openFileAtLine(target.configRel, 1);
  }

  async promptConnectMcp(): Promise<void> {
    if (!this.baseState.trusted) {
      void vscode.window.showWarningMessage('Trust this workspace before you use ICM.');
      return;
    }
    const targets = this.baseState.mcp.targets;
    if (targets.length === 0) {
      void vscode.window.showWarningMessage('Open a folder before you connect an MCP client.');
      return;
    }
    const picked = await vscode.window.showQuickPick(
      targets.map((t) => ({
        label: t.title,
        description: `${t.configPath}${t.connected ? ' · already connected' : ''}`,
        detail: t.detected ? 'Detected in this workspace' : undefined,
        target: t.id,
      })),
      { placeHolder: 'Add the ICM MCP server to a project config', ignoreFocusOut: true },
    );
    if (picked) await this.connectMcp(picked.target);
  }

  async promptDisconnectMcp(): Promise<void> {
    const targets = this.baseState.mcp.targets.filter((t) => t.connected);
    if (targets.length === 0) {
      void vscode.window.showInformationMessage('No project MCP config has the ICM server connected.');
      return;
    }
    const picked = await vscode.window.showQuickPick(
      targets.map((t) => ({ label: t.title, description: t.configPath, target: t.id })),
      { placeHolder: 'Remove the ICM server entry from one project config', ignoreFocusOut: true },
    );
    if (picked) await this.disconnectMcp(picked.target);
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
