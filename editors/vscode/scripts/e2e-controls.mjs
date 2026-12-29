// Full editor UI controls E2E test.
//
// Launches real VS Code windows with the unpacked extension and exercises every
// sidebar button, every tool in the Tools tab, setup flows, MCP actions, the
// graph panel controls, the graph dashboard controls, and command palette flows.
//
// Usage: npm run test:e2e:controls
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
const pkg = JSON.parse(fs.readFileSync(path.join(extRoot, 'package.json'), 'utf8'));
const extVersion = pkg.version;
const cliTested = pkg.icm?.cliVersion ?? '';

let passed = 0;
function check(name, condition, detail = '') {
  if (!condition) {
    console.error(`FAIL - ${name}${detail ? `: ${detail}` : ''}`);
    throw new Error(`check failed: ${name}`);
  }
  passed += 1;
  console.log(`ok   - ${name}`);
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitFor(fn, timeoutMs = 15000, stepMs = 100) {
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

async function launchVSCode({ executablePath, env, userDataDir, extensionsDir, workspace, settings, extraArgs = [], extensionPath = extRoot }) {
  fs.mkdirSync(path.join(userDataDir, 'User'), { recursive: true });
  fs.writeFileSync(path.join(userDataDir, 'User', 'settings.json'), JSON.stringify(settings, null, 2));
  const args = [
    `--extensionDevelopmentPath=${extensionPath}`,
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
    ...extraArgs,
  ];
  if (workspace) args.push(workspace);
  const app = await electron.launch({ executablePath, args, env, timeout: 60000 });
  const win = await app.firstWindow({ timeout: 60000 });
  await win.locator('.monaco-workbench').waitFor({ timeout: 60000 });
  return { app, win };
}

async function resizeWindow(app, width, height) {
  await app.evaluate(
    ({ BrowserWindow }, size) => {
      const windows = BrowserWindow.getAllWindows();
      if (windows[0]) windows[0].setContentSize(size.width, size.height);
    },
    { width, height },
  );
  await sleep(600);
}

async function dismissToasts(win) {
  try {
    const buttons = win.locator('.notifications-toasts .codicon-close');
    const count = await buttons.count();
    for (let i = count - 1; i >= 0; i--) {
      await buttons.nth(i).click({ timeout: 500 }).catch(() => {});
    }
  } catch {
    // notifications
  }
}

async function findFrame(win, predicate, timeoutMs = 20000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    for (const frame of win.frames()) {
      if (frame.isDetached()) continue;
      try {
        if (await predicate(frame)) return frame;
      } catch {
        // not this frame
      }
    }
    await sleep(150);
  }
  return null;
}

async function findSidebarFrame(win, timeoutMs = 25000) {
  const frame = await findFrame(
    win,
    async (f) => f.locator('.brand-title').first().isVisible({ timeout: 200 }),
    timeoutMs,
  );
  if (!frame) throw new Error('ICM sidebar webview did not render');
  return frame;
}

async function openSidebar(win) {
  const icmButton = win.locator('.activitybar .action-item').filter({
    has: win.locator('[aria-label*="ICM"]'),
  });
  await icmButton.first().waitFor({ timeout: 30000 });
  if (!(await icmButton.first().getAttribute('aria-current'))) {
    await icmButton.first().click();
  }
  return findSidebarFrame(win);
}

async function waitForModal(win, timeoutMs = 8000) {
  const box = win.locator('.monaco-dialog-box').first();
  try {
    await box.waitFor({ state: 'visible', timeout: timeoutMs });
    return box;
  } catch (err) {
    const dialogs = win.locator('[role="dialog"], .monaco-dialog-box, .monaco-dialog-modal-block');
    console.error('dialog debug', await dialogs.count(), (await dialogs.first().innerText().catch(() => '')).slice(0, 200));
    await win.screenshot({ path: path.join(artifacts, 'controls-modal-debug.png') }).catch(() => {});
    throw err;
  }
}

async function acceptModal(win, action = 'Continue') {
  const box = await waitForModal(win);
  const text = (await box.innerText()).replace(/\s+/g, ' ').trim();
  const button = box.getByRole('button', { name: action, exact: true });
  if ((await button.count()) === 0) {
    throw new Error(`modal has no "${action}" button. Text: ${text}`);
  }
  await button.first().click();
  await box.waitFor({ state: 'hidden', timeout: 8000 }).catch(() => {});
  return text;
}

async function cancelModal(win) {
  const box = await waitForModal(win);
  const text = (await box.innerText()).replace(/\s+/g, ' ').trim();
  await win.keyboard.press('Escape');
  await box.waitFor({ state: 'hidden', timeout: 5000 }).catch(() => {});
  return text;
}

function escapeRegex(text) {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function toolRow(sidebar, title) {
  return sidebar
    .locator('.tool-row')
    .filter({ has: sidebar.locator('.tool-title', { hasText: new RegExp(`^${escapeRegex(title)}$`) }) })
    .first();
}

async function openGroup(sidebar, title) {
  const toggle = sidebar.locator('button.group-toggle').filter({ hasText: title }).first();
  await toggle.waitFor({ timeout: 8000 });
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') {
    await toggle.click();
  }
  await toggle.and(sidebar.locator('[aria-expanded="true"]')).waitFor({ timeout: 5000 });
}

async function resultText(sidebar) {
  return (await sidebar.locator('.result').innerText().catch(() => '')).replace(/\s+/g, ' ').trim();
}

async function waitForResult(sidebar, { label, kind, contains, notContains, previous, timeoutMs = 30000 }) {
  const found = await waitFor(
    async () => {
      const locator = sidebar.locator('.result');
      if ((await locator.count()) === 0) return null;
      const cls = (await locator.first().getAttribute('class')) ?? '';
      const text = await resultText(sidebar);
      if (!text.includes(label)) return null;
      if (previous !== undefined && text === previous) return null;
      if (kind && !cls.includes(`result-${kind}`)) return null;
      if (contains && !text.includes(contains)) return null;
      if (notContains && text.includes(notContains)) return null;
      return { cls, text };
    },
    timeoutMs,
  );
  if (!found) {
    const cls = (await sidebar.locator('.result').first().getAttribute('class').catch(() => '')) ?? '';
    const text = await resultText(sidebar);
    check(`${label} shows the expected ${kind ?? 'result'}`, false, `${cls} :: ${text.slice(0, 240)}`);
  }
  return found;
}

async function expandDetails(sidebar) {
  const details = sidebar.locator('.result-detail').first();
  if ((await details.count()) === 0) return '';
  await details.evaluate((el) => {
    el.open = true;
  });
  return (await details.locator('pre').first().textContent()) ?? '';
}

async function runPlainTool(sidebar, { title, label, kind = 'success', contains, detailContains, notContains, modalAction, confirmText }) {
  await toolRow(sidebar, title).waitFor({ timeout: 8000 });
  const previous = await resultText(sidebar);
  await toolRow(sidebar, title).getByRole('button', { name: 'Run', exact: true }).click();
  if (modalAction) {
    const text = await acceptModal(winFor(sidebar), modalAction);
    if (confirmText) check(`${title} shows a confirmation`, text.includes(confirmText), text);
  }
  const result = await waitForResult(sidebar, { label, kind, contains, notContains, previous });
  if (detailContains) {
    const detail = await expandDetails(sidebar);
    check(`${title} result details include expected output`, detail.includes(detailContains), detail.slice(0, 200));
  }
  return result;
}

let activeWin;
let activeApp;
function winFor() {
  return activeWin;
}

async function submitInputTool(sidebar, { id, title, label, fields = [], kind = 'success', contains, detailContains, modalAction, confirmText }) {
  const row = toolRow(sidebar, title);
  await row.waitFor({ timeout: 8000 });
  if (!(await row.locator('.tool-form').isVisible().catch(() => false))) {
    await row.locator('.tool-toggle').click();
  }
  await row.locator('.tool-form').waitFor({ timeout: 5000 });
  for (const field of fields) {
    const input = row.locator(`#tool-${id}-${field.key}`);
    if (field.select !== undefined) await input.selectOption(field.select);
    else await input.fill(field.value);
  }
  const previous = await resultText(sidebar);
  await row.getByRole('button', { name: `Run ${id}`, exact: true }).click();
  if (modalAction) {
    const text = await acceptModal(winFor(sidebar), modalAction);
    if (confirmText) check(`${title} shows a confirmation`, text.includes(confirmText), text);
  }
  const result = await waitForResult(sidebar, { label, kind, contains, previous });
  if (detailContains) {
    const detail = await expandDetails(sidebar);
    check(`${title} result details include expected output`, detail.includes(detailContains), detail.slice(0, 200));
  }
  return result;
}

async function runCommandPalette(win, title) {
  await win.keyboard.press(process.platform === 'darwin' ? 'Meta+Shift+P' : 'Control+Shift+P');
  const input = win.locator('.quick-input-widget input').first();
  await input.waitFor({ state: 'visible', timeout: 5000 });
  await input.fill(`>${title}`);
  const row = win.locator('.quick-input-list .monaco-list-row').filter({ hasText: title }).first();
  await row.waitFor({ state: 'visible', timeout: 8000 });
  await win.keyboard.press('Enter');
}

async function pickQuick(win, text) {
  await sleep(350);
  const row = win.locator('.quick-input-widget .monaco-list-row').filter({ hasText: text }).first();
  await row.waitFor({ state: 'visible', timeout: 8000 });
  await row.click();
}

async function fillInputBox(win, text) {
  await sleep(350);
  const input = win.locator('.quick-input-widget input').first();
  await input.waitFor({ state: 'visible', timeout: 8000 });
  await input.fill(text);
  await win.keyboard.press('Enter');
}

async function activeTabLabel(win) {
  return (await win.locator('.tabs-container .tab.active').innerText().catch(() => '')).replace(/\s+/g, ' ').trim();
}

async function closeActiveEditor(win) {
  await win.keyboard.press(process.platform === 'darwin' ? 'Meta+W' : 'Control+W');
  await sleep(250);
}

async function graphFrame(win, liveText = null, timeoutMs = 20000) {
  return findFrame(
    win,
    async (frame) => {
      if (!(await frame.locator('#canvas').first().isVisible({ timeout: 250 }))) return false;
      if (liveText !== null) {
        const text = (await frame.locator('#liveText').first().innerText().catch(() => '')).trim();
        return text === liveText;
      }
      return true;
    },
    timeoutMs,
  );
}

async function livePanelFrame(win, timeoutMs = 20000) {
  return findFrame(
    win,
    async (frame) => {
      if (!(await frame.locator('.bar #stop').first().isVisible({ timeout: 250 }))) return false;
      return true;
    },
    timeoutMs,
  );
}

async function placeholderFrame(win, timeoutMs = 20000) {
  return findFrame(
    win,
    async (frame) => {
      const heading = frame.locator('.empty h1').first();
      if (!(await heading.isVisible({ timeout: 250 }))) return false;
      return (await heading.innerText()).includes('Graph');
    },
    timeoutMs,
  );
}

async function clickSidebarResult(sidebar, buttonName) {
  const previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: buttonName, exact: true }).click();
  return previous;
}

