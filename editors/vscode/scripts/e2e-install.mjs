// Fresh-install E2E test for a machine without the icm CLI.
//
// Packages the general VSIX (no bundled binary), installs it with the VS Code
// CLI into isolated profiles, and launches real VS Code windows with a clean
// PATH and a temporary HOME. It checks:
// 1. A missing CLI prompts, and canceling the prompt downloads and writes nothing.
// 2. The prompt is not shown again in the same workspace.
// 3. An invalid icm.path blocks the prompt and download.
// 4. "Install and Set Up" downloads the verified CLI and finishes repo setup.
// 5. "Install CLI Only" installs the CLI without touching repo files.
//
// Usage: npm run test:e2e:install
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { _electron as electron } from 'playwright-core';

const extRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const extName = 'icm-agent-memory';
const icmName = process.platform === 'win32' ? 'icm.exe' : 'icm';
const releaseTag = process.env.ICM_E2E_RELEASE || 'v1.5.2';
const artifacts = path.join(extRoot, 'out', 'e2e');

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

function findVSCode() {
  if (process.env.VSCODE_EXECUTABLE) return process.env.VSCODE_EXECUTABLE;
  const candidates = [];
  if (process.platform === 'darwin') {
    candidates.push(
      path.join(os.homedir(), 'Applications/Visual Studio Code.app/Contents/MacOS/Code'),
      '/Applications/Visual Studio Code.app/Contents/MacOS/Code',
    );
  } else if (process.platform === 'linux') {
    candidates.push('/usr/share/code/code', '/usr/bin/code');
  } else if (process.platform === 'win32') {
    candidates.push(
      path.join(os.homedir(), 'AppData', 'Local', 'Programs', 'Microsoft VS Code', 'Code.exe'),
      path.join(process.env.ProgramFiles ?? 'C:\\Program Files', 'Microsoft VS Code', 'Code.exe'),
    );
  }
  return candidates.find((candidate) => fs.existsSync(candidate)) ?? null;
}

async function resolveVSCode() {
  const local = findVSCode();
  if (local) return local;
  console.log('Downloading VS Code for the fresh-install test (no local install found)...');
  const { downloadAndUnzipVSCode } = await import('@vscode/test-electron');
  return downloadAndUnzipVSCode('stable');
}

function findCodeCli(executablePath) {
  if (process.env.VSCODE_CLI) return process.env.VSCODE_CLI;
  const dir = path.dirname(executablePath);
  const candidates = [];
  if (process.platform === 'darwin') {
    candidates.push(path.resolve(dir, '..', 'Resources', 'app', 'bin', 'code'));
  } else if (process.platform === 'linux') {
    candidates.push(
      path.join(dir, 'bin', 'code'),
      path.join(dir, '..', 'bin', 'code'),
      '/usr/share/code/bin/code',
      '/usr/bin/code',
    );
  } else if (process.platform === 'win32') {
    candidates.push(path.join(dir, 'bin', 'code.cmd'), path.join(dir, 'bin', 'code'));
  }
  const found = candidates.find((candidate) => fs.existsSync(candidate));
  if (!found) throw new Error(`Cannot find the VS Code CLI next to ${executablePath}. Set VSCODE_CLI.`);
  return found;
}

function removeCliFromPath(env) {
  const separator = path.delimiter;
  const kept = (process.env.PATH ?? '')
    .split(separator)
    .filter((dir) => dir && !fs.existsSync(path.join(dir, icmName)));
  env.PATH = kept.join(separator);
  if (process.platform === 'win32') env.Path = env.PATH;
}

function makeCleanEnv() {
  // Keep the real HOME so VS Code can use the macOS keychain and its normal folders.
  const env = { ...process.env };
  removeCliFromPath(env);
  delete env.ICM_PATH;
  delete env.ICM_BIN;
  return env;
}

function assertNoLocalCli(env) {
  const pathDirs = (env.PATH ?? '').split(path.delimiter).filter(Boolean);
  for (const dir of pathDirs) {
    if (fs.existsSync(path.join(dir, icmName))) {
      throw new Error(`A local ${icmName} is still on the test PATH: ${path.join(dir, icmName)}`);
    }
  }
  const home = os.homedir();
  const common = [
    ...(process.platform === 'darwin' ? ['/opt/homebrew/bin', '/usr/local/bin'] : []),
    ...(process.platform === 'linux' ? ['/usr/local/bin', '/usr/bin'] : []),
    path.join(home, '.local', 'bin'),
    path.join(home, 'go', 'bin'),
    path.join(home, 'bin'),
  ];
  for (const dir of common) {
    if (fs.existsSync(path.join(dir, icmName))) {
      throw new Error(
        `A local ${icmName} is still present: ${path.join(dir, icmName)}. Move local icm binaries away before this test.`,
      );
    }
  }
}

