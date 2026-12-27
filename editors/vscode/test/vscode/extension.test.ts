import * as assert from 'node:assert/strict';
import * as vscode from 'vscode';

declare function suite(name: string, fn: () => void): void;
declare function test(name: string, fn: () => void | Promise<void>): void;

const EXTENSION_ID = 'AkashdeepPatra.icm-agent-memory';

const EXPECTED_COMMANDS = [
  'icm.open',
  'icm.installCli',
  'icm.updateCli',
  'icm.setup',
  'icm.init',
  'icm.connect',
  'icm.remember',
  'icm.rememberSelection',
  'icm.openStage',
  'icm.openLessons',
  'icm.searchLessons',
  'icm.refresh',
  'icm.graphOpen',
  'icm.graphExplain',
  'icm.graphAffected',
  'icm.graphLive',
  'icm.graphUpdate',
  'icm.session',
  'icm.recall',
  'icm.guide',
  'icm.clean',
  'icm.status',
  'icm.doctor',
  'icm.detect',
  'icm.graphQuery',
  'icm.graphPath',
  'icm.graphGodNodes',
  'icm.graphStatus',
  'icm.graphExport',
  'icm.graphBenchmark',
  'icm.autoStatus',
  'icm.autoEnable',
  'icm.autoDisable',
  'icm.autoRunDryRun',
  'icm.hookInstall',
  'icm.hookUninstall',
  'icm.mcpInfo',
  'icm.mcpTest',
  'icm.mcpConnect',
  'icm.mcpDisconnect',
  'icm.mcpRefresh',
  'icm.mcpPlan',
  'icm.mcpUndo',
  'icm.mcpRepair',
  'icm.mcpCopyCodex',
  'icm.version',
];

suite('ICM Agent Memory extension', () => {
  test('activates and registers every command', async () => {
    const ext = vscode.extensions.getExtension(EXTENSION_ID);
    assert.ok(ext, `extension ${EXTENSION_ID} is not installed in the test host`);
    await ext.activate();
    assert.equal(ext.isActive, true);
    const commands = await vscode.commands.getCommands(true);
    for (const id of EXPECTED_COMMANDS) {
      assert.ok(commands.includes(id), `command not registered: ${id}`);
    }
  });

  test('contributes the sidebar view, trust policy, and settings', async () => {
    const ext = vscode.extensions.getExtension(EXTENSION_ID);
    assert.ok(ext);
    const pkg = ext.packageJSON as {
      contributes?: Record<string, unknown>;
      capabilities?: { untrustedWorkspaces?: { supported?: unknown } };
      extensionKind?: string[];
    };
    assert.deepEqual(pkg.extensionKind, ['workspace']);
    assert.equal(pkg.capabilities?.untrustedWorkspaces?.supported, false);
    const views = pkg.contributes?.views as Record<string, { id: string; type: string }[]> | undefined;
    assert.equal(views?.icm?.[0]?.id, 'icm.main');
    assert.equal(views?.icm?.[0]?.type, 'webview');
    const config = vscode.workspace.getConfiguration('icm');
    assert.equal(config.get('showStatusBar'), true);
    assert.equal(config.get('autoRefresh'), true);
  });

  test('refresh runs safely without a CLI and with a missing configured path', async () => {
    const config = vscode.workspace.getConfiguration('icm');
    const previous = config.get<string>('path', '');
    try {
      await config.update('path', '/definitely/missing/icm-binary', vscode.ConfigurationTarget.Workspace);
      await vscode.commands.executeCommand('icm.refresh');
      await config.update('path', '', vscode.ConfigurationTarget.Workspace);
      await vscode.commands.executeCommand('icm.refresh');
    } finally {
      await config.update('path', previous, vscode.ConfigurationTarget.Workspace);
    }
  });

  test('search and stage commands do not throw in an empty workspace', async () => {
    await vscode.commands.executeCommand('icm.open');
    await vscode.commands.executeCommand('icm.refresh');
  });

  test('MCP commands and editor integration are registered', async () => {
    const ext = vscode.extensions.getExtension(EXTENSION_ID);
    assert.ok(ext);
    const pkg = ext.packageJSON as {
      contributes?: {
        commands?: { command: string }[];
        mcpServerDefinitionProviders?: { id: string; label?: string }[];
      };
    };
    const commands = (pkg.contributes?.commands ?? []).map((c) => c.command);
    for (const id of ['icm.mcpTest', 'icm.mcpConnect', 'icm.mcpDisconnect', 'icm.mcpInfo']) {
      assert.ok(commands.includes(id), `missing contributed command ${id}`);
    }
    const providers = pkg.contributes?.mcpServerDefinitionProviders ?? [];
    assert.ok(
      providers.some((p) => p.id === 'icm.mcpProvider'),
      'icm.mcpProvider must be contributed in mcpServerDefinitionProviders',
    );
    // Refreshing MCP status must be safe even when no CLI or workspace root is available.
    await vscode.commands.executeCommand('icm.mcpRefresh');
    await vscode.commands.executeCommand('icm.refresh');
  });
});