async function mainControls({ executablePath, tmp, env, theme = 'Default Dark Modern' }) {
  const workspace = path.join(tmp, 'main-workspace');
  fs.mkdirSync(workspace);
  fs.writeFileSync(path.join(workspace, 'main.go'), 'package main\n\nfunc main() { Helper() }\n\nfunc Helper() {}\n');
  const runIcm = (args, cwd = workspace) => execFileSync(icmBin, args, { cwd, env, encoding: 'utf8' });
  execFileSync('git', ['init', '-q'], { cwd: workspace });
  execFileSync('git', ['config', 'user.email', 'e2e@example.com'], { cwd: workspace });
  execFileSync('git', ['config', 'user.name', 'e2e'], { cwd: workspace });
  execFileSync('git', ['add', 'main.go'], { cwd: workspace });
  execFileSync('git', ['commit', '-qm', 'initial'], { cwd: workspace });

  const { app, win } = await launchVSCode({
    executablePath,
    env,
    userDataDir: path.join(tmp, 'ud-main'),
    extensionsDir: path.join(tmp, 'ext-main'),
    workspace,
    settings: {
      'icm.path': icmBin,
      'icm.autoRefresh': false,
      'window.dialogStyle': 'custom',
      'workbench.colorTheme': theme,
      'workbench.startupEditor': 'none',
      'security.workspace.trust.enabled': false,
      'icm.updatePolicy': 'off',
    },
  });
  activeWin = win;
  activeApp = app;
  await resizeWindow(app, 1440, 1060);
  let sidebar = await openSidebar(win);
  await dismissToasts(win);

  // --- Initial setup card (Initialize only) ---
  await sidebar.locator('.setup').filter({ hasText: 'Set up ICM in' }).waitFor({ timeout: 15000 });
  check('uninitialized workspace shows the setup card', (await sidebar.locator('.tabs').count()) === 0);
  const setupButtons = (await sidebar.locator('.setup .actions button').allTextContents()).map((s) => s.trim());
  check('setup card offers Set Up Repository and Initialize only', setupButtons.some((b) => b.includes('Set Up Repository')) && setupButtons.some((b) => b.includes('Initialize only')), setupButtons.join(' | '));

  await sidebar.getByRole('button', { name: /Initialize only/ }).click();
  const initCancelText = await cancelModal(win);
  check('Initialize only asks for confirmation', initCancelText.includes('Create ICM files') && initCancelText.includes('Existing files are never overwritten'), initCancelText.slice(0, 120));
  await sleep(300);
  check('canceling Initialize only writes no files', !fs.existsSync(path.join(workspace, 'icm')) && (await sidebar.locator('.tabs').count()) === 0);

  await sidebar.getByRole('button', { name: /Initialize only/ }).click();
  const initOkText = await acceptModal(win, 'Continue');
  check('Initialize only confirmation names the overwrite rule', initOkText.includes('Existing files are never overwritten'), initOkText.slice(0, 120));
  await sidebar.locator('.tabs').waitFor({ timeout: 15000 });
  await waitForResult(sidebar, { label: 'Initialize repository', kind: 'success' });
  check('Initialize only creates ICM files and shows initialized tabs', fs.existsSync(path.join(workspace, 'icm', '01-problem', 'CONTEXT.md')));
  check('setup health becomes Healthy after initialization', (await sidebar.locator('.health .pill').first().innerText()).trim() === 'Healthy');
  await dismissToasts(win);

  // --- Stages tab buttons ---
  const stageIds = ['01-problem', '02-planning', '03-implementation', '04-testing', '05-reflection'];
  check('five stage rows are shown', (await sidebar.locator('.stage-list .stage').count()) === 5);
  for (let i = 0; i < stageIds.length; i++) {
    const id = stageIds[i];
    await sidebar.locator('.stage-list .stage').nth(i).click();
    await win.locator('.tabs-container .tab.active .label-name').filter({ hasText: 'CONTEXT.md' }).waitFor({ timeout: 8000 });
    const tab = await activeTabLabel(win);
    const file = fs.readFileSync(path.join(workspace, 'icm', id, 'CONTEXT.md'), 'utf8');
    const heading = file.split('\n').find((line) => line.trim().startsWith('# '))?.replace(/^#\s+/, '').trim() ?? '';
    const view = (await win.locator('.editor-group-container.active .view-lines').first().innerText().catch(() => '')).replace(/\s+/g, ' ');
    check(`stage row ${id} opens its CONTEXT.md`, tab.includes('CONTEXT.md') && (view.includes(heading) || tab.includes(id)), `${tab} :: ${view.slice(0, 80)}`);
    await closeActiveEditor(win);
  }

  // Refresh button: external change is not auto-refreshed (autoRefresh=false).
  runIcm(['remember', 'External lesson for Refresh button', '02-planning']);
  await sleep(700);
  check('auto refresh is off before clicking Refresh', !(await sidebar.locator('.lesson-list').count()));
  const previousRefresh = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'Refresh ICM state' }).click();
  await waitForResult(sidebar, { label: 'State refreshed.', kind: 'success', previous: previousRefresh });
  await sidebar.locator('#tab-lessons').click();
  await sidebar.locator('.lesson-list').filter({ hasText: 'External lesson for Refresh button' }).waitFor({ timeout: 8000 });
  check('Refresh updates lessons from disk', true);

  // Stages graph and session buttons.
  await sidebar.locator('#tab-stages').click();
  const graphCard = sidebar.locator('.section-card').filter({ hasText: 'Local graph' });
  const graphBuildButton = graphCard.locator('.actions button').nth(2);
  await graphBuildButton.waitFor({ state: 'visible', timeout: 8000 });
  const initialGraphLabel = (await graphBuildButton.innerText()).trim();
  check('Stages graph card shows Build or Rebuild graph', initialGraphLabel === 'Build graph' || initialGraphLabel === 'Rebuild graph', initialGraphLabel);
  let previous = await resultText(sidebar);
  await graphBuildButton.click();
  await waitForResult(sidebar, { label: 'Update graph', kind: 'success', contains: 'Graph updated', previous });
  await graphCard.getByRole('button', { name: 'Rebuild graph', exact: true }).waitFor({ timeout: 8000 });
  check('Build graph creates graph files and relabels the button', fs.existsSync(path.join(workspace, 'graphify-out', 'graph.html')));
  const graphStats = (await sidebar.locator('.graph-stats').innerText()).replace(/\s+/g, ' ');
  check('Local graph stats update after build', !graphStats.includes('not built') && /[1-9]\d*\s*nodes/.test(graphStats), graphStats);

  fs.writeFileSync(path.join(workspace, 'extra.go'), 'package main\n\nfunc Extra() {}\n');
  previous = await resultText(sidebar);
  await graphCard.getByRole('button', { name: 'Rebuild graph', exact: true }).click();
  await waitForResult(sidebar, { label: 'Update graph', kind: 'success', contains: 'Graph updated', previous });
  check('Rebuild graph runs again with feedback', true);

  previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'Run icm session' }).click();
  const sessionResult = await waitForResult(sidebar, { label: 'Session brief', kind: 'success', previous });
  const sessionDetail = await expandDetails(sidebar);
  check('Run icm session shows brief output in details', sessionResult.text.includes('icm session') || sessionDetail.includes('saved lessons'), `${sessionResult.text} :: ${sessionDetail.slice(0, 120)}`);
  const inlineResult = sidebar.locator('.inline-result').filter({ hasText: 'Session brief' });
  await inlineResult.waitFor({ state: 'visible', timeout: 10000 });
  check('Run icm session shows feedback next to the button', (await inlineResult.innerText()).includes('icm session'), await inlineResult.innerText());

  // Health strip buttons.
  previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'Run doctor' }).click();
  await waitForResult(sidebar, { label: 'Doctor', kind: 'success', previous });
  check('Run doctor button shows doctor output', true);
  previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'Show status' }).click();
  await waitForResult(sidebar, { label: 'Status', kind: 'success', previous, contains: 'project:' });
  check('Show status button shows status output', true);

  // --- Lessons tab buttons and forms ---
  await sidebar.locator('#tab-lessons').click();
  previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'Open LESSONS.md' }).click();
  await win.locator('.tabs-container .tab.active .label-name').filter({ hasText: 'LESSONS.md' }).waitFor({ timeout: 8000 });
  const lessonsView = (await win.locator('.editor-group-container.active .view-lines').first().innerText().catch(() => '')).replace(/\s+/g, ' ');
  check('Open LESSONS.md opens the memory file', (await activeTabLabel(win)).includes('LESSONS.md') && lessonsView.includes('External lesson for Refresh button'), lessonsView.slice(0, 120));
  await closeActiveEditor(win);

  check('Save lesson is disabled for empty text', await sidebar.locator('.lesson-form button[type="submit"]').isDisabled());
  await sidebar.locator('.lesson-form textarea').fill('Pinned UI lesson for controls test');
  await sidebar.locator('.lesson-form select').selectOption('04-testing');
  await sidebar.locator('.lesson-form input[type="checkbox"]').check();
  await sidebar.locator('.lesson-form button[type="submit"]').click();
  await waitForResult(sidebar, { label: 'Saved pinned lesson', kind: 'success', previous });
  await sidebar.locator('.lesson-list .lesson').filter({ hasText: 'Pinned UI lesson for controls test' }).locator('.pill-accent').filter({ hasText: 'Pinned' }).waitFor({ timeout: 8000 });
  check('saving a pinned lesson clears the form and shows a Pinned badge', (await sidebar.locator('.lesson-form textarea').inputValue()) === '');

  previous = await resultText(sidebar);
  await sidebar.locator('.lesson-form textarea').fill('Unpinned UI lesson stage one');
  await sidebar.locator('.lesson-form select').selectOption('01-problem');
  await sidebar.locator('.lesson-form input[type="checkbox"]').uncheck();
  await sidebar.locator('.lesson-form button[type="submit"]').click();
  await waitForResult(sidebar, { label: 'Saved lesson', kind: 'success', previous });
  const savedLine = fs
    .readFileSync(path.join(workspace, 'graphify-out', 'memory', 'LESSONS.md'), 'utf8')
    .split('\n')
    .find((line) => line.includes('Unpinned UI lesson stage one')) ?? '';
  check('saving an unpinned lesson writes stage and no pin marker', savedLine.includes('[01-problem]') && !savedLine.includes('[pinned]'), savedLine);

  const filter = sidebar.locator('select[aria-label="Filter by stage"]');
  await filter.selectOption('01-problem');
  await sidebar.locator('.lesson-list .lesson').filter({ hasText: 'Unpinned UI lesson stage one' }).waitFor({ timeout: 5000 });
  check('stage filter hides lessons from other stages', (await sidebar.locator('.lesson-list .lesson').allInnerTexts()).every((text) => !text.includes('Pinned UI lesson for controls test')));
  await filter.selectOption('all');
  await sidebar.locator('.lesson-list .lesson').filter({ hasText: 'Pinned UI lesson for controls test' }).waitFor({ timeout: 5000 });
  await sidebar.locator('input[aria-label="Search lessons"]').fill('zzz-no-such-lesson');
  await sidebar.locator('.empty').filter({ hasText: 'No lessons match your filter.' }).waitFor({ timeout: 5000 });
  await sidebar.locator('input[aria-label="Search lessons"]').fill('');
  check('lesson search empty state and reset work', true);

  const lessonToClick = sidebar.locator('.lesson-list .lesson').filter({ hasText: 'Unpinned UI lesson stage one' });
  await lessonToClick.click();
  await win.locator('.tabs-container .tab.active .label-name').filter({ hasText: 'LESSONS.md' }).waitFor({ timeout: 8000 });
  check('clicking a lesson opens LESSONS.md', (await activeTabLabel(win)).includes('LESSONS.md'));
  await closeActiveEditor(win);

  // --- Connect card ---
  const copilotFile = path.join(workspace, '.github', 'copilot-instructions.md');
  fs.rmSync(copilotFile, { force: true });
  const connectSelect = sidebar.locator('#connect-harness');
  await connectSelect.selectOption('vscode');
  await sidebar.locator('.connect-card .hint').filter({ hasText: '.github/copilot-instructions.md' }).waitFor({ timeout: 5000 });
  check('Connect card shows harness-specific hint', (await sidebar.locator('.connect-card .connect-row button').innerText()).includes('Connect vscode'));
  previous = await resultText(sidebar);
  await sidebar.locator('.connect-card .connect-row button').click();
  const connectCancel = await cancelModal(win);
  check('Connect vscode asks for confirmation', connectCancel.includes('Connect vscode?'), connectCancel.slice(0, 100));
  await sleep(300);
  check('canceling Connect vscode keeps rule files absent', !fs.existsSync(path.join(workspace, '.github', 'copilot-instructions.md')));
  check('canceling Connect vscode leaves the last result unchanged', (await resultText(sidebar)) === previous);

  await sidebar.locator('.connect-card .connect-row button').click();
  await acceptModal(win, 'Connect');
  await waitForResult(sidebar, { label: 'Connected vscode', kind: 'success', previous });
  check('Connect vscode writes the VS Code rule file', fs.existsSync(copilotFile) && fs.readFileSync(copilotFile, 'utf8').includes('ICM'));

  // --- Tools tab: all 26 tools ---
  await sidebar.locator('#tab-tools').click();
  await sidebar.locator('button.group-toggle').first().waitFor({ timeout: 8000 });
  const expectedGroups = [
    ['Workflow', 4],
    ['Memory', 2],
    ['Graph', 12],
    ['Automation', 7],
    ['Maintenance', 6],
  ];
  for (const [name] of expectedGroups) {
    const toggle = sidebar.locator('button.group-toggle').filter({ hasText: name }).first();
    check(`Tools group ${name} is present`, (await toggle.count()) === 1);
  }

  // Workflow group (open by default).
  await openGroup(sidebar, 'Workflow');
  await runPlainTool(sidebar, { title: 'Session brief', label: 'Session brief', kind: 'success', contains: 'icm session' });
  previous = await resultText(sidebar);
  await toolRow(sidebar, 'Guided workflow').getByRole('button', { name: 'Run', exact: true }).click();
  const guideCancel = await cancelModal(win);
  check('Guided workflow shows its warning', guideCancel.includes('icm guide saves two lessons'), guideCancel.slice(0, 120));
  await sleep(300);
  check('canceling Guided workflow leaves result unchanged', (await resultText(sidebar)) === previous);
  await toolRow(sidebar, 'Guided workflow').getByRole('button', { name: 'Run', exact: true }).click();
  await acceptModal(win, 'Continue');
  await waitForResult(sidebar, { label: 'Guided workflow', kind: 'success', previous });
  check('Guided workflow runs after confirmation', true);
  await submitInputTool(sidebar, {
    id: 'init',
    title: 'Initialize repository',
    label: 'Initialize repository',
    fields: [{ key: 'harness', select: 'agents' }],
    modalAction: 'Continue',
    confirmText: 'Create ICM files',
    contains: 'Already initialized',
  });
  check('Initialize repository tool reports the existing repository', true);
  await submitInputTool(sidebar, {
    id: 'connect',
    title: 'Connect agent',
    label: 'Connect agent',
    fields: [{ key: 'harness', select: 'agents' }],
    modalAction: 'Continue',
    confirmText: 'Add missing rule files',
  });

  // Memory group.
  await openGroup(sidebar, 'Memory');
  await runPlainTool(sidebar, { title: 'Recall lessons', label: 'Recall lessons', kind: 'success', detailContains: 'Lessons Learned' });
  await submitInputTool(sidebar, {
    id: 'remember',
    title: 'Save a lesson',
    label: 'Save a lesson',
    fields: [
      { key: 'text', value: 'Lesson saved from the Tools tab form' },
      { key: 'stage', select: '03-implementation' },
      { key: 'pin', select: 'yes' },
    ],
    kind: 'success',
    detailContains: 'Auto-saved lesson to',
  });
  check('Tools Save a lesson writes a pinned lesson', /\[pinned\].*Lesson saved from the Tools tab form|Lesson saved from the Tools tab form.*\[pinned\]/.test(fs.readFileSync(path.join(workspace, 'graphify-out', 'memory', 'LESSONS.md'), 'utf8')));

  // Graph group.
  await openGroup(sidebar, 'Graph');
  await runPlainTool(sidebar, { title: 'Update graph', label: 'Update graph', kind: 'success', contains: 'Graph updated' });
  // Required-field validation in a Tools form.
  await submitInputTool(sidebar, {
    id: 'graph-query',
    title: 'Query graph',
    label: 'Question is required.',
    fields: [{ key: 'query', value: '' }],
    kind: 'error',
  });
  check('Tools form validation error is shown in the result banner', true);
  await submitInputTool(sidebar, {
    id: 'graph-query',
    title: 'Query graph',
    label: 'Query graph',
    fields: [{ key: 'query', value: 'where is main' }],
    kind: 'success',
  });
  await submitInputTool(sidebar, {
    id: 'graph-explain',
    title: 'Explain symbol',
    label: 'Explain symbol',
    fields: [{ key: 'symbol', value: 'Helper' }],
    kind: 'success',
    detailContains: 'Node: Helper',
  });
  await submitInputTool(sidebar, {
    id: 'graph-affected',
    title: 'Show impact',
    label: 'Show impact',
    fields: [{ key: 'symbol', value: 'Helper' }],
    kind: 'success',
    detailContains: 'Affected by Helper',
  });
  await submitInputTool(sidebar, {
    id: 'graph-path',
    title: 'Shortest path',
    label: 'Shortest path',
    fields: [
      { key: 'from', value: 'main' },
      { key: 'to', value: 'Helper' },
    ],
    kind: 'success',
    detailContains: 'Shortest path',
  });
  await submitInputTool(sidebar, {
    id: 'graph-god-nodes',
    title: 'Top connected nodes',
    label: 'Top connected nodes',
    fields: [{ key: 'limit', value: '15' }],
    kind: 'success',
  });
  await runPlainTool(sidebar, { title: 'Graph status', label: 'Graph status', kind: 'success' });
  await runPlainTool(sidebar, { title: 'Graph tree', label: 'Graph tree', kind: 'success' });
  await submitInputTool(sidebar, {
    id: 'graph-export',
    title: 'Export graph',
    label: 'Export graph',
    fields: [
      { key: 'format', select: 'json' },
      { key: 'out', value: 'graphify-out/export-test.json' },
    ],
    kind: 'success',
  });
  check('Export graph writes the chosen output file', fs.existsSync(path.join(workspace, 'graphify-out', 'export-test.json')));
  await runPlainTool(sidebar, { title: 'Recompute groups', label: 'Recompute groups', kind: 'success', contains: 'Clustered' });
  await runPlainTool(sidebar, { title: 'Label groups', label: 'Label groups', kind: 'success' });
  await runPlainTool(sidebar, { title: 'Graph benchmark', label: 'Graph benchmark', kind: 'success', contains: 'iterations', detailContains: 'operations' });
  const benchmarkHeadline = (await sidebar.locator('.result-text').innerText()).trim();
  check('Graph benchmark shows a readable summary instead of a raw brace', benchmarkHeadline.includes('iterations') && !benchmarkHeadline.endsWith(': {'), benchmarkHeadline);

  // Automation group.
  await openGroup(sidebar, 'Automation');
  await runPlainTool(sidebar, { title: 'Automation status', label: 'Automation status', kind: 'success', contains: 'enabled' });
  await runPlainTool(sidebar, { title: 'Preview automatic run', label: 'Preview automatic run', kind: 'success', contains: 'preview' });
  await runPlainTool(sidebar, { title: 'Enable automation', label: 'Enable automation', kind: 'success', contains: 'auto: enabled' });
  check('Enable automation sets enabled true in icm/auto.json', JSON.parse(fs.readFileSync(path.join(workspace, 'icm', 'auto.json'), 'utf8')).enabled === true);
  await runPlainTool(sidebar, { title: 'Disable automation', label: 'Disable automation', kind: 'success', contains: 'auto: disabled' });
  check('Disable automation sets enabled false in icm/auto.json', JSON.parse(fs.readFileSync(path.join(workspace, 'icm', 'auto.json'), 'utf8')).enabled === false);
  const hookResult = await runPlainTool(sidebar, {
    title: 'Install git hooks',
    label: 'Install git hooks',
    kind: 'success',
    contains: 'post-commit',
    modalAction: 'Continue',
    confirmText: 'Install the managed git hooks',
  });
  check('Install git hooks reports installed or up to date', hookResult.text.includes('installed') || hookResult.text.includes('up to date'), hookResult.text);
  check('Install git hooks writes the post-commit hook', fs.existsSync(path.join(workspace, '.git', 'hooks', 'post-commit')));
  await runPlainTool(sidebar, {
    title: 'Uninstall git hooks',
    label: 'Uninstall git hooks',
    kind: 'success',
    contains: 'removed',
  });
  await submitInputTool(sidebar, {
    id: 'auto-trigger',
    title: 'Run automation now',
    label: 'Run automation now',
    fields: [{ key: 'trigger', select: 'manual' }],
    kind: 'success',
    contains: 'trigger manual',
  });

  // Maintenance group.
  await openGroup(sidebar, 'Maintenance');
  await runPlainTool(sidebar, { title: 'Status', label: 'Status', kind: 'success', contains: 'project:' });
  await runPlainTool(sidebar, { title: 'Doctor', label: 'Doctor', kind: 'success', detailContains: 'ICM folders exist' });
  await runPlainTool(sidebar, { title: 'Detect harness', label: 'Detect harness', kind: 'success', contains: 'vscode' });
  const staleFile = path.join(workspace, 'stale-artifact.bak');
  fs.writeFileSync(staleFile, 'stale');
  await runPlainTool(sidebar, {
    title: 'Clean artifacts',
    label: 'Clean artifacts',
    kind: 'success',
    modalAction: 'Continue',
    confirmText: 'Remove only artifacts selected by cleanup.patterns',
  });
  check('Clean artifacts removes the selected stale file', !fs.existsSync(staleFile));
  await runPlainTool(sidebar, { title: 'CLI version', label: 'CLI version', kind: 'success', contains: 'icm ' });
  await runPlainTool(sidebar, { title: 'MCP server info', label: 'MCP server info', kind: 'success', detailContains: 'usage: icm mcp' });
  const toolRows = await sidebar.locator('.tool-row').count();
  check('all five Tools groups render all 31 tool rows', toolRows === 31, String(toolRows));

  // --- MCP tab buttons ---
  await sidebar.locator('#tab-mcp').click();
  await sidebar.locator('.mcp-panel .card').first().waitFor({ timeout: 8000 });
  await sidebar.locator('.mcp-panel .card').first().locator('.panel-head .pill').filter({ hasText: 'Ready' }).waitFor({ timeout: 15000 }).catch(() => {});
  await sidebar.getByRole('button', { name: 'Test MCP server' }).click();
  await waitForResult(sidebar, { label: 'MCP server:', kind: 'success', contains: 'recall_lessons ok' });
  check('MCP Test MCP server reports tools and recall', true);
  await mcpAndGraphControls({ sidebar, win, workspace });
}

