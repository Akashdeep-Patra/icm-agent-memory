import * as vscode from 'vscode';
import { registerCommands } from './vscode/commands';
import { IcmController } from './vscode/controller';
import { GraphPanel } from './vscode/graphPanel';
import { registerMcpProvider } from './vscode/mcpProvider';
import { SidebarProvider } from './vscode/sidebar';
import { StatusBar } from './vscode/statusBar';
import { registerTerminalWatcher } from './vscode/terminalWatcher';

export function activate(context: vscode.ExtensionContext): void {
  const controller = new IcmController(context);
  const provider = new SidebarProvider(context, controller);
  const graphPanel = new GraphPanel(controller, context.extensionUri);
  controller.setGraphPanel(graphPanel);
  const mcpProvider = registerMcpProvider(controller);
  controller.setMcpProvider(mcpProvider);

  context.subscriptions.push(
    controller,
    provider,
    graphPanel,
    mcpProvider,
    vscode.window.registerWebviewViewProvider(SidebarProvider.viewType, provider, {
      webviewOptions: { retainContextWhenHidden: true },
    }),
  );

  const statusBar = new StatusBar(controller);
  context.subscriptions.push(statusBar);

  for (const d of registerCommands(controller, provider)) context.subscriptions.push(d);

  const watcher = vscode.workspace.createFileSystemWatcher(
    '**/{graphify-out/memory/LESSONS.md,graphify-out/graph.json,icm/auto.json,icm/0*/CONTEXT.md,.vscode/mcp.json,.cursor/mcp.json,.mcp.json,.gemini/settings.json}',
  );
  const onChange = () => {
    if (vscode.workspace.getConfiguration('icm').get<boolean>('autoRefresh', true)) {
      controller.scheduleRefresh();
    }
  };
  watcher.onDidChange(onChange);
  watcher.onDidCreate(onChange);
  watcher.onDidDelete(onChange);
  context.subscriptions.push(watcher);

  const terminalWatcher = registerTerminalWatcher(controller);
  if (terminalWatcher) context.subscriptions.push(terminalWatcher);

  context.subscriptions.push(
    vscode.workspace.onDidChangeWorkspaceFolders(() => {
      void controller.refresh().then(async () => {
        await controller.maybePromptFullSetup();
        await controller.maybeCheckForUpdates();
      });
    }),
    vscode.workspace.onDidGrantWorkspaceTrust(() => {
      void controller.refresh().then(async () => {
        await controller.maybePromptFullSetup();
        await controller.maybeCheckForUpdates();
      });
    }),
    vscode.window.onDidChangeActiveTextEditor(() => {
      if (vscode.workspace.getConfiguration('icm').get<boolean>('autoRefresh', true)) {
        controller.refreshIfRootChanged();
      }
    }),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (!e.affectsConfiguration('icm')) return;
      controller.invalidateCliCache();
      statusBar.update(controller.viewModel);
      void controller.refresh().then(() => {
        if (e.affectsConfiguration('icm.updatePolicy')) return controller.maybeCheckForUpdates();
      });
    }),
  );

  void controller.refresh().then(async () => {
    await controller.maybePromptFullSetup();
    await controller.maybeCheckForUpdates();
  });
}

export function deactivate(): void {
  // Disposables registered in the extension context clean up processes and listeners.
}
