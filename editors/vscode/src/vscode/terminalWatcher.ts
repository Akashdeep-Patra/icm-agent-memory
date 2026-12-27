import * as vscode from 'vscode';
import { redactSensitiveText } from '../core/redaction';
import type { IcmController } from './controller';

/**
 * Offer to save a lesson when a terminal command fails.
 * Requires shell integration (VS Code 1.93+). Never saves without a click.
 */
export function registerTerminalWatcher(controller: IcmController): vscode.Disposable | undefined {
  const onEnd = (
    vscode.window as unknown as {
      onDidEndTerminalShellExecution?: (
        listener: (e: vscode.TerminalShellExecutionEndEvent) => void,
      ) => vscode.Disposable;
    }
  ).onDidEndTerminalShellExecution;
  if (typeof onEnd !== 'function') return undefined;

  const recent = new Map<string, number>();
  return onEnd((event) => {
    const exitCode = event.exitCode;
    if (exitCode === undefined || exitCode === 0) return;
    if (!vscode.workspace.isTrusted) return;
    if (!controller.hasWorkspaceRoot()) return;
    const command = event.execution?.commandLine?.value ?? '';
    if (!command) return;
    const safeCommand = redactSensitiveText(command);
    const key = `${safeCommand}|${exitCode}`;
    const now = Date.now();
    const last = recent.get(key);
    if (last !== undefined && now - last < 30_000) return;
    recent.set(key, now);
    if (recent.size > 50) {
      for (const [k, t] of recent) {
        if (now - t > 120_000) recent.delete(k);
      }
    }
    void vscode.window
      .showInformationMessage(`Command failed (exit ${exitCode}): ${safeCommand}`, 'Save lesson', 'Dismiss')
      .then((choice) => {
        if (choice === 'Save lesson') {
          void controller.promptRemember(`Command "${safeCommand}" failed (exit ${exitCode}): `);
        }
      });
  });
}