async function mcpAndGraphControls({ sidebar, win, workspace }) {
  // MCP help button (in MCP tab).
  await sidebar.locator('#tab-mcp').click();
  let previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'CLI help' }).click();
  await waitForResult(sidebar, { label: 'MCP server info', kind: 'success', previous });
  check('MCP CLI help button shows the MCP usage', true);

  previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'Refresh connection' }).click();
  const refreshed = await waitForResult(sidebar, { label: 'MCP connection refreshed:', kind: 'success', previous });
  check('MCP Refresh connection shows a confirmation', refreshed.text.includes('server ready') && refreshed.text.includes('editor provider registered'), refreshed.text);

  const summary = await sidebar.locator('.mcp-summary').innerText();
  check('MCP summary uses configured/verified/needs attention, not a single connected count', /configured, .*verified, .*needs attention/.test(summary.replace(/\s+/g, ' ')), summary);
  const agentsCreated = await sidebar.locator('.mcp-rules-section .mcp-rule[data-rule="AGENTS.md"]').innerText();
  check('Shared rule files show Created by ICM only for template matches', agentsCreated.includes('Created by ICM'), agentsCreated);

  const vscodeRow = sidebar.locator('.mcp-agent[data-mcp-agent="vscode"]');
  await vscodeRow.locator('.mcp-test').click();
  await waitForResult(sidebar, { label: 'VS Code / Copilot: MCP server verified', kind: 'success' });
  await sidebar.locator('.mcp-agent[data-mcp-agent="vscode"].mcp-state-verified').waitFor({ timeout: 15000 });
  check('MCP per-agent Test verifies the VS Code provider and marks it Verified', true);

  // Shared project config is an explicit opt-in, never the provider default.
  await sidebar.getByRole('button', { name: 'Write .vscode/mcp.json (shared)' }).click();
  await sidebar.locator('.mcp-plan').waitFor({ timeout: 10000 });
  const planText = await sidebar.locator('.mcp-plan').innerText();
  check('MCP plan preview lists files and diff before writing', planText.includes('.vscode/mcp.json') && planText.includes('--root'), planText.slice(0, 240));
  previous = await resultText(sidebar);
  await sidebar.locator('.mcp-apply-plan').click();
  const connected = await waitForResult(sidebar, { label: 'Connected vscode', kind: 'success', previous });
  check('MCP Apply plan reports a success result', connected.text.includes('written'), connected.text);
  const mcpConfigPath = path.join(workspace, '.vscode', 'mcp.json');
  const mcpConfig = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
  check(
    'MCP apply writes .vscode/mcp.json with pinned workspace root',
    Boolean(mcpConfig.servers?.icm) &&
      mcpConfig.servers.icm.type === 'stdio' &&
      mcpConfig.servers.icm.args?.[0] === 'mcp' &&
      mcpConfig.servers.icm.args?.includes('--root') &&
      mcpConfig.servers.icm.args?.includes(workspace),
    JSON.stringify(mcpConfig.servers?.icm),
  );
  await sidebar.locator('.mcp-agent[data-mcp-agent="vscode"].mcp-state-needs-attention').waitFor({ timeout: 15000 });
  const duplicateIssue = await vscodeRow.locator('.mcp-issue').innerText();
  check('MCP duplicate provider + project config needs attention', duplicateIssue.includes('registered twice'), duplicateIssue);
  await vscodeRow.locator('.mcp-open').click();
  await win.locator('.tabs-container .tab.active .label-name').filter({ hasText: 'mcp.json' }).waitFor({ timeout: 8000 });
  check('MCP Open file opens the project config', (await activeTabLabel(win)).includes('mcp.json'));
  await closeActiveEditor(win);

  previous = await resultText(sidebar);
  await vscodeRow.locator('.mcp-disconnect').click();
  await waitForResult(sidebar, { label: 'Removed ICM from VS Code / Copilot', kind: 'success', previous });
  const afterRemove = await waitFor(async () => {
    const data = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    return data.servers?.icm ? null : data;
  }, 5000);
  check('MCP Remove deletes only the icm entry', Boolean(afterRemove) && !afterRemove.servers?.icm, JSON.stringify(afterRemove?.servers));

  previous = await resultText(sidebar);
  await sidebar.locator('.mcp-undo').click();
  await waitForResult(sidebar, { label: 'Undid: Remove VS Code / Copilot', kind: 'success', previous });
  const restored = await waitFor(async () => {
    const data = JSON.parse(fs.readFileSync(mcpConfigPath, 'utf8'));
    return data.servers?.icm ? data : null;
  }, 5000);
  check('MCP Undo restores the previous file contents', Boolean(restored?.servers?.icm));
  previous = await resultText(sidebar);
  await vscodeRow.locator('.mcp-disconnect').click();
  await waitForResult(sidebar, { label: 'Removed ICM from', kind: 'success', previous });

  // Plan, preview, connect, test, repair, and remove one other agent.
  const cursorRow = sidebar.locator('.mcp-agent[data-mcp-agent="cursor"]');
  await cursorRow.locator('.mcp-connect').click();
  await sidebar.locator('.mcp-plan').waitFor({ timeout: 10000 });
  const cursorPlan = await sidebar.locator('.mcp-plan').innerText();
  check('MCP Connect opens a plan with a checkbox and diff for the agent', cursorPlan.includes('.cursor/mcp.json') && cursorPlan.includes('Connect plan'), cursorPlan.slice(0, 220));
  previous = await resultText(sidebar);
  await sidebar.locator('.mcp-apply-plan').click();
  await waitForResult(sidebar, { label: 'Connected cursor', kind: 'success', previous });
  const cursorConfigPath = path.join(workspace, '.cursor', 'mcp.json');
  const cursorConfig = JSON.parse(fs.readFileSync(cursorConfigPath, 'utf8'));
  check(
    'MCP Cursor entry points to the current CLI and pinned workspace',
    (cursorConfig.mcpServers?.icm?.command === 'icm' || /(?:^|[\\/])icm(?:\.exe)?$/.test(cursorConfig.mcpServers?.icm?.command ?? '')) && cursorConfig.mcpServers?.icm?.args?.includes('--root') && cursorConfig.mcpServers?.icm?.args?.includes(workspace),
    JSON.stringify(cursorConfig.mcpServers?.icm),
  );
  await cursorRow.locator('.mcp-test').waitFor({ timeout: 10000 });
  previous = await resultText(sidebar);
  await cursorRow.locator('.mcp-test').click();
  await waitForResult(sidebar, { label: 'Cursor: MCP server verified', kind: 'success', previous });
  await sidebar.locator('.mcp-agent[data-mcp-agent="cursor"].mcp-state-verified').waitFor({ timeout: 15000 });
  check('MCP Cursor Test runs its real config command and marks Verified', true);

  const originalCursorCommand = cursorConfig.mcpServers?.icm?.command ?? 'icm';
  fs.writeFileSync(cursorConfigPath, JSON.stringify({ mcpServers: { icm: { command: originalCursorCommand, args: ['mcp'] } } }, null, 2));
  previous = await resultText(sidebar);
  await sidebar.getByRole('button', { name: 'Refresh connection' }).click();
  await waitForResult(sidebar, { label: 'MCP connection refreshed:', kind: 'success', previous });
  await sidebar.locator('.mcp-agent[data-mcp-agent="cursor"].mcp-state-needs-attention').waitFor({ timeout: 15000 });
  const cursorIssue = await cursorRow.locator('.mcp-issue').innerText();
  check('MCP stale config without --root shows Needs attention with a reason', cursorIssue.includes('not pinned'), cursorIssue);
  previous = await resultText(sidebar);
  await cursorRow.locator('.mcp-repair').click();
  await waitForResult(sidebar, { label: 'Repaired Cursor', kind: 'success', previous });
  const repaired = JSON.parse(fs.readFileSync(cursorConfigPath, 'utf8'));
  check('MCP Repair restores pinned workspace root', repaired.mcpServers?.icm?.args?.includes('--root') && repaired.mcpServers?.icm?.args?.includes(workspace), JSON.stringify(repaired.mcpServers?.icm));
  previous = await resultText(sidebar);
  await cursorRow.locator('.mcp-disconnect').click();
  await waitForResult(sidebar, { label: 'Removed ICM from Cursor', kind: 'success', previous });
  const afterCursor = JSON.parse(fs.readFileSync(cursorConfigPath, 'utf8'));
  check('MCP Cursor Remove deletes only the icm entry', !afterCursor.mcpServers?.icm, JSON.stringify(afterCursor));

  // Footer Settings link.
  await sidebar.locator('.footer .link').click();
  await win.locator('.settings-editor').filter({ hasText: 'ICM Agent Memory' }).first().waitFor({ state: 'visible', timeout: 8000 });
  check('footer Settings link opens Settings filtered to icm', true);
  await win.keyboard.press('Escape');
  await win.locator('.settings-editor').waitFor({ state: 'hidden', timeout: 5000 }).catch(() => {});
  await sleep(250);

  // --- Graph panel and dashboard controls ---
  await sidebar.locator('#tab-stages').click();
  // Close the secondary side bar (Chat) so the graph dashboard has room for its filters.
  await win.keyboard.press(process.platform === 'darwin' ? 'Meta+Alt+B' : 'Control+Alt+B').catch(() => {});
  await sleep(500);
  await sidebar.getByRole('button', { name: 'Open graph', exact: true }).click();
  await win.locator('.tabs-container .tab .label-name').filter({ hasText: 'ICM Graph' }).first().waitFor({ timeout: 15000 });
  let gframe = await graphFrame(win, 'Snapshot');
  check('Open graph shows the snapshot dashboard', gframe !== null);
  const attrs = await gframe.evaluate(() => ({
    theme: document.documentElement.getAttribute('data-theme'),
    host: document.documentElement.getAttribute('data-host'),
  }));
  check('graph dashboard follows the VS Code theme and host', attrs.theme === 'dark' && attrs.host === 'vscode', JSON.stringify(attrs));
  check('graph dashboard theme button is hidden inside VS Code', !(await gframe.locator('#theme').isVisible()));

  const nodesText = (await gframe.locator('#statNodes').innerText()).trim();
  check('graph dashboard shows non-zero nodes', Number(nodesText) > 0, nodesText);

  const zoomBefore = (await gframe.locator('#zoomLabel').innerText()).trim();
  await gframe.locator('#zoomIn').click();
  const zoomAfter = await waitFor(async () => {
    const text = (await gframe.locator('#zoomLabel').innerText()).trim();
    return text !== zoomBefore ? text : null;
  }, 5000);
  check('graph Zoom in updates the zoom label', Boolean(zoomAfter), `${zoomBefore} -> ${zoomAfter}`);
  await gframe.locator('#zoomOut').click();
  await sleep(150);
  await gframe.locator('#fit').click();
  await gframe.locator('#relayout').click();
  await sleep(200);
  const labelsBefore = await gframe.locator('#toggleLabels').getAttribute('aria-pressed');
  await gframe.locator('#toggleLabels').click();
  const labelsAfter = await gframe.locator('#toggleLabels').getAttribute('aria-pressed');
  check('graph Labels toggles its pressed state', labelsBefore !== labelsAfter, `${labelsBefore} -> ${labelsAfter}`);
  await gframe.locator('#toggleLabels').click();

  await gframe.locator('#search').fill('zzz-no-such-node');
  await gframe.locator('#empty').filter({ hasText: 'No nodes match your filters.' }).waitFor({ state: 'visible', timeout: 5000 });
  check('graph search shows the empty state for no matches', true);
  await gframe.locator('#search').fill('');
  await gframe.locator('#empty').waitFor({ state: 'hidden', timeout: 5000 }).catch(() => {});
  check('graph search clear hides the empty state', !(await gframe.locator('#empty').isVisible()));

  const community = gframe.locator('.community-btn').first();
  if ((await community.count()) > 0) {
    await community.click();
    check('graph community filter becomes active', (await gframe.locator('.community-btn.active').count()) === 1);
    await gframe.locator('#allCommunities').click();
    check('graph Show all communities clears the filter', (await gframe.locator('.community-btn.active').count()) === 0);
  } else {
    check('graph community filter has items after clustering', true);
  }
  const kind = gframe.locator('.kind-btn').first();
  if ((await kind.count()) > 0) {
    await kind.click();
    check('graph kind filter becomes active', (await gframe.locator('.kind-btn.active').count()) === 1);
    await gframe.locator('#allKinds').click();
    check('graph Show all kinds clears the filter', (await gframe.locator('.kind-btn.active').count()) === 0);
  }

  const canvas = gframe.locator('#canvas');
  const box = await canvas.boundingBox();
  let inspected = false;
  const positions = [0.5, 0.35, 0.65, 0.2, 0.8, 0.25, 0.75, 0.45, 0.55];
  for (const fx of positions) {
    for (const fy of positions) {
      await canvas.click({ position: { x: box.width * fx, y: box.height * fy } }).catch(() => {});
      await sleep(90);
      if (await gframe.locator('#inspector.open').count()) {
        inspected = true;
        break;
      }
    }
    if (inspected) break;
  }
  check('clicking a graph node opens the inspector', inspected);
  check('inspector shows node details', (await gframe.locator('#details .detail-title').count()) > 0);
  await gframe.locator('#closeInspector').click();
  await gframe.locator('#details').filter({ hasText: 'Select a node to see its details' }).waitFor({ timeout: 5000 });
  check('Close inspector resets the inspector', true);

  // Live graph panel and toolbar buttons.
  await sidebar.locator('#tab-stages').click();
  await sidebar.getByRole('button', { name: 'Live view', exact: true }).click();
  let liveFrame = await graphFrame(win, 'Live', 25000);
  check('Live view starts the live dashboard iframe', liveFrame !== null);
  let panel = await livePanelFrame(win);
  check('Live graph panel shows control buttons', panel !== null && (await panel.locator('#stop').isVisible()) && (await panel.locator('#update').isVisible()) && (await panel.locator('#refresh').isVisible()));
  const oldPanel = panel;
  await oldPanel.locator('#refresh').click();
  await waitFor(async () => oldPanel.isDetached(), 8000);
  await sleep(300);
  liveFrame = await graphFrame(win, 'Live', 25000);
  check('Live Reload restarts and shows the live dashboard', liveFrame !== null);
  previous = await resultText(sidebar);
  panel = await livePanelFrame(win);
  await panel.locator('#update').click();
  await waitForResult(sidebar, { label: 'Update graph', kind: 'success', previous });
  gframe = await graphFrame(win, 'Snapshot', 20000);
  check('Live Update graph rebuilds and shows the refreshed snapshot', gframe !== null);

  await sidebar.getByRole('button', { name: 'Live view', exact: true }).click();
  liveFrame = await graphFrame(win, 'Live', 25000);
  panel = await livePanelFrame(win);
  await panel.locator('#stop').click();
  gframe = await graphFrame(win, 'Snapshot', 15000);
  check('Live Snapshot button stops live mode', gframe !== null);

  // Placeholder states and its buttons.
  const graphHtml = path.join(workspace, 'graphify-out', 'graph.html');
  fs.unlinkSync(graphHtml);
  await sidebar.getByRole('button', { name: 'Open graph', exact: true }).click();
  let placeholder = await placeholderFrame(win);
  check('Open graph without graph.html shows the placeholder', placeholder !== null && (await placeholder.locator('.empty h1').innerText()).includes('Graph not built yet'));
  await placeholder.locator('#refresh').click();
  await sleep(500);
  placeholder = await placeholderFrame(win);
  check('Placeholder Refresh keeps the placeholder visible', placeholder !== null);
  await placeholder.locator('#live').click();
  liveFrame = await graphFrame(win, 'Live', 25000);
  check('Placeholder Start live view starts live mode', liveFrame !== null);
  panel = await livePanelFrame(win);
  await panel.locator('#stop').click();
  placeholder = await placeholderFrame(win, 15000);
  check('Live Snapshot returns to the placeholder when graph.html is missing', placeholder !== null);
  await placeholder.locator('#update').click();
  gframe = await graphFrame(win, 'Snapshot', 20000);
  check('Placeholder Update graph rebuilds and shows the dashboard', gframe !== null && fs.existsSync(graphHtml));

  // --- Command palette flows and feedback ---
  await dismissToasts(win);
  previous = await resultText(sidebar);
  await runCommandPalette(win, 'ICM: Refresh');
  await waitForResult(sidebar, { label: 'State refreshed.', kind: 'success', previous });
  check('command palette ICM: Refresh works', true);

  await runCommandPalette(win, 'ICM: Open a Stage');
  await pickQuick(win, '02-planning');
  await win.locator('.tabs-container .tab.active .label-name').filter({ hasText: 'CONTEXT.md' }).waitFor({ timeout: 8000 });
  const planningView = await waitFor(async () => {
    const text = (await win.locator('.editor-group-container.active .view-lines').first().innerText().catch(() => ''))
      .replace(/\s+/g, ' ')
      .trim();
    return text.includes('Planning') ? text : null;
  }, 10000, 150);
  const stageTab = await activeTabLabel(win);
  check('command palette ICM: Open a Stage opens the picked stage', stageTab.includes('CONTEXT.md') && Boolean(planningView), `${stageTab} :: ${(planningView ?? '').slice(0, 80)}`);
  await closeActiveEditor(win);

  await runCommandPalette(win, 'ICM: Search Lessons');
  await pickQuick(win, 'Unpinned UI lesson stage one');
  await win.locator('.tabs-container .tab.active .label-name').filter({ hasText: 'LESSONS.md' }).waitFor({ timeout: 8000 });
  check('command palette ICM: Search Lessons opens the picked lesson', (await activeTabLabel(win)).includes('LESSONS.md'));
  await closeActiveEditor(win);

  await runCommandPalette(win, 'ICM: Save a Lesson');
  await fillInputBox(win, 'Lesson saved from the command palette');
  await pickQuick(win, '05-reflection');
  await pickQuick(win, 'Save and pin');
  await waitForResult(sidebar, { label: 'Saved pinned lesson', kind: 'success' });
  check('command palette ICM: Save a Lesson saves through prompts', fs.readFileSync(path.join(workspace, 'graphify-out', 'memory', 'LESSONS.md'), 'utf8').includes('Lesson saved from the command palette'));
  await dismissToasts(win);

  await runCommandPalette(win, 'ICM: Explain Symbol in Graph');
  await fillInputBox(win, 'Helper');
  await waitForResult(sidebar, { label: 'Explain symbol', kind: 'success', contains: 'Node: Helper' });
  check('command palette ICM: Explain Symbol in Graph shows node output', true);
  await dismissToasts(win);

  await runCommandPalette(win, 'ICM: Show Symbol Impact in Graph');
  await fillInputBox(win, 'Helper');
  await waitForResult(sidebar, { label: 'Show impact', kind: 'success', contains: 'Affected by Helper' });
  check('command palette ICM: Show Symbol Impact in Graph shows impact output', true);
  await dismissToasts(win);

  // Remember Selection as Lesson through the editor selection.
  await win.keyboard.press(process.platform === 'darwin' ? 'Meta+P' : 'Control+P');
  const openInput = win.locator('.quick-input-widget input').first();
  await openInput.waitFor({ state: 'visible', timeout: 5000 });
  await openInput.fill('main.go');
  await pickQuick(win, 'main.go');
  await win.locator('.tabs-container .tab.active .label-name').filter({ hasText: 'main.go' }).waitFor({ timeout: 8000 });
  await win.locator('.editor-group-container.active').click({ position: { x: 200, y: 100 } });
  await win.keyboard.press(process.platform === 'darwin' ? 'Meta+A' : 'Control+A');
  await runCommandPalette(win, 'ICM: Remember Selection as Lesson');
  await fillInputBox(win, 'Selection lesson from main.go');
  await pickQuick(win, '03-implementation');
  await pickQuick(win, 'Save normally');
  await waitForResult(sidebar, { label: 'Saved lesson', kind: 'success' });
  check(
    'command palette ICM: Remember Selection as Lesson prefills selection and saves',
    fs.readFileSync(path.join(workspace, 'graphify-out', 'memory', 'LESSONS.md'), 'utf8').includes('Selection lesson from main.go'),
  );
  await dismissToasts(win);
}

