import * as vscode from 'vscode';
import type { IcmController } from './controller';
import type { SidebarProvider } from './sidebar';
import { openIcmWorkspace } from './workspacePanel';

const TOOL_COMMANDS: Record<string, string> = {
  'icm.session': 'session',
  'icm.recall': 'recall',
  'icm.guide': 'guide',
  'icm.clean': 'clean',
  'icm.status': 'status',
  'icm.doctor': 'doctor',
  'icm.detect': 'detect',
  'icm.graphQuery': 'graph-query',
  'icm.graphPath': 'graph-path',
  'icm.graphGodNodes': 'graph-god-nodes',
  'icm.graphStatus': 'graph-status',
  'icm.graphExport': 'graph-export',
  'icm.graphBenchmark': 'graph-benchmark',
  'icm.autoStatus': 'auto-status',
  'icm.autoEnable': 'auto-enable',
  'icm.autoDisable': 'auto-disable',
  'icm.autoRunDryRun': 'auto-run-dry',
  'icm.hookInstall': 'hook-install',
  'icm.hookUninstall': 'hook-uninstall',
  'icm.mcpInfo': 'mcp-info',
  'icm.version': 'version',
};

export function registerCommands(controller: IcmController, provider: SidebarProvider): vscode.Disposable[] {
  const disposables: vscode.Disposable[] = [];
  const register = (id: string, handler: (...args: unknown[]) => unknown) => {
    disposables.push(vscode.commands.registerCommand(id, handler));
  };

  register('icm.open', () => provider.reveal());
  register('icm.refresh', () => controller.refreshFromUser());
  register('icm.installCli', () => controller.installCli());
  register('icm.updateCli', () => controller.updateCli());
  register('icm.setup', () => controller.setupAll());
  register('icm.init', () => controller.promptRunTool('init'));
  register('icm.connect', () => controller.promptRunTool('connect'));
  register('icm.remember', () => controller.promptRemember());
  register('icm.rememberSelection', () => controller.rememberFromSelection());
  register('icm.openStage', () => controller.promptOpenStage());
  register('icm.openLessons', () => controller.openLessons());
  register('icm.searchLessons', () => controller.searchLessons());
  register('icm.openWorkspace', () => openIcmWorkspace(controller));
  register('icm.graphOpen', () => controller.openGraph());
  register('icm.graphLive', () => controller.openGraphLive());
  register('icm.graphUpdate', () => controller.runToolWithUi('graph-update'));
  register('icm.graphExplain', () => controller.explainFromSelection());
  register('icm.graphAffected', () => controller.affectedFromSelection());
  register('icm.mcpTest', () => controller.testMcp());
  register('icm.mcpConnect', () => controller.promptConnectMcp());
  register('icm.mcpDisconnect', () => controller.promptDisconnectMcp());
  register('icm.mcpRefresh', () => controller.refreshMcp());
  register('icm.mcpPlan', () => controller.promptConnectMcp());
  register('icm.mcpUndo', () => controller.undoMcp());
  register('icm.mcpRepair', () => controller.repairAllMcp());
  register('icm.mcpCopyCodex', () => controller.copyCodexSnippet());

  for (const [command, tool] of Object.entries(TOOL_COMMANDS)) {
    register(command, () => controller.promptRunTool(tool));
  }
  return disposables;
}
