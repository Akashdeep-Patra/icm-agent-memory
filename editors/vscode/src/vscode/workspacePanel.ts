import { spawn, type ChildProcess } from 'node:child_process';
import * as vscode from 'vscode';
import type { IcmController } from './controller';

interface UiStartup {
  event?: string;
  url?: string;
  port?: number;
  token?: string;
}

let panel: vscode.WebviewPanel | undefined;
let child: ChildProcess | undefined;
let serverUrl: string | undefined;

function stopServer(): void {
  if (child) {
    try {
      child.kill();
    } catch {
      // ignore
    }
    child = undefined;
  }
  serverUrl = undefined;
}

function escapeHtml(value: string): string {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function messagePage(message: string, hint?: string): string {
  const hintHtml = hint ? `<p className="hint"><code>${escapeHtml(hint)}</code></p>` : '';
  return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline';"><style>
  body{margin:0;font-family:var(--vscode-font-family,system-ui);color:var(--vscode-foreground,#ece7dd);background:var(--vscode-editor-background,#161513);}
  .wrap{max-width:520px;margin:56px auto;padding:0 20px;line-height:1.55}
  h1{font-size:20px;font-weight:600;margin:0 0 8px}
  p{margin:0;color:var(--vscode-descriptionForeground,#8a8376)}
  code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:.92em;background:rgba(128,128,128,.15);padding:1px 4px;border-radius:4px}
  </style></head><body><div class="wrap"><h1>ICM Workspace</h1><p>${escapeHtml(message)}</p>${hintHtml}</div></body></html>`;
}

function framePage(url: string): string {
  const src = escapeHtml(url);
  let origin = '';
  try {
    origin = new URL(url).origin;
  } catch {
    origin = 'http://127.0.0.1';
  }
  // The framed page gets no VS Code API access. It talks only to the loopback
  // icm ui server, which checks Host, Origin, and a per-run token for writes.
  const csp = `default-src 'none'; frame-src ${origin}; style-src 'unsafe-inline';`;
  return `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="${csp}"><style>
  html,body{margin:0;padding:0;height:100%;overflow:hidden;background:var(--vscode-editor-background,#161513)}
  iframe{width:100%;height:100vh;border:0;display:block}
  </style></head><body><iframe src="${src}" title="ICM Workspace" sandbox="allow-scripts allow-same-origin allow-forms allow-downloads"></iframe></body></html>`;
}

function show(html: string): void {
  if (panel) panel.webview.html = html;
}

function startServer(binaryPath: string, root: string): Promise<string> {
  return new Promise<string>((resolve, reject) => {
    const proc = spawn(binaryPath, ['ui', '--port', '0', '--no-open', '--root', root], {
      cwd: root,
      stdio: ['ignore', 'pipe', 'pipe'],
      windowsHide: true,
    });
    child = proc;
    let buffer = '';
    let stderr = '';
    let settled = false;
    const timer = setTimeout(() => {
      if (settled) return;
      settled = true;
      stopServer();
      reject(new Error(stderr.trim() || 'icm ui did not start in time. Update the CLI to a build that has "icm ui".'));
    }, 15_000);
    proc.stdout?.setEncoding('utf8');
    proc.stdout?.on('data', (chunk: string) => {
      buffer += chunk;
      const newline = buffer.indexOf('\n');
      if (newline < 0) return;
      const line = buffer.slice(0, newline).trim();
      if (!line.startsWith('{')) return;
      try {
        const info = JSON.parse(line) as UiStartup;
        if (info.event === 'icm-ui' && typeof info.url === 'string' && /^http:\/\/(127\.0\.0\.1|localhost):\d+$/.test(info.url)) {
          if (settled) return;
          settled = true;
          clearTimeout(timer);
          serverUrl = info.url;
          resolve(info.url);
        }
      } catch {
        // wait for the next line
      }
    });
    proc.stderr?.setEncoding('utf8');
    proc.stderr?.on('data', (chunk: string) => {
      stderr += chunk;
    });
    proc.on('error', (err) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      reject(new Error(err.message));
    });
    proc.on('exit', (code) => {
      stopServer();
      if (!settled) {
        settled = true;
        clearTimeout(timer);
        reject(new Error(stderr.trim() || `icm ui exited (${code}). Update the CLI to a build that has "icm ui".`));
      }
    });
  });
}

/** Open the local ICM workspace in an editor panel. Reuses the open panel and server. */
export async function openIcmWorkspace(controller: IcmController): Promise<void> {
  const spawnInfo = controller.getSpawnInfo();
  if (!spawnInfo) {
    void vscode.window.showWarningMessage('ICM workspace needs an initialized repository and the icm CLI.');
    return;
  }
  if (!panel) {
    panel = vscode.window.createWebviewPanel('icm.workspace', 'ICM Workspace', vscode.ViewColumn.Active, {
      enableScripts: true,
      retainContextWhenHidden: true,
    });
    panel.onDidDispose(() => {
      stopServer();
      panel = undefined;
    });
  } else {
    panel.reveal();
  }
  show(messagePage('Starting the local workspace server…'));
  try {
    if (!serverUrl) {
      serverUrl = await startServer(spawnInfo.binaryPath, spawnInfo.root);
    }
    show(framePage(serverUrl));
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    show(messagePage('The local workspace could not start.', `${message.replace(/\s+/g, ' ').slice(0, 300)} — run "icm ui --port 0" in the repo to see the full error.`));
  }
}