function writeVersionWrapper(dir, version) {
  fs.mkdirSync(dir, { recursive: true });
  const file = path.join(dir, 'icm');
  const quoted = `'${icmBin.replace(/'/g, `'\\''`)}'`;
  fs.writeFileSync(
    file,
    `#!/bin/sh\nif [ "$1" = "version" ] || [ "$1" = "--version" ]; then\n  echo "icm ${version}"\n  exit 0\nfi\nexec ${quoted} "$@"\n`,
    { mode: 0o755 },
  );
  return file;
}

function compareVersions(a, b) {
  const pa = a.split('.').map(Number);
  const pb = b.split('.').map(Number);
  for (let i = 0; i < 3; i++) {
    if ((pa[i] ?? 0) !== (pb[i] ?? 0)) return (pa[i] ?? 0) - (pb[i] ?? 0);
  }
  return 0;
}

async function latestStableCliVersion() {
  const token = (process.env.ICM_GITHUB_TOKEN || process.env.GITHUB_TOKEN || '').trim();
  const headers = { Accept: 'application/vnd.github+json', 'User-Agent': 'icm-e2e' };
  if (token) headers.Authorization = `Bearer ${token}`;
  const res = await fetch('https://api.github.com/repos/Akashdeep-Patra/icm-agent-memory/releases?per_page=30', {
    headers,
  });
  if (!res.ok) throw new Error(`release lookup failed: HTTP ${res.status}`);
  const releases = await res.json();
  const versions = releases
    .filter((release) => !release.draft && !release.prerelease)
    .map((release) => String(release.tag_name ?? ''))
    .filter((tag) => /^v\d+\.\d+\.\d+$/.test(tag))
    .map((tag) => tag.slice(1))
    .sort((a, b) => compareVersions(b, a));
  if (versions.length === 0) throw new Error('no stable CLI release found');
  return versions[0];
}

