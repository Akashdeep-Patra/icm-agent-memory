import * as vscode from 'vscode';
import type { IcmController } from './controller';

export interface McpProviderHandle extends vscode.Disposable {
  supported: boolean;
  registered: boolean;
  /** Tell the editor that the ICM MCP server definition may have changed. */
  refresh(): void;
}

/**
 * Register the ICM MCP server with the editor's own MCP support, so the agent
 * in this window (for example Copilot agent mode) can use the ICM tools
 * without a separate config file.
 *
 * The MCP API exists in newer VS Code releases. Older editors get a no-op
 * handle, and project config files still work.
 */
export function registerMcpProvider(controller: IcmController): McpProviderHandle {
  const lm = vscode.lm as unknown as {
    registerMcpServerDefinitionProvider?: (
      id: string,
      provider: {
        onDidChangeMcpServerDefinitions?: vscode.Event<void>;
        provideMcpServerDefinitions: () => unknown;
      },
    ) => vscode.Disposable;
  };
  const StdioDef = (vscode as unknown as { McpStdioServerDefinition?: typeof vscode.McpStdioServerDefinition })
    .McpStdioServerDefinition;
  if (!StdioDef || typeof lm.registerMcpServerDefinitionProvider !== 'function') {
    return {
      supported: false,
      registered: false,
      refresh: () => undefined,
      dispose: () => undefined,
    };
  }

  const emitter = new vscode.EventEmitter<void>();
  let lastKey = '';

  const provider = {
    onDidChangeMcpServerDefinitions: emitter.event,
    provideMcpServerDefinitions: () => {
      const state = controller.viewModel;
      if (!state.trusted) return [];
      const info = controller.getSpawnInfo();
      if (!info) return [];
      lastKey = definitionKey(info.binaryPath, info.root, state.cli.version);
      // Pin the workspace root so the server does not depend on the client cwd.
      const def = new StdioDef(
        'ICM Agent Memory',
        info.binaryPath,
        ['mcp', '--root', info.root],
        undefined,
        state.cli.version,
      );
      def.cwd = vscode.Uri.file(info.root);
      return [def];
    },
  };

  let registration: vscode.Disposable;
  try {
    registration = lm.registerMcpServerDefinitionProvider('icm.mcpProvider', provider);
  } catch {
    emitter.dispose();
    return {
      supported: false,
      registered: false,
      refresh: () => undefined,
      dispose: () => undefined,
    };
  }

  return {
    supported: true,
    registered: true,
    refresh: () => {
      const state = controller.viewModel;
      const info = state.trusted ? controller.getSpawnInfo() : null;
      const key = info ? definitionKey(info.binaryPath, info.root, state.cli.version) : 'none';
      if (key === lastKey) return;
      lastKey = key;
      emitter.fire();
    },
    dispose: () => {
      registration.dispose();
      emitter.dispose();
    },
  };
}

function definitionKey(command: string, root: string, version: string | undefined): string {
  return `${command}|${root}|${version ?? ''}`;
}
