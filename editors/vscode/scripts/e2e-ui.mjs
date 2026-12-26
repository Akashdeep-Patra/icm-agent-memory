// End-to-end UI test: launches a real VS Code window with the unpacked
// extension, drives the sidebar through Playwright, and checks files on disk.
//
// Requirements:
//   - A built icm binary. Default: <repo>/bin/icm (override with ICM_BIN).
//   - VS Code stable. Set VSCODE_EXECUTABLE, or have it installed in a common
//     location, or let @vscode/test-electron download it (used in CI).
//
// Usage: npm run test:e2e:ui
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { _electron as electron } from 'playwright-core';

const extRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = path.resolve(extRoot, '..', '..');
const icmName = process.platform === 'win32' ? 'icm.exe' : 'icm';
const icmBin = process.env.ICM_BIN || path.join(repoRoot, 'bin', icmName);
const artifacts = path.join(extRoot, 'out', 'e2e');

function fail(message) {
  console.error(`FAIL - ${message}`);
  process.exitCode = 1;
}

function check(name, condition, detail = '') {
  if (!condition) {
    fail(`${name}${detail ? `: ${detail}` : ''}`);
    throw new Error(`check failed: ${name}`);
  }
  console.log(`ok   - ${name}`);
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitForFile(file, needle, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  let last = '';
  while (Date.now() < deadline) {
    try {
      last = fs.readFileSync(file, 'utf8');
      if (last.includes(needle)) return last;
    } catch {
      // file may not exist yet
    }
    await sleep(150);
  }
  return last;
}

async function findVSCode() {
  if (process.env.VSCODE_EXECUTABLE) return process.env.VSCODE_EXECUTABLE;
  const candidates = [];
  if (process.platform === 'darwin') {
    candidates.push(
      path.join(os.homedir(), 'Applications/Visual Studio Code.app/Contents/MacOS/Code'),
      '/Applications/Visual Studio Code.app/Contents/MacOS/Code',
    );
  } else if (process.platform === 'linux') {
    candidates.push('/usr/share/code/code', '/usr/bin/code');
  }
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) return candidate;
  }
  console.log('Downloading VS Code for the UI test (no local install found)...');
  const { downloadAndUnzipVSCode } = await import('@vscode/test-electron');
  return downloadAndUnzipVSCode('stable');
}

async function findSidebarFrame(win, timeoutMs = 20000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    for (const frame of win.frames()) {
      if (frame.isDetached()) continue;
      try {
        if (await frame.locator('.tabs').first().isVisible({ timeout: 250 })) return frame;
      } catch {
        // not the sidebar frame
      }
    }
    await sleep(200);
  }
  throw new Error('ICM sidebar webview did not render initialized state');
}

async function dismissToasts(win) {
  try {
    const buttons = win.locator('.notifications-toasts .codicon-close');
    const count = await buttons.count();
    for (let i = count - 1; i >= 0; i--) {
      await buttons.nth(i).click({ timeout: 500 }).catch(() => {});
    }
  } catch {
    // notifications are optional
  }
}