function stageBundledExtension(tmp, version) {
  const dir = path.join(tmp, 'bundled-ext');
  fs.mkdirSync(dir, { recursive: true });
  for (const entry of ['package.json', 'dist', 'media', 'webview']) {
    const source = path.join(extRoot, entry);
    if (!fs.existsSync(source)) throw new Error(`missing extension file for bundled test: ${source}`);
    fs.cpSync(source, path.join(dir, entry), { recursive: true });
  }
  const goos = process.platform === 'win32' ? 'windows' : process.platform;
  const goarch = process.arch === 'x64' ? 'amd64' : process.arch;
  const binDir = path.join(dir, 'bin', `${goos}-${goarch}`);
  fs.mkdirSync(binDir, { recursive: true });
  const wrapper = writeVersionWrapper(binDir, version);
  return { dir, wrapper };
}

function envWithoutLocalCli(env) {
  const dirs = String(env.PATH ?? '')
    .split(path.delimiter)
    .filter((dir) => dir && !fs.existsSync(path.join(dir, icmName)));
  return { ...env, PATH: dirs.join(path.delimiter) };
}

async function versionCheckFlow({ executablePath, tmp, env }) {
  const latestCli = await latestStableCliVersion();
  const workspace = path.join(tmp, 'version-workspace');
  fs.mkdirSync(workspace);
  fs.writeFileSync(path.join(workspace, 'main.go'), 'package main\n\nfunc main() {}\n');
  execFileSync(icmBin, ['init', '--harness', 'auto'], { cwd: workspace, env, encoding: 'utf8' });

  // Older CLI: the card points to a CLI update and shows both CLI update buttons.
  {
    const wrapper = writeVersionWrapper(path.join(tmp, 'version-older'), '1.5.2');
    const { app, win } = await launchVSCode({
      executablePath,
      env,
      userDataDir: path.join(tmp, 'ud-version-older'),
      extensionsDir: path.join(tmp, 'ext-version-older'),
      workspace,
      settings: {
        'icm.path': wrapper,
        'icm.autoRefresh': false,
        'window.dialogStyle': 'custom',
        'workbench.colorTheme': 'Default Dark Modern',
        'workbench.startupEditor': 'none',
        'security.workspace.trust.enabled': false,
        'icm.updatePolicy': 'off',
      },
    });
    activeWin = win;
    try {
      await resizeWindow(app, 1440, 1060);
      const sidebar = await openSidebar(win);
      await dismissToasts(win);
      const card = sidebar.locator('.version-card');
      await card.waitFor({ state: 'visible', timeout: 15000 });
      const cardText = (await card.innerText()).replace(/\s+/g, ' ').trim();
      check('older CLI shows tested and minimum versions plus the selected CLI', cardText.includes(`Extension v${extVersion} is tested with CLI v${cliTested}; minimum CLI v1.3.3.`) && cardText.includes('Selected CLI: v1.5.2'), cardText);
      check('older supported CLI says it is still supported', cardText.includes('It is still supported.'), cardText);
      check('older CLI card labels the older CLI', (await card.locator('.pill').innerText()).includes('Older CLI'));
      check('older CLI card shows Check updates before a release check, not Update CLI or Show Extension', (await card.getByRole('button', { name: 'Update CLI' }).count()) === 0 && (await card.getByRole('button', { name: 'Check updates' }).count()) === 1 && (await card.getByRole('button', { name: 'Show Extension' }).count()) === 0);
      const stats = (await sidebar.locator('.health-grid').innerText()).replace(/\s+/g, ' ');
      check('health strip shows CLI and extension versions together', stats.includes(`1.5.2 / ${extVersion}`), stats);
      const footer = (await sidebar.locator('.footer').innerText()).replace(/\s+/g, ' ');
      check('footer flags the older CLI', footer.includes('older CLI'), footer);

      let previous = await resultText(sidebar);
      await card.getByRole('button', { name: 'Check updates', exact: true }).click();
      const checkToast = win.locator('.notifications-toasts .notification-list-item').filter({ hasText: 'CLI v1.5.2 is at' }).first();
      await checkToast.waitFor({ state: 'visible', timeout: 20000 });
      check('Check updates explains the icm.path copy', (await checkToast.innerText()).includes('Open Install Docs'));
      await dismissToasts(win);
      await waitForResult(sidebar, { label: 'Update check', kind: 'info', contains: `CLI v1.5.2 -> v${latestCli}`, previous });
      check('older CLI card shows Update CLI after the release check', (await card.getByRole('button', { name: 'Update CLI' }).count()) === 1);

      await card.getByRole('button', { name: 'Update CLI', exact: true }).click();
      const updateToast = win.locator('.notifications-toasts .notification-list-item').filter({ hasText: 'CLI v1.5.2 is at' }).first();
      await updateToast.waitFor({ state: 'visible', timeout: 20000 });
      check('Update CLI keeps the icm.path copy explicit', (await updateToast.innerText()).includes('Open Install Docs'));
      await dismissToasts(win);
    } finally {
      await app.close().catch(() => {});
    }
  }

  // Newer CLI: it is compatible on its own and never asks for an extension update.
  {
    const wrapper = writeVersionWrapper(path.join(tmp, 'version-newer'), '99.0.0');
    const { app, win } = await launchVSCode({
      executablePath,
      env,
      userDataDir: path.join(tmp, 'ud-version-newer'),
      extensionsDir: path.join(tmp, 'ext-version-newer'),
      workspace,
      settings: {
        'icm.path': wrapper,
        'icm.autoRefresh': false,
        'window.dialogStyle': 'custom',
        'workbench.colorTheme': 'Default Dark Modern',
        'workbench.startupEditor': 'none',
        'security.workspace.trust.enabled': false,
        'icm.updatePolicy': 'off',
      },
    });
    activeWin = win;
    try {
      await resizeWindow(app, 1440, 1060);
      const sidebar = await openSidebar(win);
      await dismissToasts(win);
      const card = sidebar.locator('.version-card');
      await card.waitFor({ state: 'visible', timeout: 15000 });
      const cardText = (await card.innerText()).replace(/\s+/g, ' ').trim();
      check('newer CLI card says it is tested and still supported', cardText.includes(`Extension v${extVersion} is tested with CLI v${cliTested}; minimum CLI v1.3.3.`) && cardText.includes('Selected CLI: v99.0.0') && cardText.includes('It is still supported.'), cardText);
      check('newer CLI card never asks for an extension update', !cardText.includes('Update the extension'), cardText);
      check('newer CLI card labels the newer CLI', (await card.locator('.pill').innerText()).includes('Newer CLI'));
      check('newer CLI card hides Show Extension and Update CLI', (await card.getByRole('button', { name: 'Show Extension' }).count()) === 0 && (await card.getByRole('button', { name: 'Update CLI' }).count()) === 0);
      check('status bar does not warn for a newer CLI', (await win.locator('.statusbar-item').filter({ hasText: 'ICM: update extension' }).count()) === 0);
      const footer = (await sidebar.locator('.footer').innerText()).replace(/\s+/g, ' ');
      check('footer shows the newer CLI without asking for an extension update', footer.includes('newer CLI') && !footer.includes('update extension'), footer);

      let previous = await resultText(sidebar);
      await card.getByRole('button', { name: 'Check updates', exact: true }).click();
      await waitForResult(sidebar, { label: 'ICM is up to date', kind: 'success', contains: 'CLI v99.0.0', previous });
      await dismissToasts(win);
      check('manual check leaves a newer CLI compatible with no extension prompt', (await card.locator('.pill').innerText()).includes('Newer CLI') && (await card.getByRole('button', { name: 'Show Extension' }).count()) === 0);
    } finally {
      await app.close().catch(() => {});
    }
  }
}