function walkFiles(dir, out = []) {
  if (!fs.existsSync(dir)) return out;
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) walkFiles(full, out);
    else out.push(full);
  }
  return out;
}

function findManagedBin(userDataDir) {
  return (
    walkFiles(path.join(userDataDir, 'User', 'globalStorage')).find(
      (file) => path.basename(file) === icmName && path.basename(path.dirname(file)) === 'bin',
    ) ?? null
  );
}

function packageGeneralVsix(tmp) {
  const vsix = path.join(tmp, `${extName}.vsix`);
  if (process.env.ICM_E2E_VSIX) {
    const provided = path.resolve(process.env.ICM_E2E_VSIX);
    if (!fs.existsSync(provided)) throw new Error(`ICM_E2E_VSIX does not exist: ${provided}`);
    fs.copyFileSync(provided, vsix);
    return vsix;
  }
  if (fs.existsSync(path.join(extRoot, 'bin'))) {
    throw new Error('editors/vscode/bin exists. Remove the staged platform binaries before the general VSIX test.');
  }
  const vsce = path.join(extRoot, 'node_modules', '.bin', process.platform === 'win32' ? 'vsce.cmd' : 'vsce');
  execFileSync(vsce, ['package', '--no-dependencies', '--out', vsix], {
    cwd: extRoot,
    stdio: 'inherit',
    shell: process.platform === 'win32',
  });
  if (!fs.existsSync(vsix)) throw new Error(`VSIX was not created: ${vsix}`);
  return vsix;
}

function installVsix({ executablePath, vsix, env, userDataDir, extensionsDir }) {
  fs.mkdirSync(userDataDir, { recursive: true });
  fs.mkdirSync(extensionsDir, { recursive: true });
  const cli = findCodeCli(executablePath);
  const args = [
    '--install-extension',
    vsix,
    '--force',
    `--user-data-dir=${userDataDir}`,
    `--extensions-dir=${extensionsDir}`,
    '--disable-updates',
    '--disable-telemetry',
    '--skip-welcome',
    '--skip-release-notes',
    '--disable-gpu',
    '--no-sandbox',
    '--use-mock-keychain',
  ];
  const result = spawnSync(cli, args, { env, encoding: 'utf8', timeout: 120000, shell: process.platform === 'win32' });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    throw new Error(`VSIX install failed (${result.status ?? 'no status'}): ${result.stderr || result.stdout}`);
  }
  const folders = fs.readdirSync(extensionsDir).filter((name) => name.toLowerCase().includes(extName));
  if (folders.length === 0) throw new Error(`Extension folder not found after install in ${extensionsDir}`);
}

async function launchInstalled({ executablePath, env, userDataDir, extensionsDir, workspace, settings }) {
  fs.mkdirSync(path.join(userDataDir, 'User'), { recursive: true });
  fs.writeFileSync(path.join(userDataDir, 'User', 'settings.json'), JSON.stringify(settings, null, 2));
  const args = [
    '--disable-updates',
    '--disable-telemetry',
    '--skip-welcome',
    '--skip-release-notes',
    '--disable-gpu',
    '--no-sandbox',
    '--use-mock-keychain',
    '--password-store=basic',
    '--use-inmemory-secretstorage',
    '--disable-dev-shm-usage',
    `--user-data-dir=${userDataDir}`,
    `--extensions-dir=${extensionsDir}`,
    workspace,
  ];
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
  await sleep(500);
}