async function main() {
  if (!fs.existsSync(icmBin)) {
    console.error(`Missing icm binary at ${icmBin}. Build it first: make build (or set ICM_BIN).`);
    process.exit(1);
  }
  fs.mkdirSync(artifacts, { recursive: true });

  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-vscode-e2e-'));
  const workspace = path.join(tmp, 'workspace');
  fs.mkdirSync(workspace);
  fs.writeFileSync(
    path.join(workspace, 'main.go'),
    'package main\n\nfunc main() { Helper() }\n\nfunc Helper() {}\n',
  );
  const env = {
    ...process.env,
    PATH: `${path.dirname(icmBin)}${path.delimiter}${process.env.PATH ?? ''}`,
  };
  const runIcm = (args) => execFileSync(icmBin, args, { cwd: workspace, env, encoding: 'utf8' });
  runIcm(['init', '--harness', 'agents']);
  runIcm(['graph', 'update', '.']);

  const executablePath = await findVSCode();
  const perf = {};
  let app;
  let win;
  try {
    app = await electron.launch({
      executablePath,
      args: [
        `--extensionDevelopmentPath=${extRoot}`,
        '--disable-extensions',
        '--disable-workspace-trust',
        '--disable-updates',
        '--disable-telemetry',
        '--skip-welcome',
        '--skip-release-notes',
        '--disable-gpu',
        '--no-sandbox',
        '--disable-dev-shm-usage',
        `--user-data-dir=${path.join(tmp, 'user-data')}`,
        `--extensions-dir=${path.join(tmp, 'extensions')}`,
        workspace,
      ],
      env,
      timeout: 60000,
    });
    win = await app.firstWindow({ timeout: 60000 });
    await win.locator('.monaco-workbench').waitFor({ timeout: 60000 });
    await dismissToasts(win);

    const icmButton = win.locator('.activitybar .action-item').filter({
      has: win.locator('[aria-label*="ICM"]'),
    });
    await icmButton.first().waitFor({ timeout: 30000 });
    const openedAt = Date.now();
    await icmButton.first().click();
    const sidebar = await findSidebarFrame(win, 20000);
    perf.sidebarReadyMs = Date.now() - openedAt;
    check('sidebar renders after clicking the activity bar icon', perf.sidebarReadyMs < 15000, `${perf.sidebarReadyMs} ms`);

    const brand = await sidebar.locator('.brand-title').textContent();
    check('sidebar shows the ICM brand', brand?.trim() === 'ICM Agent Memory', String(brand));
    await win.screenshot({ path: path.join(artifacts, 'sidebar-stages.png') });
    check('five ICM stages are listed', (await sidebar.locator('.stage-list > li').count()) === 5);
    const health = await sidebar.locator('.health .pill').first().textContent();
    check('setup health is healthy after init', health?.trim() === 'healthy', String(health));
    const statusBar = await win.locator('.statusbar').innerText();
    check('status bar shows ICM state', statusBar.includes('ICM:'), statusBar.slice(0, 80));

    // Save a pinned lesson through the Lessons tab form.
    await sidebar.locator('#tab-lessons').click();
    const lessonText = 'E2E lesson: run migrations before the integration suite';
    await sidebar.locator('.lesson-form textarea').fill(lessonText);
    await sidebar.locator('.lesson-form select').selectOption('04-testing');
    await sidebar.locator('.lesson-form input[type="checkbox"]').check();
    const saveAt = Date.now();
    await sidebar.locator('.lesson-form button[type="submit"]').click();
    await sidebar.locator('.result').filter({ hasText: 'Saved pinned lesson' }).waitFor({ timeout: 15000 });
    perf.saveLessonMs = Date.now() - saveAt;
    check('saving a lesson shows a success result', perf.saveLessonMs < 8000, `${perf.saveLessonMs} ms`);
    await sidebar.locator('.lesson-list').filter({ hasText: lessonText }).waitFor({ timeout: 10000 });
    const lessonsFile = path.join(workspace, 'graphify-out', 'memory', 'LESSONS.md');
    const lessonsMd = await waitForFile(lessonsFile, lessonText);
    check('lesson is written to LESSONS.md', lessonsMd.includes(lessonText));
    const lessonLine = lessonsMd.split('\n').find((line) => line.includes(lessonText)) ?? '';
    check('lesson keeps its stage and pin marker', lessonLine.includes('[04-testing]') && lessonLine.includes('[pinned]'), lessonLine);

    // Search filter.
    await sidebar.locator('input[aria-label="Search lessons"]').fill('zzz-no-such-lesson');
    await sidebar.locator('.empty').filter({ hasText: 'No lessons match your filter.' }).waitFor({ timeout: 5000 });
    await sidebar.locator('input[aria-label="Search lessons"]').fill('migrations');
    await sidebar.locator('.lesson-list').filter({ hasText: lessonText }).waitFor({ timeout: 5000 });
    check('lesson search filters the list', true);

    // Clicking a lesson opens LESSONS.md at the lesson line.
    await sidebar.locator('.lesson-list .lesson').first().click();
    await win.locator('.tab .label-name').filter({ hasText: 'LESSONS.md' }).first().waitFor({ timeout: 10000 });
    check('clicking a lesson opens LESSONS.md', true);
    await win.keyboard.press(process.platform === 'darwin' ? 'Meta+W' : 'Control+W');

    // Run session brief from the Stages tab.
    await sidebar.locator('#tab-stages').click();
    await sidebar.getByRole('button', { name: 'Run icm session' }).click();
    await sidebar.locator('.result').filter({ hasText: 'Session brief' }).waitFor({ timeout: 15000 });
    check('session brief runs from the sidebar', true);

    // Run a tool from the Tools tab.
    await sidebar.locator('#tab-tools').click();
    await sidebar.locator('button.group-toggle').filter({ hasText: 'Maintenance' }).click();
    const statusRow = sidebar.locator('.tool-row').filter({ hasText: 'Show project root, harness' });
    await statusRow.getByRole('button', { name: 'Run', exact: true }).click();
    await sidebar.locator('.result').filter({ hasText: 'Status' }).waitFor({ timeout: 15000 });
    check('tools tab runs a command', true);

    // The Connect card offers the VS Code harness and explains what it adds.
    // The connect command itself is covered by the Go integration tests.
    const harnessOptions = await sidebar.locator('#connect-harness option').allTextContents();
    check('connect picker includes the VS Code harness', harnessOptions.some((o) => o.trim().startsWith('vscode')), harnessOptions.join(','));
    await sidebar.locator('#connect-harness').selectOption('vscode');
    await sidebar.locator('.hint').filter({ hasText: '.github/copilot-instructions.md' }).waitFor({ timeout: 5000 });
    check('connect card explains the VS Code files', true);

    // MCP tab: test the local stdio server, connect a project config, and remove it.
    await sidebar.locator('#tab-mcp').click();
    await sidebar.locator('.mcp-panel').waitFor({ timeout: 10000 });
    const mcpPill = await sidebar.locator('.mcp-panel .card').first().locator('.panel-head .pill').textContent();
    check('MCP server probe reports ready', mcpPill?.trim() === 'ready', String(mcpPill));
    const mcpChips = await sidebar.locator('.mcp-panel .tool-chips .chip').allTextContents();
    check(
      'MCP tab lists the server tools',
      mcpChips.some((c) => c.includes('recall_lessons')) && mcpChips.some((c) => c.includes('remember_lesson')),
      mcpChips.join(','),
    );
    const idePill = await sidebar.locator('.mcp-ide .panel-head .pill').textContent();
    check('editor MCP provider is registered', idePill?.trim() === 'registered', String(idePill));
    await sidebar.getByRole('button', { name: 'Test MCP server' }).click();
    const mcpResult = sidebar.locator('.result').filter({ hasText: 'MCP server:' });
    await mcpResult.filter({ hasText: 'recall_lessons' }).waitFor({ timeout: 15000 });
    const mcpResultText = (await mcpResult.innerText()).trim();
    check('Test MCP server runs the handshake and tools', mcpResultText.includes('3 tools') && mcpResultText.includes('recall_lessons ok'), mcpResultText.slice(0, 140));

    const vscodeRow = sidebar.locator('.mcp-target[data-mcp-target="vscode"]');
    await vscodeRow.locator('.mcp-connect').click();
    await vscodeRow.locator('.mcp-disconnect').waitFor({ timeout: 10000 });
    const mcpConfigPath = path.join(workspace, '.vscode', 'mcp.json');
    const mcpConfig = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    check(
      'MCP connect writes .vscode/mcp.json',
      Boolean(mcpConfig.servers?.icm) && mcpConfig.servers.icm.type === 'stdio' && mcpConfig.servers.icm.args?.[0] === 'mcp',
      JSON.stringify(mcpConfig.servers?.icm),
    );
    const rowPill = await vscodeRow.locator('.mcp-target-head .pill').last().textContent();
    check('MCP row shows connected after connect', rowPill?.trim() === 'connected', String(rowPill));

    await vscodeRow.locator('.mcp-disconnect').click();
    await vscodeRow.locator('.mcp-connect').waitFor({ timeout: 10000 });
    const afterRemove = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    check('MCP disconnect removes only the icm entry', !afterRemove.servers?.icm, JSON.stringify(afterRemove.servers));

    await vscodeRow.locator('.mcp-connect').click();
    await vscodeRow.locator('.mcp-disconnect').waitFor({ timeout: 10000 });
    const reconnected = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    check('MCP connect can be repeated', Boolean(reconnected.servers?.icm));
    await sidebar.evaluate(() => window.scrollTo(0, 0));
    await sleep(200);
    await win.screenshot({ path: path.join(artifacts, 'sidebar-mcp.png') });
    await win.screenshot({ path: path.join(artifacts, 'mcp-e2e.png') });

    // Open the graph snapshot panel.
    await sidebar.locator('#tab-stages').click();
    await sidebar.getByRole('button', { name: 'Open graph', exact: true }).click();
    await win.locator('.tab .label-name').filter({ hasText: 'ICM Graph' }).first().waitFor({ timeout: 15000 });
    check('graph panel opens in an editor tab', true);

    await win.screenshot({ path: path.join(artifacts, 'ui-e2e.png') });
  } catch (err) {
    if (win) await win.screenshot({ path: path.join(artifacts, 'ui-e2e-failure.png') }).catch(() => {});
    throw err;
  } finally {
    if (app) await app.close().catch(() => {});
    fs.rmSync(tmp, { recursive: true, force: true });
  }

  console.log(
    `perf - sidebar ready ${perf.sidebarReadyMs} ms, save lesson ${perf.saveLessonMs} ms (budget 15000 / 8000 ms)`,
  );
  console.log('UI E2E passed.');
}

main().catch((err) => {
  console.error(err instanceof Error ? err.message : String(err));
  process.exitCode = 1;
});