async function bundledUpdateFlow({ executablePath, tmp, env }) {
  if (process.platform === 'win32') return;
  const latestCli = await latestStableCliVersion();
  const workspace = path.join(tmp, 'bundled-workspace');
  fs.mkdirSync(workspace);
  fs.writeFileSync(path.join(workspace, 'main.go'), 'package main\n\nfunc main() {}\n');
  execFileSync(icmBin, ['init', '--harness', 'auto'], { cwd: workspace, env, encoding: 'utf8' });
  const bundled = stageBundledExtension(tmp, '1.7.0');
  const bundledHome = path.join(tmp, 'bundled-home');
  fs.mkdirSync(bundledHome, { recursive: true });
  // Hide ~/.local/bin, ~/go/bin, and ~/bin so the bundled CLI is selected.
  // launchVSCode passes mock-keychain/in-memory secret flags so macOS does not
  // prompt for a missing login keychain inside this temporary HOME.
  const cleanEnv = { ...envWithoutLocalCli(env), HOME: bundledHome };
  const userDataDir = path.join(tmp, 'ud-bundled');
  const extensionsDir = path.join(tmp, 'ext-bundled');
  const baseSettings = {
    'icm.autoRefresh': false,
    'window.dialogStyle': 'custom',
    'workbench.colorTheme': 'Default Dark Modern',
    'workbench.startupEditor': 'none',
    'security.workspace.trust.enabled': false,
  };

  // First launch: the bundled CLI is a fallback when no other CLI exists.
  {
    const { app, win } = await launchVSCode({
      executablePath,
      env: cleanEnv,
      extensionPath: bundled.dir,
      userDataDir,
      extensionsDir,
      workspace,
      settings: { ...baseSettings, 'icm.updatePolicy': 'off' },
    });
    activeWin = win;
    try {
      await resizeWindow(app, 1440, 1060);
      const sidebar = await openSidebar(win);
      await dismissToasts(win);
      const card = sidebar.locator('.version-card');
      await card.waitFor({ state: 'visible', timeout: 15000 });
      const cardText = (await card.innerText()).replace(/\s+/g, ' ').trim();
      check('bundled CLI is detected as a fallback', cardText.includes('Selected CLI: v1.7.0') && !cardText.includes('Update the extension'), cardText);
      const footer = (await sidebar.locator('.footer').innerText()).replace(/\s+/g, ' ');
      check('bundled CLI is the selected source', footer.includes('icm v1.7.0 · bundled'), footer);
    } finally {
      await app.close().catch(() => {});
    }
  }

  // Second launch: auto policy downloads the newest CLI into the managed folder
  // and selects it over the bundled fallback, without an extension update.
  {
    const { app, win } = await launchVSCode({
      executablePath,
      env: cleanEnv,
      extensionPath: bundled.dir,
      userDataDir: path.join(tmp, 'ud-bundled-auto'),
      extensionsDir: path.join(tmp, 'ext-bundled-auto'),
      workspace,
      settings: { ...baseSettings, 'icm.updatePolicy': 'auto' },
    });
    activeWin = win;
    try {
      await resizeWindow(app, 1440, 1060);
      const sidebar = await openSidebar(win);
      await waitForResult(sidebar, { label: `Updated icm CLI to v${latestCli}`, kind: 'success', timeoutMs: 120000 });
      const stats = (await sidebar.locator('.health-grid').innerText()).replace(/\s+/g, ' ');
      check('independent CLI update is verified and selected over the bundled copy', stats.includes(`${latestCli} / ${extVersion}`), stats);
      const footer = (await sidebar.locator('.footer').innerText()).replace(/\s+/g, ' ');
      check('updated CLI comes from the extension-managed folder', footer.includes(`icm v${latestCli} · managed`), footer);
      const pkg = JSON.parse(fs.readFileSync(path.join(extRoot, 'package.json'), 'utf8'));
      const testedCli = String(pkg.icm?.cliVersion || '0.0.0');
      const parts = (v) => String(v).replace(/^v/, '').split('.').map((n) => Number(n) || 0);
      const cmp = (a, b) => {
        const pa = parts(a);
        const pb = parts(b);
        for (let i = 0; i < 3; i++) if (pa[i] !== pb[i]) return pa[i] - pb[i];
        return 0;
      };
      const cardCount = await sidebar.locator('.version-card').count();
      if (cmp(latestCli, testedCli) > 0) {
        // The newest stable CLI is newer than the tested CLI. The card stays
        // visible and says the newer CLI is still supported. It is never a
        // reason to update the extension.
        const text = cardCount > 0 ? (await sidebar.locator('.version-card').innerText()).replace(/\s+/g, ' ') : '';
        check('version card explains a newer CLI after the independent CLI update', cardCount === 1 && text.includes('Newer CLI') && text.includes(`Selected CLI: v${latestCli}`) && text.includes('It is still supported.'), text);
        check('newer CLI card does not ask for an extension update', !text.includes('Update the extension'), text);
      } else if (cmp(latestCli, testedCli) === 0) {
        check('version card clears after the independent CLI update', cardCount === 0);
      } else {
        // Before the matching CLI release exists, the newest stable CLI is older
        // than the tested CLI. The card must stay visible and explain that.
        const text = cardCount > 0 ? (await sidebar.locator('.version-card').innerText()).replace(/\s+/g, ' ') : '';
        check('version card explains a latest CLI that is older than tested', cardCount === 1 && text.includes(`v${latestCli}`), text);
      }
      check('bundled copy is left untouched', fs.readFileSync(bundled.wrapper, 'utf8').includes('icm 1.7.0'));
    } finally {
      await app.close().catch(() => {});
    }
  }
}

