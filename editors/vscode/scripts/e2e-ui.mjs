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

async function waitFor(fn, timeoutMs = 10000, stepMs = 100) {
  const deadline = Date.now() + timeoutMs;
  let last;
  while (Date.now() < deadline) {
    try {
      last = await fn();
      if (last) return last;
    } catch {
      // not ready yet
    }
    await sleep(stepMs);
  }
  return last;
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

async function findGraphFrame(win, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    for (const frame of win.frames()) {
      if (frame.isDetached()) continue;
      try {
        if (await frame.locator('#canvas').first().isVisible({ timeout: 250 })) return frame;
      } catch {
        // not the graph frame
      }
    }
    await sleep(200);
  }
  return null;
}

async function launchVSCode({ executablePath, env, userDataDir, extensionsDir, workspace, settings }) {
  fs.mkdirSync(path.join(userDataDir, 'User'), { recursive: true });
  fs.writeFileSync(path.join(userDataDir, 'User', 'settings.json'), JSON.stringify(settings, null, 2));
  const app = await electron.launch({
    executablePath,
    args: [
      `--extensionDevelopmentPath=${extRoot}`,
      '--disable-extensions',
      '--disable-updates',
      '--disable-telemetry',
      '--skip-welcome',
      '--skip-release-notes',
      '--disable-gpu',
      '--no-sandbox',
      '--disable-dev-shm-usage',
      '--use-mock-keychain',
      '--password-store=basic',
      '--use-inmemory-secretstorage',
      `--user-data-dir=${userDataDir}`,
      `--extensions-dir=${extensionsDir}`,
      workspace,
    ],
    env,
    timeout: 60000,
  });
  const win = await app.firstWindow({ timeout: 60000 });
  await win.locator('.monaco-workbench').waitFor({ timeout: 60000 });
  return { app, win };
}

async function openSidebar(win) {
  const icmButton = win.locator('.activitybar .action-item').filter({
    has: win.locator('[aria-label*="ICM"]'),
  });
  await icmButton.first().waitFor({ timeout: 30000 });
  await icmButton.first().click();
  return findSidebarFrame(win, 20000);
}

async function resizeWindow(app, width, height) {
  await app.evaluate(
    ({ BrowserWindow }, size) => {
      const windows = BrowserWindow.getAllWindows();
      if (windows[0]) windows[0].setContentSize(size.width, size.height);
    },
    { width, height },
  );
  await sleep(700);
}

async function scrollToTabs(sidebar) {
  await sidebar.evaluate(() => {
    const topbar = document.querySelector('.topbar');
    const tabs = document.querySelector('.tabs');
    if (!tabs) return;
    const offset = topbar ? topbar.getBoundingClientRect().height + 2 : 0;
    window.scrollTo(0, tabs.getBoundingClientRect().top + window.scrollY - offset);
  });
  await sleep(200);
}