async function dismissToasts(win) {
  try {
    const buttons = win.locator('.notifications-toasts .codicon-close');
    const count = await buttons.count();
    for (let i = count - 1; i >= 0; i--) await buttons.nth(i).click({ timeout: 400 }).catch(() => {});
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

async function openSidebar(win) {
  const icmButton = win.locator('.activitybar .action-item').filter({
    has: win.locator('[aria-label*="ICM"]'),
  });
  await icmButton.first().waitFor({ timeout: 30000 });
  if (!(await icmButton.first().getAttribute('aria-current'))) await icmButton.first().click();
  const frame = await findFrame(
    win,
    async (f) => f.locator('.brand-title').first().isVisible({ timeout: 200 }),
    25000,
  );
  if (!frame) throw new Error('ICM sidebar webview did not render');
  return frame;
}

async function modalBox(win, timeoutMs = 20000) {
  const box = win.locator('.monaco-dialog-box').first();
  try {
    await box.waitFor({ state: 'visible', timeout: timeoutMs });
    return box;
  } catch (err) {
    await win.screenshot({ path: path.join(artifacts, 'install-modal-debug.png') }).catch(() => {});
    throw err;
  }
}

async function modalText(win, timeoutMs = 20000) {
  const box = await modalBox(win, timeoutMs);
  return (await box.innerText()).replace(/\s+/g, ' ').trim();
}

async function cancelModal(win) {
  const box = await modalBox(win);
  const text = (await box.innerText()).replace(/\s+/g, ' ').trim();
  await win.keyboard.press('Escape');
  await box.waitFor({ state: 'hidden', timeout: 8000 }).catch(() => {});
  return text;
}

async function acceptModal(win, action) {
  const box = await modalBox(win);
  const text = (await box.innerText()).replace(/\s+/g, ' ').trim();
  const button = box.getByRole('button', { name: action, exact: true });
  if ((await button.count()) === 0) throw new Error(`Modal has no "${action}" button. Text: ${text}`);
  await button.first().click();
  await box.waitFor({ state: 'hidden', timeout: 8000 }).catch(() => {});
  return text;
}

async function pickHarness(win, label = 'agents') {
  await sleep(400);
  const rows = win.locator('.quick-input-widget .monaco-list-row');
  const row =
    label === 'agents'
      ? rows.filter({ hasText: 'any agent that reads AGENTS.md' }).first()
      : rows.filter({ hasText: label }).first();
  await row.waitFor({ state: 'visible', timeout: 10000 });
  const text = (await row.innerText()).replace(/\s+/g, ' ').trim();
  await row.click();
  return text;
}

function prepareWorkspace(dir, { customFiles = [] } = {}) {
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'main.go'), 'package main\n\nfunc main() {}\n');
  for (const { name, content } of customFiles) {
    fs.writeFileSync(path.join(dir, name), content);
  }
  execFileSync('git', ['init', '-q'], { cwd: dir });
  execFileSync('git', ['config', 'user.email', 'e2e@example.com'], { cwd: dir });
  execFileSync('git', ['config', 'user.name', 'e2e'], { cwd: dir });
  execFileSync('git', ['add', '.'], { cwd: dir });
  execFileSync('git', ['commit', '-qm', 'initial'], { cwd: dir });
}

function baseSettings(extra = {}) {
  return {
    'icm.releaseVersion': releaseTag,
    'icm.autoRefresh': false,
    'window.dialogStyle': 'custom',
    'workbench.colorTheme': 'Default Dark Modern',
    'workbench.startupEditor': 'none',
    'security.workspace.trust.enabled': false,
    'icm.updatePolicy': 'off',
    ...extra,
  };
}

async function installProfile({ executablePath, tmp, env, name, workspace, settings }) {
  const userDataDir = path.join(tmp, `ud-${name}`);
  const extensionsDir = path.join(tmp, `ext-${name}`);
  installVsix({ executablePath, vsix: path.join(tmp, `${extName}.vsix`), env, userDataDir, extensionsDir });
  return { userDataDir, extensionsDir, workspace, settings };
}