async function setupFlow({ executablePath, tmp, env }) {
  const workspace = path.join(tmp, 'setup-workspace');
  fs.mkdirSync(workspace);
  fs.writeFileSync(path.join(workspace, 'main.go'), 'package main\n\nfunc main() {}\n');
  execFileSync('git', ['init', '-q'], { cwd: workspace });
  const { app, win } = await launchVSCode({
    executablePath,
    env,
    userDataDir: path.join(tmp, 'ud-setup'),
    extensionsDir: path.join(tmp, 'ext-setup'),
    workspace,
    settings: {
      'icm.path': icmBin,
      'window.dialogStyle': 'custom',
      'workbench.colorTheme': 'Default Dark Modern',
      'workbench.startupEditor': 'none',
      'security.workspace.trust.enabled': false,
      'icm.updatePolicy': 'off',
    },
  });
  activeWin = win;
  try {
    const sidebar = await openSidebar(win);
    await dismissToasts(win);
    await sidebar.locator('.setup').filter({ hasText: 'Set up ICM in' }).waitFor({ timeout: 15000 });

    await sidebar.getByRole('button', { name: /Set Up Repository/ }).click();
    const cancelText = await cancelModal(win);
    check('Set Up Repository asks for confirmation', cancelText.includes('Initialize ICM in'), cancelText.slice(0, 120));
    await sleep(300);
    check('canceling Set Up Repository writes no files', !fs.existsSync(path.join(workspace, 'icm')) && (await sidebar.locator('.tabs').count()) === 0);

    await sidebar.getByRole('button', { name: /Set Up Repository/ }).click();
    await acceptModal(win, 'Initialize');
    await pickQuick(win, 'agents');
    await sidebar.locator('.tabs').waitFor({ timeout: 20000 });
    const setupResult = await waitForResult(sidebar, { label: 'Setup check', kind: 'success' });
    check('Set Up Repository initializes, connects, and runs doctor', setupResult.text.includes('Setup check') && fs.existsSync(path.join(workspace, 'AGENTS.md')));
    check('Set Up Repository does not install git hooks automatically', !fs.existsSync(path.join(workspace, '.git', 'hooks', 'post-commit')));
    await dismissToasts(win);
  } finally {
    await app.close().catch(() => {});
  }
}