async function captureSidebar(win, sidebar, name, { atTabs = false } = {}) {
  if (atTabs) {
    await scrollToTabs(sidebar);
  } else {
    await sidebar.evaluate(() => window.scrollTo(0, 0));
    await sleep(200);
  }
  // The sidebar pane includes the VS Code title bar (24 CSS px). Leave it out.
  const box = await win
    .locator('.part.sidebar')
    .first()
    .boundingBox({ timeout: 2000 })
    .catch(() => null);
  let clip = null;
  if (box && box.width > 100 && box.height > 100) {
    clip = { ...box, y: box.y + 24, height: box.height - 24 };
  }
  const started = Date.now();
  await win.screenshot({
    path: path.join(artifacts, name),
    ...(clip ? { clip } : {}),
    animations: 'disabled',
    caret: 'hide',
  });
  console.log(`shot - ${name} (${Date.now() - started} ms)`);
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

async function captureDocs({ executablePath, env, tmp, workspace, icmBin, theme }) {
  const light = theme.includes('Light');
  const userDataDir = path.join(tmp, light ? 'user-data-light' : 'user-data-docs');
  const { app, win } = await launchVSCode({
    executablePath,
    env,
    userDataDir,
    extensionsDir: path.join(tmp, 'extensions'),
    workspace,
    settings: {
      'icm.path': icmBin,
      'workbench.colorTheme': theme,
      'workbench.startupEditor': 'none',
      'security.workspace.trust.enabled': false,
      'icm.updatePolicy': 'off',
    },
  });
  try {
    await resizeWindow(app, 1440, 1060);
    await dismissToasts(win);
    const sidebar = await openSidebar(win);
    // Hide the transient overlay scrollbar so the docs shots stay clean.
    await sidebar.addStyleTag({ content: '::-webkit-scrollbar{display:none !important}' }).catch(() => {});
    const suffix = light ? '-light' : '';
    await captureSidebar(win, sidebar, `docs-stages${suffix}.png`);

    await sidebar.locator('#tab-lessons').click();
    await sidebar.locator('.lesson-list .lesson').first().waitFor({ timeout: 15000 });
    await sidebar.locator('.lesson-form textarea').fill('Verify the rollback path before each release');
    await sidebar.locator('.lesson-form select').selectOption('04-testing');
    await captureSidebar(win, sidebar, `docs-lessons${suffix}.png`, { atTabs: true });
    if (light) {
      await sidebar.locator('#tab-stages').click();
      await sidebar.getByRole('button', { name: 'Open graph', exact: true }).click();
      await win.locator('.tab .label-name').filter({ hasText: 'ICM Graph' }).first().waitFor({ timeout: 15000 });
      await sleep(1200);
      await win.mouse.move(720, 520).catch(() => {});
      await win.keyboard.press(process.platform === 'darwin' ? 'Meta+Alt+B' : 'Control+Alt+B').catch(() => {});
      await sleep(400);
      await win
        .evaluate(() => {
          document.querySelectorAll('.notifications-toasts .notification-toast').forEach((el) => el.remove());
        })
        .catch(() => {});
      await sleep(250);
      await win.screenshot({ path: path.join(artifacts, 'docs-graph-light.png') });
      return;
    }

    await sidebar.locator('#tab-tools').click();
    await sidebar.locator('button.group-toggle').first().waitFor({ timeout: 10000 });
    await captureSidebar(win, sidebar, 'docs-tools.png', { atTabs: true });

    await sidebar.locator('#tab-mcp').click();
    await sidebar.locator('.mcp-panel .card').first().waitFor({ timeout: 10000 });
    await sidebar
      .locator('.mcp-panel .card')
      .first()
      .locator('.panel-head .pill')
      .filter({ hasText: 'Ready' })
      .waitFor({ timeout: 15000 })
      .catch(() => {});
    await captureSidebar(win, sidebar, 'docs-mcp.png', { atTabs: true });

    await sidebar.locator('#tab-stages').click();
    await sidebar.getByRole('button', { name: 'Open graph', exact: true }).click();
    await win.locator('.tab .label-name').filter({ hasText: 'ICM Graph' }).first().waitFor({ timeout: 15000 });
    await sleep(1200);
    await win.mouse.move(720, 520).catch(() => {});
    // Close the secondary side bar and clear notices for a clean docs shot.
    await win.keyboard.press(process.platform === 'darwin' ? 'Meta+Alt+B' : 'Control+Alt+B').catch(() => {});
    await sleep(500);
    await win
      .evaluate(() => {
        document.querySelectorAll('.notifications-toasts .notification-toast').forEach((el) => el.remove());
      })
      .catch(() => {});
    await sleep(250);
    await win.screenshot({ path: path.join(artifacts, 'docs-graph.png') });
  } finally {
    await app.close().catch(() => {});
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
  // Seed a few realistic lessons so every screenshot and the Lessons view look useful.
  const seedLessons = [
    ['Run migrations in a transaction and verify the rollback path before release', '04-testing', true],
    ['Keep project config writes atomic so an interrupted save never leaves a half-written file', '03-implementation', false],
    ['Read the problem folder before editing code: constraints are cheaper to change early', '01-problem', false],
    ['Pin security and privacy decisions so trimming never removes them', '05-reflection', true],
  ];
  for (const [text, stage, pinned] of seedLessons) {
    runIcm(['remember', ...(pinned ? ['--pin'] : []), text, stage]);
  }

  const executablePath = await findVSCode();
  const perf = {};
  let app;
  let win;
  try {
    ({ app, win } = await launchVSCode({
      executablePath,
      env,
      userDataDir: path.join(tmp, 'user-data'),
      extensionsDir: path.join(tmp, 'extensions'),
      workspace,
      settings: {
        'icm.path': icmBin,
        'workbench.colorTheme': 'Default Dark Modern',
        'workbench.startupEditor': 'none',
        'security.workspace.trust.enabled': false,
      'icm.updatePolicy': 'off',
      },
    }));
    await dismissToasts(win);

    const openedAt = Date.now();
    const sidebar = await openSidebar(win);
    perf.sidebarReadyMs = Date.now() - openedAt;
    check('sidebar renders after clicking the activity bar icon', perf.sidebarReadyMs < 15000, `${perf.sidebarReadyMs} ms`);

    const brand = await sidebar.locator('.brand-title').textContent();
    check('sidebar shows the ICM brand', brand?.trim() === 'ICM Agent Memory', String(brand));
    const logo = await sidebar.locator('.brand-mark svg').first().evaluate((el) => {
      const rect = el.getBoundingClientRect();
      return { width: Math.round(rect.width), height: Math.round(rect.height), viewBox: el.getAttribute('viewBox') };
    });
    check(
      'sidebar brand icon fills its badge with the 16px viewBox',
      logo.width === 18 && logo.height === 18 && logo.viewBox === '0 0 16 16',
      JSON.stringify(logo),
    );
    await win.screenshot({ path: path.join(artifacts, 'sidebar-stages.png') });
    check('five ICM stages are listed', (await sidebar.locator('.stage-list > li').count()) === 5);
    const health = await sidebar.locator('.health .pill').first().textContent();
    check('setup health is healthy after init', health?.trim() === 'Healthy', String(health));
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
    await sidebar.locator('input[aria-label="Search lessons"]').fill('');
    await sidebar.locator('.lesson-list').filter({ hasText: lessonText }).waitFor({ timeout: 5000 });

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

    // MCP tab: honest states, provider, plan preview, apply, test, remove, and undo.
    await sidebar.locator('#tab-mcp').click();
    await sidebar.locator('.mcp-panel').waitFor({ timeout: 10000 });
    const mcpSummary = (await sidebar.locator('.mcp-summary').innerText()).replace(/\s+/g, ' ');
    check('MCP summary separates configured, verified, and needs attention', /configured, .*verified, .*needs attention/.test(mcpSummary), mcpSummary);
    const mcpChips = await sidebar.locator('.mcp-panel .tool-chips .chip').allTextContents();
    check(
      'MCP tab lists the server tools',
      mcpChips.some((c) => c.includes('recall_lessons')) && mcpChips.some((c) => c.includes('remember_lesson')),
      mcpChips.join(','),
    );
    const idePill = await sidebar.locator('.mcp-ide .panel-head .pill').textContent();
    check('editor MCP provider is registered', idePill?.trim() === 'Provider registered', String(idePill));
    await sidebar.getByRole('button', { name: 'Test MCP server' }).click();
    const mcpResult = sidebar.locator('.result').filter({ hasText: 'MCP server:' });
    await mcpResult.filter({ hasText: 'recall_lessons' }).waitFor({ timeout: 15000 });
    const mcpResultText = (await mcpResult.innerText()).trim();
    check('Test MCP server runs the handshake and tools', mcpResultText.includes('41 tools') && mcpResultText.includes('recall_lessons ok'), mcpResultText.slice(0, 140));

    await sidebar.getByRole('button', { name: 'Write .vscode/mcp.json (shared)' }).click();
    await sidebar.locator('.mcp-plan').waitFor({ timeout: 10000 });
    const planText = await sidebar.locator('.mcp-plan').innerText();
    check('MCP plan preview shows files and diff', planText.includes('.vscode/mcp.json') && planText.includes('--root'), planText.slice(0, 200));
    await sidebar.locator('.mcp-apply-plan').click();
    const mcpConfigPath = path.join(workspace, '.vscode', 'mcp.json');
    await waitFor(() => fs.existsSync(mcpConfigPath), 10000);
    const mcpConfig = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    check(
      'MCP connect writes .vscode/mcp.json with --root',
      Boolean(mcpConfig.servers?.icm) &&
        mcpConfig.servers.icm.type === 'stdio' &&
        mcpConfig.servers.icm.args?.[0] === 'mcp' &&
        mcpConfig.servers.icm.args?.includes('--root') &&
        mcpConfig.servers.icm.args?.includes(workspace),
      JSON.stringify(mcpConfig.servers?.icm),
    );
    const vscodeRow = sidebar.locator('.mcp-agent[data-mcp-agent="vscode"]');
    await vscodeRow.locator('.mcp-disconnect').waitFor({ timeout: 10000 });
    const rowPill = await vscodeRow.locator('.mcp-target-head .pill').last().textContent();
    check('MCP duplicate provider and project config shows Needs attention', rowPill?.trim() === 'Needs attention', String(rowPill));

    await vscodeRow.locator('.mcp-disconnect').click();
    await waitFor(async () => {
      const data = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
      return !data.servers?.icm;
    }, 10000);
    const afterRemove = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    check('MCP disconnect removes only the icm entry', !afterRemove.servers?.icm, JSON.stringify(afterRemove.servers));

    await sidebar.locator('.mcp-undo').click();
    await waitFor(async () => {
      const data = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
      return Boolean(data.servers?.icm);
    }, 10000);
    const restored = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    check('MCP undo restores the config entry', Boolean(restored.servers?.icm));
    await vscodeRow.locator('.mcp-disconnect').click();
    await waitFor(async () => {
      const data = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
      return !data.servers?.icm;
    }, 10000);
    await sidebar.evaluate(() => window.scrollTo(0, 0));
    await sleep(200);
    await win.screenshot({ path: path.join(artifacts, 'sidebar-mcp.png') });
    await win.screenshot({ path: path.join(artifacts, 'mcp-e2e.png') });

    // Open the graph snapshot panel.
    await sidebar.locator('#tab-stages').click();
    await sidebar.getByRole('button', { name: 'Open graph', exact: true }).click();
    await win.locator('.tab .label-name').filter({ hasText: 'ICM Graph' }).first().waitFor({ timeout: 15000 });
    check('graph panel opens in an editor tab', true);
    const graphFrame = await findGraphFrame(win, 15000);
    check('graph panel renders the dashboard', graphFrame !== null);
    const graphTheme = await graphFrame.evaluate(() => document.documentElement.getAttribute('data-theme'));
    const graphHost = await graphFrame.evaluate(() => document.documentElement.getAttribute('data-host'));
    check('graph dashboard follows the VS Code theme', graphTheme === 'dark' && graphHost === 'vscode', `${graphTheme}/${graphHost}`);
    await sleep(1500);
    await dismissToasts(win);
    await win.screenshot({ path: path.join(artifacts, 'ui-e2e.png') });

    // Clean, seeded screenshots for the docs: dark theme first, then light theme.
    await app.close().catch(() => {});
    app = undefined;
    await captureDocs({ executablePath, env, tmp, workspace, icmBin, theme: 'Default Dark Modern' });
    await captureDocs({ executablePath, env, tmp, workspace, icmBin, theme: 'Default Light Modern' });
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