async function cancelAndNoRepeatFlow({ executablePath, tmp, env }) {
  assertNoLocalCli(env);
  const workspace = path.join(tmp, 'ws-cancel');
  prepareWorkspace(workspace);
  const profile = await installProfile({
    executablePath,
    tmp,
    env,
    name: 'cancel',
    workspace,
    settings: baseSettings(),
  });
  let { app, win } = await launchInstalled({ executablePath, env, ...profile });
  try {
    await resizeWindow(app, 1440, 1060);
    const prompt = await modalText(win);
    check(
      'fresh extension with no CLI shows the full setup prompt',
      prompt.includes('ICM Agent Memory needs the icm CLI') &&
        prompt.includes('SHA256SUMS') &&
        prompt.includes('Existing files are never overwritten'),
      prompt.slice(0, 240),
    );
    check('prompt offers Install and Set Up and Install CLI Only', prompt.includes('Install and Set Up') && prompt.includes('Install CLI Only'));
    check('no repo files exist before consent', !fs.existsSync(path.join(workspace, 'icm')) && !fs.existsSync(path.join(workspace, 'AGENTS.md')));
    check('no CLI binary is downloaded before consent', findManagedBin(profile.userDataDir) === null);
    await cancelModal(win);
    await sleep(700);
    check('canceling the prompt writes no repo files', !fs.existsSync(path.join(workspace, 'icm')) && !fs.existsSync(path.join(workspace, 'AGENTS.md')));
    check('canceling the prompt downloads no CLI binary', findManagedBin(profile.userDataDir) === null);
    const sidebar = await openSidebar(win);
    await sidebar.locator('.setup').filter({ hasText: 'Install the icm CLI' }).waitFor({ timeout: 15000 });
    const buttons = (await sidebar.locator('.setup .actions button').allTextContents()).map((text) => text.trim());
    check(
      'sidebar offers Install CLI & Set Up and Install CLI only',
      buttons.some((text) => text.includes('Install CLI & Set Up')) && buttons.some((text) => text.includes('Install CLI only')),
      buttons.join(' | '),
    );
  } finally {
    await app.close().catch(() => {});
  }

  ({ app, win } = await launchInstalled({ executablePath, env, ...profile }));
  try {
    await resizeWindow(app, 1440, 1060);
    const sidebar = await openSidebar(win);
    await dismissToasts(win);
    await sidebar.locator('.setup').filter({ hasText: 'Install the icm CLI' }).waitFor({ timeout: 15000 });
    await sleep(2500);
    const repeated = await win.locator('.monaco-dialog-box').first().isVisible().catch(() => false);
    check('the full setup prompt is not shown again in the same workspace', !repeated);
    check('no CLI binary appears on relaunch after cancel', findManagedBin(profile.userDataDir) === null);
  } finally {
    await app.close().catch(() => {});
  }
}

async function invalidPathFlow({ executablePath, tmp, env }) {
  const workspace = path.join(tmp, 'ws-invalid');
  prepareWorkspace(workspace);
  const missing = path.join(tmp, 'missing', 'icm');
  const profile = await installProfile({
    executablePath,
    tmp,
    env,
    name: 'invalid',
    workspace,
    settings: baseSettings({ 'icm.path': missing }),
  });
  const { app, win } = await launchInstalled({ executablePath, env, ...profile });
  try {
    await resizeWindow(app, 1440, 1060);
    const sidebar = await openSidebar(win);
    await dismissToasts(win);
    await sidebar.locator('.setup').filter({ hasText: 'icm.path is not valid' }).waitFor({ timeout: 15000 });
    await sleep(2500);
    const prompt = await win.locator('.monaco-dialog-box').first().isVisible().catch(() => false);
    check('an invalid icm.path does not trigger the download prompt', !prompt);
    check('an invalid icm.path installs no CLI binary', findManagedBin(profile.userDataDir) === null);
    check('an invalid icm.path writes no repo files', !fs.existsSync(path.join(workspace, 'icm')));
  } finally {
    await app.close().catch(() => {});
  }
}