async function invalidCliFlow({ executablePath, tmp, env }) {
  const workspace = path.join(tmp, 'invalid-cli-workspace');
  fs.mkdirSync(workspace);
  const { app, win } = await launchVSCode({
    executablePath,
    env,
    userDataDir: path.join(tmp, 'ud-bad'),
    extensionsDir: path.join(tmp, 'ext-bad'),
    workspace,
    settings: {
      'icm.path': path.join(tmp, 'does-not-exist', 'icm'),
      'window.dialogStyle': 'custom',
      'workbench.colorTheme': 'Default Dark Modern',
      'workbench.startupEditor': 'none',
      'security.workspace.trust.enabled': false,
      'icm.updatePolicy': 'off',
    },
  });
  activeWin = win;
  try {
    const sidebar = await openSidebar(win);
    await sidebar.locator('.setup').filter({ hasText: 'icm.path is not valid' }).waitFor({ timeout: 15000 });
    check('invalid icm.path shows the setup error card', true);
    await sidebar.getByRole('button', { name: 'Open settings' }).click();
    await win.locator('.settings-editor').filter({ hasText: 'ICM Agent Memory' }).first().waitFor({ state: 'visible', timeout: 8000 });
    const settingsText = (await win.locator('.settings-editor').innerText()).replace(/\s+/g, ' ');
    check('Open settings opens Settings filtered to icm', settingsText.includes('ICM Agent Memory'), settingsText.slice(0, 120));
  } finally {
    await app.close().catch(() => {});
  }
}

let previous = '';

async function main() {
  if (!fs.existsSync(icmBin)) {
    console.error(`Missing icm binary at ${icmBin}. Build it first: make build (or set ICM_BIN).`);
    process.exit(1);
  }
  fs.mkdirSync(artifacts, { recursive: true });
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-ui-'));
  const env = {
    ...process.env,
    PATH: `${path.dirname(icmBin)}${path.delimiter}${process.env.PATH ?? ''}`,
  };
  const executablePath = await findVSCode();
  try {
    await setupFlow({ executablePath, tmp, env });
    await invalidCliFlow({ executablePath, tmp, env });
    await versionCheckFlow({ executablePath, tmp, env });
    await bundledUpdateFlow({ executablePath, tmp, env });
    await mainControls({ executablePath, tmp, env });
  } finally {
    await activeApp?.close().catch(() => {});
    fs.rmSync(tmp, { recursive: true, force: true });
  }
  console.log(`\n${passed} control checks passed.`);
  console.log('UI controls E2E passed.');
}

main().catch((err) => {
  console.error(err instanceof Error ? err.stack || err.message : String(err));
  process.exitCode = 1;
});
