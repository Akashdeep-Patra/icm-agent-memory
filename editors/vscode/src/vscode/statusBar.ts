import * as vscode from 'vscode';
import type { ViewModel } from '../shared/protocol';
import { formatAge } from '../core/parsers';
import type { IcmController } from './controller';

export class StatusBar implements vscode.Disposable {
  private readonly item: vscode.StatusBarItem;
  private readonly listener: vscode.Disposable;

  constructor(private readonly controller: IcmController) {
    this.item = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
    this.item.name = 'ICM Agent Memory';
    this.listener = controller.onDidChange((state) => this.update(state));
    this.update(controller.viewModel);
    this.item.show();
  }

  dispose(): void {
    this.listener.dispose();
    this.item.dispose();
  }

  update(state: ViewModel): void {
    const enabled = vscode.workspace.getConfiguration('icm').get<boolean>('showStatusBar', true);
    if (!enabled) {
      this.item.hide();
      return;
    }
    this.item.show();
    const tooltip = new vscode.MarkdownString();
    tooltip.appendMarkdown('**ICM Agent Memory**\n\n');

    if (!state.trusted) {
      this.item.text = '$(shield) ICM: restricted';
      this.item.command = 'icm.open';
      tooltip.appendMarkdown('Trust this workspace to use ICM.');
      this.item.tooltip = tooltip;
      return;
    }

    if (!state.cli.found) {
      this.item.text = '$(warning) ICM: CLI missing';
      this.item.command = 'icm.installCli';
      tooltip.appendMarkdown('The icm CLI was not found. Click to install it.');
      this.item.tooltip = tooltip;
      return;
    }

    tooltip.appendMarkdown(
      `- CLI: \`${state.cli.path ?? 'PATH'}\`${state.cli.version ? ` (v${state.cli.version})` : ''} · ${state.cli.source ?? 'auto'}\n`,
    );
    const version = state.versionStatus;
    tooltip.appendMarkdown(
      `- Extension: v${version.extensionVersion} · expected CLI v${version.expectedCliVersion}\n`,
    );
    for (const message of version.messages) {
      tooltip.appendMarkdown(`- ${message}\n`);
    }

    if (!state.root) {
      this.item.text = '$(circle-outline) ICM: no folder';
      this.item.command = 'icm.open';
      tooltip.appendMarkdown('Open a folder to use ICM.');
      this.item.tooltip = tooltip;
      return;
    }

    if (!state.initialized) {
      this.item.text = '$(circle-outline) ICM: set up';
      this.item.command = 'icm.setup';
      tooltip.appendMarkdown('ICM is not set up in this repository. Click to run setup.');
      this.item.tooltip = tooltip;
      return;
    }

    if (state.doctor && !state.doctor.ok) {
      this.item.text = '$(error) ICM: check setup';
      this.item.command = 'icm.doctor';
      tooltip.appendMarkdown('`icm doctor` reports failed checks. Click to run doctor.');
      this.item.tooltip = tooltip;
      return;
    }

    if (version.relation === 'newer' || version.incompatible) {
      this.item.text = version.incompatible ? '$(warning) ICM: CLI too old' : '$(warning) ICM: update extension';
      this.item.command = 'icm.updateCli';
      this.item.tooltip = tooltip;
      return;
    }

    const lessonLabel = `${state.lessons.length} lesson${state.lessons.length === 1 ? '' : 's'}`;
    const graphLabel = state.graph.exists ? formatAge(state.graph.updatedAt) : 'not built';
    this.item.text = `$(check) ICM: ${lessonLabel} · graph ${graphLabel}`;
    this.item.command = 'icm.open';
    tooltip.appendMarkdown(`- Lessons: ${state.lessons.length}\n`);
    tooltip.appendMarkdown(
      state.graph.exists
        ? `- Graph: ${state.graph.nodes} nodes, ${state.graph.edges} edges, ${formatAge(state.graph.updatedAt)}\n`
        : '- Graph: not built\n',
    );
    tooltip.appendMarkdown(`- Harness: ${state.harness ?? 'unknown'}\n`);
    this.item.tooltip = tooltip;
  }
}
