import { spawn, type ChildProcess } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import net from 'node:net';
import path from 'node:path';
import * as vscode from 'vscode';
import { parseDashboardUrl } from '../core/parsers';
import { GRAPH_HTML_REL, isFile } from '../core/workspace';
import { buildLiveServeArgs, isLoopbackHost } from '../shared/dashboard';
import type { IcmController } from './controller';

/** Ask the OS for a free loopback port, then release it for `icm graph serve`. */
function pickLocalPort(): Promise<number> {
  return new Promise<number>((resolve, reject) => {
    const srv = net.createServer();
    srv.once('error', reject);
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address();
      const port = typeof addr === 'object' && addr ? addr.port : 0;
      srv.close(() => (port > 0 ? resolve(port) : reject(new Error('cannot pick a local port'))));
    });
  });
}

function escapeAttr(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function frameSource(url: string): string {
  try {
    const parsed = new URL(url);
    return parsed.origin !== 'null' ? parsed.origin : `${parsed.protocol}`;
  } catch {
    return 'http: https:';
  }
}

function nonce(): string {
  return randomBytes(16).toString('base64');
}

const BASE_STYLE = `
:root { color-scheme: light dark; }
html, body { margin: 0; padding: 0; height: 100%; }
body { font-family: var(--vscode-font-family, system-ui, sans-serif); background: var(--vscode-editor-background, #1e1e1e); color: var(--vscode-foreground, #ddd); }
.bar { display: flex; align-items: center; gap: 8px; padding: 6px 10px; border-bottom: 1px solid var(--vscode-panel-border, #333); font-size: 12px; }
.bar .grow { flex: 1; }
button { background: var(--vscode-button-background, #0e639c); color: var(--vscode-button-foreground, #fff); border: none; padding: 4px 10px; border-radius: 3px; cursor: pointer; font-size: 12px; }
button.secondary { background: var(--vscode-button-secondaryBackground, #3a3d41); color: var(--vscode-button-secondaryForeground, #fff); }
button:hover { filter: brightness(1.1); }
button:focus-visible { outline: 2px solid var(--vscode-focusBorder, #007fd4); outline-offset: 1px; }
iframe { width: 100%; height: calc(100vh - 36px); border: 0; display: block; background: #0b0e12; }
.empty { max-width: 520px; margin: 48px auto; padding: 0 16px; line-height: 1.5; }
.empty h1 { font-size: 16px; margin: 0 0 8px; }
.actions { display: flex; gap: 8px; margin-top: 14px; flex-wrap: wrap; }
code { background: var(--vscode-textCodeBlock-background, #2d2d2d); padding: 1px 4px; border-radius: 3px; }
`;

export class GraphPanel implements vscode.Disposable {
  private panel: vscode.WebviewPanel | undefined;
  private liveChild: ChildProcess | undefined;
  private liveUrl: string | undefined;
  private root: string | undefined;
  private readonly disposables: vscode.Disposable[] = [];

  constructor(
    private readonly controller: IcmController,
    private readonly extensionUri: vscode.Uri,
  ) {}

  dispose(): void {
    this.stopLive();
    this.panel?.dispose();
    this.panel = undefined;
    for (const d of this.disposables) d.dispose();
    this.disposables.length = 0;
  }

  private ensurePanel(): vscode.WebviewPanel {
    if (this.panel) return this.panel;
    const panel = vscode.window.createWebviewPanel('icm.graph', 'ICM Graph', vscode.ViewColumn.Active, {
      enableScripts: true,
      retainContextWhenHidden: true,
      localResourceRoots: [vscode.Uri.joinPath(this.extensionUri, 'media')],
    });
    panel.onDidDispose(() => {
      this.stopLive();
      this.panel = undefined;
    });
    panel.webview.onDidReceiveMessage((msg: { type?: string }) => {
      void this.onMessage(msg?.type ?? '');
    });
    this.panel = panel;
    return panel;
  }

  private async onMessage(type: string): Promise<void> {
    switch (type) {
      case 'refresh':
        await this.showSnapshot();
        break;
      case 'update':
        await this.controller.runTool('graph-update', {}, { quiet: true, reloadGraph: false });
        await this.showSnapshot();
        break;
      case 'live':
        await this.startLive();
        break;
      case 'stop':
        this.stopLive();
        await this.showSnapshot();
        break;
      case 'openFile':
        await this.controller.openGraphHtmlInEditor();
        break;
      case 'settings':
        await this.controller.openSettings();
        break;
      default:
        break;
    }
  }

  async open(root: string, mode: 'snapshot' | 'live'): Promise<void> {
    this.root = root;
    const panel = this.ensurePanel();
    panel.reveal(panel.viewColumn, true);
    if (mode === 'live') await this.startLive();
    else await this.showSnapshot();
  }

  /** Reload the panel after `icm graph update`. */
  async reload(): Promise<void> {
    if (!this.panel) return;
    if (this.liveChild) {
      // Live mode polls /api/graph on its own; no reload needed.
      return;
    }
    await this.showSnapshot();
  }

  private placeholderHtml(title: string, message: string, showLive: boolean): string {
    const n = nonce();
    const csp = `default-src 'none'; style-src 'unsafe-inline'; script-src 'nonce-${n}';`;
    return `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="${csp}">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>${BASE_STYLE}</style></head>
<body>
<div class="empty">
  <h1>${escapeAttr(title)}</h1>
  <p>${escapeAttr(message)}</p>
  <div class="actions">
    <button id="update">Update graph</button>
    ${showLive ? '<button id="live" class="secondary">Start live view</button>' : ''}
    <button id="refresh" class="secondary">Refresh</button>
  </div>
</div>
<script nonce="${n}">
  const vscode = acquireVsCodeApi();
  document.getElementById('update').addEventListener('click', () => vscode.postMessage({ type: 'update' }));
  document.getElementById('refresh').addEventListener('click', () => vscode.postMessage({ type: 'refresh' }));
  const live = document.getElementById('live');
  if (live) live.addEventListener('click', () => vscode.postMessage({ type: 'live' }));
</script>
</body></html>`;
  }

  private async showSnapshot(): Promise<void> {
    const panel = this.panel;
    const root = this.root;
    if (!panel || !root) return;
    this.stopLive();
    const file = path.join(root, GRAPH_HTML_REL);
    if (!isFile(file)) {
      panel.webview.html = this.placeholderHtml(
        'Graph not built yet',
        'Run icm graph update . to scan code, docs, notes, and lessons. The panel then shows graph.html from the workspace.',
        true,
      );
      return;
    }
    try {
      let html = await readFile(file, 'utf8');
      const csp =
        `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; ` +
        `script-src 'unsafe-inline'; img-src data:; font-src data:; connect-src http://127.0.0.1:* http://localhost:*;">`;
      if (/<head>/i.test(html)) html = html.replace(/<head>/i, `<head>${csp}`);
      else html = `${csp}${html}`;
      panel.webview.html = html;
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      panel.webview.html = this.placeholderHtml('Cannot read graph.html', message, true);
    }
  }

  private stopLive(): void {
    if (this.liveChild) {
      try {
        this.liveChild.kill();
      } catch {
        // ignore
      }
      this.liveChild = undefined;
    }
    this.liveUrl = undefined;
  }

  private spawnLive(binaryPath: string, root: string, port: number, allowHost?: string): Promise<string> {
    return new Promise<string>((resolve, reject) => {
      const child = spawn(binaryPath, buildLiveServeArgs(port, allowHost), {
        cwd: root,
        windowsHide: true,
        stdio: ['ignore', 'pipe', 'pipe'],
      });
      this.liveChild = child;
      let stdout = '';
      let stderr = '';
      let settled = false;
      const timer = setTimeout(() => {
        if (settled) return;
        settled = true;
        this.stopLive();
        reject(new Error('Timed out waiting for icm graph serve to print its URL.'));
      }, 15_000);
      const finish = (err: Error | null, url?: string) => {
        if (settled) return;
        settled = true;
        clearTimeout(timer);
        if (err) {
          this.stopLive();
          reject(err);
        } else resolve(url as string);
      };
      child.stdout?.on('data', (chunk: Buffer | string) => {
        stdout += String(chunk);
        const url = parseDashboardUrl(stdout);
        if (url) finish(null, url);
      });
      child.stderr?.on('data', (chunk: Buffer | string) => {
        stderr += String(chunk);
      });
      child.once('error', (err) => finish(new Error(`Cannot start icm graph serve: ${err.message}`)));
      child.once('exit', (code) => {
        if (this.liveChild === child) this.liveChild = undefined;
        if (!settled) {
          const detail = stderr.trim() || stdout.trim() || `exit code ${code ?? 'unknown'}`;
          finish(new Error(`icm graph serve stopped: ${detail}`));
        }
      });
    });
  }

  private async startLive(): Promise<void> {
    const panel = this.panel;
    const root = this.root;
    if (!panel || !root) return;
    const info = this.controller.getSpawnInfo();
    if (!info) {
      panel.webview.html = this.placeholderHtml(
        'icm CLI not found',
        'Install the icm CLI or set icm.path, then start the live graph again.',
        false,
      );
      return;
    }
    this.stopLive();
    let port = 0;
    let allowHost: string | undefined;
    try {
      port = await pickLocalPort();
      // In remote windows the dashboard is reached through a forwarded URL
      // whose Host header is not a loopback name. Allow exactly that host.
      const external = await vscode.env.asExternalUri(vscode.Uri.parse(`http://127.0.0.1:${port}/`));
      const host = external.authority.replace(/:.*$/, '');
      if (host && !isLoopbackHost(host)) allowHost = host;
    } catch {
      // fall back to a loopback-only dashboard or an OS-assigned port
    }
    let url: string;
    try {
      url = await this.spawnLive(info.binaryPath, root, port, allowHost);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      panel.webview.html = this.placeholderHtml('Live graph failed to start', message, false);
      return;
    }
    this.liveUrl = url;
    let externalUrl = url;
    try {
      const external = await vscode.env.asExternalUri(vscode.Uri.parse(url));
      externalUrl = external.toString();
    } catch {
      externalUrl = url;
    }
    if (this.liveChild === undefined && this.liveUrl === undefined) return;
    const src = frameSource(externalUrl);
    const n = nonce();
    const csp = `default-src 'none'; frame-src ${src}; style-src 'unsafe-inline'; script-src 'nonce-${n}';`;
    panel.webview.html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="${csp}">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>${BASE_STYLE}</style></head>
<body>
<div class="bar">
  <span>Live graph</span>
  <span class="grow"></span>
  <button id="stop" class="secondary">Snapshot</button>
  <button id="update" class="secondary">Update graph</button>
  <button id="refresh">Reload</button>
</div>
<iframe title="ICM live graph dashboard" src="${escapeAttr(externalUrl)}"></iframe>
<script nonce="${n}">
  const vscode = acquireVsCodeApi();
  document.getElementById('stop').addEventListener('click', () => vscode.postMessage({ type: 'stop' }));
  document.getElementById('update').addEventListener('click', () => vscode.postMessage({ type: 'update' }));
  document.getElementById('refresh').addEventListener('click', () => vscode.postMessage({ type: 'live' }));
</script>
</body></html>`;
  }
}