async function fullSetupFlow({ executablePath, tmp, env }) {
  const workspace = path.join(tmp, 'ws-full');
  const customSkill = 'My custom skill file. Do not overwrite this file.\n';
  prepareWorkspace(workspace, { customFiles: [{ name: 'SKILL.md', content: customSkill }] });
  const profile = await installProfile({
    executablePath,
    tmp,
    env,
    name: 'full',
    workspace,
    settings: baseSettings(),
  });
  const { app, win } = await launchInstalled({ executablePath, env, ...profile });
  try {
    await resizeWindow(app, 1440, 1060);
    const consent = await acceptModal(win, 'Install and Set Up');
    check('full setup consent names the pinned release', consent.includes(`CLI release ${releaseTag}`), consent.slice(0, 240));
    const picked = await pickHarness(win, 'agents');
    check('full setup asks which agent to connect', picked.includes('agents'), picked);

    const done = await waitFor(
      () =>
        fs.existsSync(path.join(workspace, 'icm', '01-problem', 'CONTEXT.md')) &&
        fs.existsSync(path.join(workspace, 'icm', '05-reflection', 'CONTEXT.md')) &&
        fs.existsSync(path.join(workspace, 'AGENTS.md')),
      120000,
    );
    check('full setup initializes all stage files and connects the agent', Boolean(done));
    const bin = await waitFor(() => findManagedBin(profile.userDataDir), 30000);
    check('full setup downloads a managed CLI binary', Boolean(bin), String(bin));
    const version = execFileSync(bin, ['version'], { cwd: workspace, env, encoding: 'utf8' }).trim();
    check('downloaded CLI reports the expected release version', version === `icm ${releaseTag.replace(/^v/, '')}`, version);
    const doctor = spawnSync(bin, ['doctor'], { cwd: workspace, env, encoding: 'utf8' });
    check('downloaded CLI passes icm doctor', doctor.status === 0, `${doctor.stdout}\n${doctor.stderr}`);
    check('existing SKILL.md is preserved', fs.readFileSync(path.join(workspace, 'SKILL.md'), 'utf8') === customSkill);
    const hookFile = path.join(workspace, '.git', 'hooks', 'post-commit');
    const hookInstalled = fs.existsSync(hookFile);
    const versionMatch = /^v?(\d+)\.(\d+)\.(\d+)/.exec(releaseTag);
    const removesAutoHooks = versionMatch
      ? Number(versionMatch[1]) > 1 || (Number(versionMatch[1]) === 1 && Number(versionMatch[2]) >= 7)
      : true;
    check(
      'full setup hook behavior matches the pinned CLI release',
      removesAutoHooks ? !hookInstalled : hookInstalled,
      `release ${releaseTag}, hook installed ${hookInstalled}`,
    );

    const sidebar = await openSidebar(win);
    await dismissToasts(win);
    await sidebar.locator('.tabs').waitFor({ timeout: 30000 });
    const result = (await sidebar.locator('.result').innerText().catch(() => '')).replace(/\s+/g, ' ').trim();
    check(
      'sidebar reports full setup complete',
      result.includes('Full setup complete') && result.includes(`icm CLI v${releaseTag.replace(/^v/, '')}`),
      result.slice(0, 240),
    );
    const health = (await sidebar.locator('.health .pill').first().innerText().catch(() => '')).trim();
    check('setup health is Healthy after full setup', health === 'Healthy', health);
    const footer = (await sidebar.locator('.footer-status').innerText().catch(() => '')).replace(/\s+/g, ' ').trim();
    check('footer reports the managed CLI version', footer.includes(`icm v${releaseTag.replace(/^v/, '')}`) && footer.includes('managed'), footer);
  } finally {
    await app.close().catch(() => {});
  }
}

async function installOnlyFlow({ executablePath, tmp, env }) {
  const workspace = path.join(tmp, 'ws-only');
  prepareWorkspace(workspace);
  const profile = await installProfile({
    executablePath,
    tmp,
    env,
    name: 'only',
    workspace,
    settings: baseSettings(),
  });
  const { app, win } = await launchInstalled({ executablePath, env, ...profile });
  try {
    await resizeWindow(app, 1440, 1060);
    await acceptModal(win, 'Install CLI Only');
    const bin = await waitFor(() => findManagedBin(profile.userDataDir), 120000);
    check('Install CLI Only downloads the managed CLI', Boolean(bin), String(bin));
    const firstStat = fs.statSync(bin);
    check('Install CLI Only does not initialize the repository', !fs.existsSync(path.join(workspace, 'icm')));
    await dismissToasts(win);
    const sidebar = await openSidebar(win);
    await sidebar.locator('.setup').filter({ hasText: 'Set up ICM in' }).waitFor({ timeout: 20000 });
    await sidebar.getByRole('button', { name: /Set Up Repository/ }).click();
    await acceptModal(win, 'Initialize');
    await pickHarness(win, 'agents');
    await sidebar.locator('.tabs').waitFor({ timeout: 30000 });
    check('repository setup works after Install CLI Only', fs.existsSync(path.join(workspace, 'icm', '01-problem', 'CONTEXT.md')) && fs.existsSync(path.join(workspace, 'AGENTS.md')));
    const secondStat = fs.statSync(bin);
    check('repository setup does not download the CLI again', firstStat.mtimeMs === secondStat.mtimeMs && firstStat.ino === secondStat.ino);
  } finally {
    await app.close().catch(() => {});
  }
}

async function main() {
  fs.mkdirSync(artifacts, { recursive: true });
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-inst-'));
  const env = makeCleanEnv();
  assertNoLocalCli(env);
  const executablePath = await resolveVSCode();
  try {
    packageGeneralVsix(tmp);
    await cancelAndNoRepeatFlow({ executablePath, tmp, env });
    await invalidPathFlow({ executablePath, tmp, env });
    await fullSetupFlow({ executablePath, tmp, env });
    await installOnlyFlow({ executablePath, tmp, env });
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

main()
  .then(() => {
    console.log(`\n${passed} fresh-install checks passed.`);
    console.log('Fresh-install E2E passed.');
  })
  .catch((err) => {
    console.error(err);
    process.exit(1);
  });
