import { randomBytes } from 'node:crypto';
import * as vscode from 'vscode';
import type { ExtensionMessage, WebviewMessage } from '../shared/protocol';
import type { IcmController } from './controller';

function nonce(): string {
  return randomBytes(16).toString('base64');
}

export class SidebarProvider implements vscode.WebviewViewProvider, vscode.Disposable {
  static readonly viewType = 'icm.main';
  private view: vscode.WebviewView | undefined;
  private disposables: vscode.Disposable[] = [];
  private readonly changeListener: vscode.Disposable;

  constructor(
    private readonly context: vscode.ExtensionContext,
    private readonly controller: IcmController,
  ) {
    this.changeListener = controller.onDidChange((state) => {
      this.post({ type: 'state', state });
    });
  }

  dispose(): void {
    this.changeListener.dispose();
    for (const d of this.disposables) d.dispose();
    this.disposables = [];
  }

  resolveWebviewView(view: vscode.WebviewView): void {
    this.view = view;
    view.webview.options = {
      enableScripts: true,
      localResourceRoots: [
        vscode.Uri.joinPath(this.context.extensionUri, 'dist'),
        vscode.Uri.joinPath(this.context.extensionUri, 'media'),
      ],
    };
    view.webview.html = this.renderHtml(view.webview);
    this.disposables.push(
      view.webview.onDidReceiveMessage((msg: WebviewMessage) => {
        void this.controller.handleMessage(msg);
      }),
      view.onDidChangeVisibility(() => {
        if (view.visible) void this.controller.refresh();
      }),
    );
    view.onDidDispose(() => {
      this.view = undefined;
    });
    // Send current state once the webview asks for it, and also proactively so
    // a reload never shows an empty screen.
    this.post({ type: 'state', state: this.controller.viewModel });
  }

  reveal(): void {
    void vscode.commands.executeCommand(`${SidebarProvider.viewType}.focus`);
  }

  private post(msg: ExtensionMessage): void {
    if (!this.view) return;
    void this.view.webview.postMessage(msg);
  }

  private renderHtml(webview: vscode.Webview): string {
    const n = nonce();
    const scriptUri = webview.asWebviewUri(vscode.Uri.joinPath(this.context.extensionUri, 'dist', 'webview.js'));
    const styleUri = webview.asWebviewUri(vscode.Uri.joinPath(this.context.extensionUri, 'dist', 'webview.css'));
    const csp = [
      "default-src 'none'",
      `img-src ${webview.cspSource} data:`,
      `style-src ${webview.cspSource} 'unsafe-inline'`,
      `font-src ${webview.cspSource}`,
      `script-src 'nonce-${n}'`,
    ].join('; ');
    return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="${csp}">
<meta name="viewport" content="width=device-width, initial-scale=1">
<link rel="stylesheet" href="${styleUri.toString()}">
<title>ICM Agent Memory</title>
</head>
<body>
<div id="root"></div>
<script nonce="${n}" src="${scriptUri.toString()}"></script>
</body>
</html>`;
  }
}
