// Deterministic end-to-end UI and visual test for the workspace UI.
//
// It builds a temp workspace through bin/icm with a pinned clock
// (ICM_NOW=2026-12-28T12:00:00Z, TZ=UTC), an isolated HOME, and fixed seed
// data. It then starts `icm ui` on an OS-assigned port and drives every view
// with Playwright (Chromium from the local Playwright cache) at a fixed
// 1280x900 viewport. Every check, interaction, file assertion, screenshot,
// palette and contrast value is written to ui/e2e/out/report.json.
//
// Usage:
//   make build           # creates bin/icm
//   node ui/e2e/run.mjs  # or: make test-ui-e2e
//
// Environment:
//   ICM_BIN                         override the binary path (default <repo>/bin/icm)
//   ICM_UI_E2E_OUT                  artifact folder (default ui/e2e/out)
//   PLAYWRIGHT_CHROMIUM_EXECUTABLE  override the Chromium executable
//   ICM_UI_E2E_KEEP=1               keep the temp workspace after the run
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(here, '..', '..');
const icmName = process.platform === 'win32' ? 'icm.exe' : 'icm';
const icmBin = process.env.ICM_BIN || path.join(repoRoot, 'bin', icmName);
const outDir = path.resolve(process.env.ICM_UI_E2E_OUT || path.join(here, 'out'));
const screensDir = path.join(outDir, 'screens');
const providerScript = path.join(here, 'fakeprovider.mjs');
const FIXED_CLOCK = '2026-12-28T12:00:00Z';
const FIXED_CLOCK_TEXT = '2026-12-28 12:00:00';
const VIEWPORT = { width: 1280, height: 900 };
const VIEWS = ['home', 'memory', 'conflicts', 'handoffs', 'stages', 'knowledge', 'graph', 'skills', 'sessions', 'ai', 'health'];
let repo = '';
let home = '';
let promptFile = '';
let markerFile = '';

const checks = [];
const screenshots = [];
const consoleErrors = [];
const startedAt = Date.now();
let ok = true;
let page = null;
let browser = null;
let context = null;
let server = null;
let tempRoot = '';
let serverErrors = '';

function check(name, condition, detail = '') {
  const passed = Boolean(condition);
  checks.push({ name, ok: passed, detail: passed ? '' : String(detail) });
  if (passed) {
    console.log(`ok   - ${name}`);
  } else {
    ok = false;
    console.error(`FAIL - ${name}${detail ? `: ${detail}` : ''}`);
    throw new Error(`check failed: ${name}${detail ? `: ${detail}` : ''}`);
  }
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function waitFor(fn, desc, timeoutMs = 10000) {
  const deadline = Date.now() + timeoutMs;
  let last;
  while (Date.now() < deadline) {
    try {
      last = await fn();
      if (last) return last;
    } catch (error) {
      last = error;
    }
    await sleep(50);
  }
  throw new Error(`timeout waiting for ${desc}${last ? ` (${last.message || last})` : ''}`);
}

function escapeRegExp(text) {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function writeFile(file, content) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, content);
}

function readRepo(rel) {
  return fs.readFileSync(path.join(repo, rel), 'utf8');
}

function readJson(file) {
  return JSON.parse(fs.readFileSync(file, 'utf8'));
}

function findExecutable(dir, depth = 0) {
  if (depth > 6) return '';
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name));
  } catch {
    return '';
  }
  const names = new Set(['chrome-headless-shell', 'chrome-headless-shell.exe', 'chrome', 'chrome.exe', 'Chromium', 'headless_shell', 'headless_shell.exe']);
  for (const entry of entries) {
    if (entry.isFile() && names.has(entry.name)) return path.join(dir, entry.name);
  }
  for (const entry of entries) {
    if (entry.isDirectory()) {
      const found = findExecutable(path.join(dir, entry.name), depth + 1);
      if (found) return found;
    }
  }
  return '';
}

function findChromium(playwrightModules = []) {
  const explicit = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE || process.env.CHROME_PATH;
  if (explicit && fs.existsSync(explicit)) return explicit;
  // Ask each Playwright module for its own browser revision first. This makes
  // the test pick up both the repo's playwright-core and the global install.
  for (const mod of playwrightModules) {
    try {
      const candidate = mod.chromium.executablePath();
      if (candidate && fs.existsSync(candidate)) return candidate;
    } catch {
      // try the next module or fall back to the cache scan
    }
  }
  const cacheRoots = [];
  if (process.platform === 'darwin') cacheRoots.push(path.join(os.homedir(), 'Library', 'Caches', 'ms-playwright'));
  else if (process.platform === 'win32') cacheRoots.push(path.join(process.env.LOCALAPPDATA || os.homedir(), 'ms-playwright'));
  else cacheRoots.push(path.join(os.homedir(), '.cache', 'ms-playwright'));
  cacheRoots.push(path.join(repoRoot, 'node_modules', 'playwright-core', '.local-browsers'));
  for (const root of cacheRoots) {
    let dirs = [];
    try {
      dirs = fs.readdirSync(root, { withFileTypes: true }).filter((d) => d.isDirectory()).map((d) => d.name);
    } catch {
      continue;
    }
    dirs.sort((a, b) => {
      const ah = a.startsWith('chromium_headless_shell') ? 0 : 1;
      const bh = b.startsWith('chromium_headless_shell') ? 0 : 1;
      return ah - bh || b.localeCompare(a);
    });
    for (const name of dirs) {
      if (!name.startsWith('chromium')) continue;
      const found = findExecutable(path.join(root, name));
      if (found) return found;
    }
  }
  const systemCandidates = process.platform === 'darwin'
    ? ['/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', '/Applications/Chromium.app/Contents/MacOS/Chromium', '/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge']
    : process.platform === 'win32'
      ? [path.join(process.env.PROGRAMFILES || '', 'Google/Chrome/Application/chrome.exe'), path.join(process.env['PROGRAMFILES(X86)'] || '', 'Google/Chrome/Application/chrome.exe')]
      : ['/usr/bin/google-chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/microsoft-edge'];
  for (const candidate of systemCandidates) {
    if (candidate && fs.existsSync(candidate)) return candidate;
  }
  throw new Error('no Chromium executable found; set PLAYWRIGHT_CHROMIUM_EXECUTABLE or run: npx playwright install chromium');
}

function relativeHex(hex) {
  const value = hex.replace('#', '');
  const rgb = [0, 2, 4].map((i) => parseInt(value.slice(i, i + 2), 16) / 255);
  const linear = rgb.map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
}

function contrast(a, b) {
  const la = relativeHex(a);
  const lb = relativeHex(b);
  const hi = Math.max(la, lb);
  const lo = Math.min(la, lb);
  return (hi + 0.05) / (lo + 0.05);
}

async function waitForH1(view) {
  await page.waitForFunction((v) => {
    const h1 = document.querySelector('.top h1');
    return h1 && h1.textContent.trim() === v;
  }, view, { timeout: 10000 });
}

async function gotoView(view) {
  await page.locator('nav.rail button.navbtn').filter({ hasText: new RegExp(`^\\s*${view}\\s*$`) }).click();
  await waitForH1(view);
}

function button(scope, name) {
  const root = scope ? page.locator(scope) : page;
  return root.locator('button').filter({ hasText: new RegExp(`^\\s*${escapeRegExp(name)}\\s*$`) }).first();
}

async function waitButton(scope, name, timeoutMs = 8000) {
  await waitFor(async () => (await button(scope, name).count()) > 0 && (await button(scope, name).isVisible()), `button ${name}`, timeoutMs);
}

async function waitBodyText(scope, text, timeoutMs = 8000) {
  await waitFor(async () => {
    const body = await page.locator(scope || 'body').first().innerText();
    return body.includes(text);
  }, `${scope || 'body'} contains ${text}`, timeoutMs);
}

async function visualChecks(view) {
  const result = await page.evaluate(() => {
    const rootStyle = getComputedStyle(document.documentElement);
    const bodyStyle = getComputedStyle(document.body);
    const h1 = document.querySelector('.top h1');
    const h1Style = h1 ? getComputedStyle(h1) : null;
    const rail = document.querySelector('nav.rail');
    const main = document.querySelector('main.main');
    const railBox = rail ? rail.getBoundingClientRect() : null;
    const mainBox = main ? main.getBoundingClientRect() : null;
    const bad = [];
    for (const el of document.querySelectorAll('body *')) {
      const style = getComputedStyle(el);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      const box = el.getBoundingClientRect();
      if (box.width === 0 && box.height === 0) continue;
      if (box.right > window.innerWidth + 1 || box.left < -1) {
        bad.push(`${el.tagName.toLowerCase()}.${String(el.className || '').trim()}`.slice(0, 80));
        if (bad.length >= 5) break;
      }
    }
    return {
      viewport: { width: window.innerWidth, height: window.innerHeight },
      document: { scrollWidth: document.documentElement.scrollWidth, scrollHeight: document.documentElement.scrollHeight },
      bodyBg: bodyStyle.backgroundColor,
      bodyColor: bodyStyle.color,
      palette: {
        paper: rootStyle.getPropertyValue('--paper').trim(),
        paper2: rootStyle.getPropertyValue('--paper-2').trim(),
        ink: rootStyle.getPropertyValue('--ink').trim(),
        ink2: rootStyle.getPropertyValue('--ink-2').trim(),
        clay: rootStyle.getPropertyValue('--clay').trim(),
        ok: rootStyle.getPropertyValue('--ok').trim(),
        warn: rootStyle.getPropertyValue('--warn').trim(),
        info: rootStyle.getPropertyValue('--info').trim(),
      },
      h1: h1 ? h1.textContent.trim() : '',
      h1FontSize: h1Style ? h1Style.fontSize : '',
      h1FontWeight: h1Style ? h1Style.fontWeight : '',
      rail: railBox ? { left: railBox.left, right: railBox.right, width: railBox.width } : null,
      main: mainBox ? { left: mainBox.left, right: mainBox.right, width: mainBox.width } : null,
      badOverflow: bad,
    };
  });
  check(`${view}: viewport is 1280x900`, result.viewport.width === VIEWPORT.width && result.viewport.height === VIEWPORT.height, JSON.stringify(result.viewport));
  check(`${view}: no horizontal overflow`, result.document.scrollWidth <= VIEWPORT.width + 1 && result.badOverflow.length === 0, `${result.document.scrollWidth}px; bad=${result.badOverflow.join(', ')}`);
  check(`${view}: paper and ink palette applied`, result.bodyBg === 'rgb(246, 244, 239)' && result.bodyColor === 'rgb(31, 29, 26)', `${result.bodyBg} / ${result.bodyColor}`);
  check(`${view}: palette variables match Paper & Clay`, result.palette.paper === '#f6f4ef' && result.palette.ink === '#1f1d1a' && result.palette.ink2 === '#5b554b' && result.palette.clay === '#b0563a', JSON.stringify(result.palette));
  check(`${view}: heading typography`, result.h1 === view && result.h1FontSize === '20px' && result.h1FontWeight === '600', `${result.h1} ${result.h1FontSize}/${result.h1FontWeight}`);
  check(`${view}: rail and main do not overlap`, result.rail && result.main && Math.abs(result.rail.width - 172) < 1 && result.main.left >= result.rail.right - 1, JSON.stringify({ rail: result.rail, main: result.main }));
  return result;
}

async function screenshot(name) {
  const file = path.join(screensDir, `${name}.png`);
  await page.screenshot({ path: file, caret: 'hide' });
  const size = fs.statSync(file).size;
  screenshots.push({ name, file: path.relative(repoRoot, file), bytes: size });
  check(`screenshot ${name}`, size > 15000, `only ${size} bytes`);
  return file;
}

function seed() {
  const baseEnv = {
    ...process.env,
    HOME: home,
    USERPROFILE: home,
    ICM_NOW: FIXED_CLOCK,
    TZ: 'UTC',
    NO_COLOR: '1',
    LANG: 'C',
    LC_ALL: 'C',
  };
  const run = (args) => {
    const res = spawnSync(icmBin, args, { cwd: repo, env: baseEnv, encoding: 'utf8' });
    if (res.status !== 0) {
      throw new Error(`icm ${args.join(' ')} failed (${res.status}): ${res.stderr || res.stdout}`);
    }
    return res.stdout;
  };
  writeFile(path.join(repo, 'go.mod'), 'module example.com/ui-e2e\n\ngo 1.24.0\n');
  writeFile(path.join(repo, 'pkg', 'store.go'), [
    'package pkg',
    '',
    '// StoreRecord writes one record to storage.',
    'func StoreRecord(name string) error { return saveRecord(name) }',
    '',
    'func saveRecord(name string) error { return nil }',
    '',
    '// ReadRecord reads one record from storage.',
    'func ReadRecord(name string) (string, error) { return loadRecord(name) }',
    '',
    'func loadRecord(name string) (string, error) { return name, nil }',
    '',
  ].join('\n'));
  writeFile(path.join(repo, 'tx', 'e2e-session.jsonl'), [
    '{"type":"user","message":{"role":"user","content":"We agreed to keep session summaries in Markdown files."}}',
    '{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Session summaries will be Markdown files without secrets."}]}}',
    '',
  ].join('\n'));

  run(['init', '--harness', 'agents']);
  writeFile(path.join(repo, 'icm', '03-implementation', 'CONTEXT.md'), '# Implementation\n\nInitial stage notes.\n');
  run(['graph', 'update', '.']);
  run(['remember', '--kind', 'decision', '--topic', 'storage', 'Use SQLite for project storage in pkg/store.go']);
  run(['remember', '--kind', 'decision', '--topic', 'storage', 'Do not use SQLite for project storage in pkg/store.go']);
  run(['remember', '--kind', 'fact', '--topic', 'ui', 'The workspace UI reads Markdown files']);
  run(['remember', '--global', '--kind', 'preference', 'Prefer short status updates']);
  run(['memory', 'check']);
  run(['handoff', 'create', '--title', 'Ship the storage tests', '--goal', 'Ship the storage tests']);

  writeFile(path.join(home, '.claude', 'skills', 'release-notes', 'SKILL.md'), '---\nname: release-notes\nversion: 1.0.0\n---\n# Release notes\nWrite short notes.\n');
  writeFile(path.join(home, '.agents', 'skills', 'release-notes', 'SKILL.md'), '---\nname: release-notes\nversion: 1.1.0\n---\n# Release notes\nWrite short notes.\nAdd screenshots.\n');

  const reply = JSON.stringify({
    title: 'UI E2E session',
    summary: 'Saved from the UI E2E test.',
    memories: [
      { text: 'Keep session summaries in Markdown files', kind: 'decision', topic: 'ui', scope: 'project', evidence: 'user message' },
      { text: 'Avoid storing secrets in session summaries', kind: 'decision', topic: 'security', scope: 'project', evidence: 'assistant message' },
    ],
  });
  run([
    'ai', 'setup', '--provider', 'command', '--command', process.execPath, '--mode', 'assist',
    '--arg', providerScript, '--arg', '--reply', '--arg', reply,
    '--arg', '--save-prompt', '--arg', promptFile,
    '--arg', '--marker', '--arg', markerFile,
  ]);
  const summary = JSON.parse(run(['summarize', 'tx/e2e-session.jsonl', '--client', 'claude', '--json']));
  if (summary.mode !== 'assist' || !Array.isArray(summary.proposals) || summary.proposals.length !== 2) {
    throw new Error(`unexpected summarize result: ${JSON.stringify(summary)}`);
  }
  return baseEnv;
}

async function startServer(env) {
  const child = spawn(icmBin, ['ui', '--port', '0', '--no-open', '--root', repo], {
    cwd: repo,
    env,
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  child.stderr.on('data', (chunk) => { serverErrors += chunk.toString(); });
  const info = await new Promise((resolve, reject) => {
    let buffer = '';
    const timer = setTimeout(() => reject(new Error(`ui server did not print startup JSON; stderr: ${serverErrors}`)), 15000);
    child.stdout.on('data', (chunk) => {
      buffer += chunk.toString();
      const newline = buffer.indexOf('\n');
      if (newline >= 0) {
        clearTimeout(timer);
        try {
          resolve(JSON.parse(buffer.slice(0, newline)));
        } catch (error) {
          reject(new Error(`bad startup JSON: ${buffer.slice(0, newline)} (${error.message})`));
        }
      }
    });
    child.on('exit', (code) => {
      clearTimeout(timer);
      reject(new Error(`ui server exited early with ${code}; stderr: ${serverErrors}`));
    });
  });
  if (info.event !== 'icm-ui' || !info.url || !info.token) throw new Error(`bad startup info: ${JSON.stringify(info)}`);
  return { child, info };
}

async function runTour() {
  for (let i = 0; i < VIEWS.length; i++) {
    const view = VIEWS[i];
    if (view !== 'home') await gotoView(view);
    const ready = {
      home: '.cards .card',
      memory: '.listcol .row.rec',
      conflicts: '.panel',
      handoffs: '.listcol .row.rec',
      stages: '.listcol .row.rec',
      knowledge: '.panel',
      graph: '.listcol .row.rec',
      skills: '.listcol .row.rec',
      sessions: '.listcol .row.rec',
      ai: '.panel h3',
      health: 'pre.panel',
    }[view];
    await page.waitForSelector(ready, { timeout: 10000 });
    await page.waitForFunction(() => !document.body.innerText.includes('Loading…'), null, { timeout: 10000 });
    if (view === 'ai') await waitBodyText('main', 'Calls today:');
    if (view === 'home') await waitBodyText('main', 'Recent memory');
    const result = await visualChecks(view);
    if (view === 'home') {
      check('visual: contrast ink on paper >= 7', contrast('#1f1d1a', '#f6f4ef') >= 7, contrast('#1f1d1a', '#f6f4ef').toFixed(2));
      check('visual: contrast ink-2 on paper >= 4.5', contrast('#5b554b', '#f6f4ef') >= 4.5, contrast('#5b554b', '#f6f4ef').toFixed(2));
      check('visual: contrast clay on paper >= 4.5', contrast('#b0563a', '#f6f4ef') >= 4.5, contrast('#b0563a', '#f6f4ef').toFixed(2));
      check('visual: contrast white on clay >= 4.5', contrast('#ffffff', '#b0563a') >= 4.5, contrast('#ffffff', '#b0563a').toFixed(2));
      check('visual: home document has no blank collapse', result.document.scrollHeight >= VIEWPORT.height, `${result.document.scrollHeight}px`);
    }
    const active = await page.locator('nav.rail button.navbtn.active').innerText();
    check(`${view}: nav marks the active view`, active.trim().toLowerCase() === view, active);
    await screenshot(`${String(i + 1).padStart(2, '0')}-${view}`);
  }
}

async function testHome() {
  await gotoView('home');
  await page.waitForSelector('.cards .card');
  const cards = await page.locator('.cards .card').allInnerTexts();
  check('home: four summary cards', cards.length === 4, cards.join(' | '));
  check('home: open conflicts card shows 1', /^1\s*\n?open conflicts$/.test(cards[0].trim()) || cards[0].includes('1') && cards[0].includes('open conflicts'), cards[0]);
  check('home: active handoffs card shows 1', cards[1].includes('1') && cards[1].includes('active handoffs'), cards[1]);
  check('home: project records card shows 3', cards[2].includes('3') && cards[2].includes('project records'), cards[2]);
  check('home: global records card shows 1', cards[3].includes('1') && cards[3].includes('global records'), cards[3]);
  await waitBodyText('main', 'Root:');
  check('home: root path is shown', (await page.locator('main').innerText()).includes(repo));
  check('home: recent records are listed', (await page.locator('.row.rec').count()) === 4, await page.locator('.row.rec').count());
  check('home: open handoff is listed', (await page.locator('main').innerText()).includes('Ship the storage tests'));

  // The conflict check button reloads the page; wait for the reloaded home.
  await Promise.all([
    page.waitForNavigation({ waitUntil: 'load' }),
    button('main', 'Run local conflict check').click(),
  ]);
  await page.waitForSelector('.cards .card');
  check('home: conflict check keeps one open conflict', (await page.locator('.cards .card').first().innerText()).includes('1'));
  await Promise.all([
    page.waitForNavigation({ waitUntil: 'load' }),
    button('main', 'Rebuild graph').click(),
  ]);
  await page.waitForSelector('.cards .card');
  check('home: graph rebuild reloads home', (await page.locator('main').innerText()).includes('Graph: built'));
}

async function testMemory() {
  await gotoView('memory');
  await waitBodyText('.listcol', '4 record(s)');
  check('memory: lists the seeded records', (await page.locator('.listcol .row.rec').count()) === 4);

  const search = page.locator('input[placeholder="Search memory…"]');
  await search.fill('SQLite');
  await waitFor(async () => (await page.locator('.listcol .row.rec').count()) === 2, 'search returns 2 records');
  check('memory: search finds the SQLite pair', (await page.locator('.listcol').innerText()).includes('Do not use SQLite'));
  await search.fill('');
  await waitBodyText('.listcol', '4 record(s)');

  await page.locator('input[placeholder="New memory text"]').fill('UI E2E saved decision');
  await page.locator('input[placeholder="topic"]').fill('ui-e2e');
  await button('.newbox', 'Save').click();
  await waitBodyText('.listcol', 'UI E2E saved decision');
  await waitBodyText('.listcol', '5 record(s)');
  check('memory: Save creates a record', readRepo('graphify-out/memory/LESSONS.md').includes('UI E2E saved decision'));

  await page.locator('.listcol .row.rec').filter({ hasText: 'UI E2E saved decision' }).first().click();
  await waitFor(async () => (await page.locator('.bigtext').innerText()) === 'UI E2E saved decision', 'memory detail');
  await button('.readcol', 'Pin').click();
  await waitButton('.readcol', 'Unpin');
  await waitBodyText('.readcol', 'Done: pin');
  check('memory: Pin marks the record pinned on disk', readRepo('graphify-out/memory/LESSONS.md').includes('[pinned] UI E2E saved decision'));
  check('memory: pinned filter is offered', (await page.locator('.filters select').nth(2).locator('option').evaluateAll((opts) => opts.map((o) => o.value))).includes('pinned'));

  const editor = page.locator('.readcol textarea');
  await editor.fill('UI E2E edited decision');
  await button('.readcol', 'Save edit').click();
  await waitFor(async () => (await page.locator('.bigtext').innerText()) === 'UI E2E edited decision', 'edited memory detail');
  await waitBodyText('.readcol', 'edit');
  check('memory: edit updates the Markdown file', readRepo('graphify-out/memory/LESSONS.md').includes('UI E2E edited decision'));
  check('memory: edit appends history', readRepo('graphify-out/memory/HISTORY.md').includes('edit'));

  await button('.readcol', 'Archive').click();
  await waitButton('.readcol', 'Restore');
  await waitBodyText('.readcol', 'Done: archive');
  check('memory: archive moves the record to ARCHIVE.md', readRepo('graphify-out/memory/ARCHIVE.md').includes('UI E2E edited decision'));
  await page.locator('.filters select').nth(2).selectOption('archived');
  await waitFor(async () => (await page.locator('.listcol .row.rec').filter({ hasText: 'UI E2E edited decision' }).count()) === 1, 'archived record listed');
  await page.locator('.listcol .row.rec').filter({ hasText: 'UI E2E edited decision' }).first().click();
  await waitButton('.readcol', 'Restore');
  await button('.readcol', 'Restore').click();
  await waitButton('.readcol', 'Pin');
  await waitBodyText('.readcol', 'Done: restore');
  check('memory: restore puts the record back in LESSONS.md', readRepo('graphify-out/memory/LESSONS.md').includes('UI E2E edited decision'));
  check('memory: links are shown in detail', (await page.locator('.readcol').innerText()).includes('History'));
  await page.locator('.filters select').nth(2).selectOption('');
  await waitFor(async () => (await page.locator('.listcol').innerText()).includes('5 record(s)'), 'active list after restore');
}

async function testConflicts() {
  await gotoView('conflicts');
  await page.waitForSelector('.panel');
  const text = await page.locator('main').innerText();
  check('conflicts: seeded conflict pair is shown', text.includes('Use SQLite for project storage in pkg/store.go') && text.includes('Do not use SQLite for project storage in pkg/store.go'));
  check('conflicts: conflict badge and both choices exist', text.includes('conflict') && (await button('main', 'Keep this').count()) >= 1 && (await page.locator('button', { hasText: 'Keep this' }).count()) === 2);
  check('conflicts: local-only note is visible', text.includes('No AI, no network'));

  await button('main', 'Scan now (adds links)').click();
  await waitBodyText('main', 'Check found');
  await button('main', 'Dismiss').click();
  await waitBodyText('main', 'Reviewed: dismiss');
  await waitBodyText('main', 'No open conflicts');
  check('conflicts: dismiss resolves the link note', readRepo('graphify-out/memory/LINKS.md').includes('resolved:dismiss'));
  check('conflicts: dismiss is recorded in history', readRepo('graphify-out/memory/HISTORY.md').includes('review'));
  check('conflicts: nothing was archived by dismiss', readRepo('graphify-out/memory/LESSONS.md').includes('Do not use SQLite for project storage'));
}

async function testHandoffs() {
  await gotoView('handoffs');
  await waitFor(async () => (await page.locator('.listcol .row.rec').count()) === 1, 'one handoff');
  await page.locator('.listcol .row.rec').filter({ hasText: 'Ship the storage tests' }).first().click();
  await waitFor(async () => (await page.locator('.readcol h2').innerText()) === 'Ship the storage tests', 'handoff detail');
  await button('.readcol', 'Claim').click();
  await waitFor(async () => (await page.locator('.readcol .badge').first().innerText()).trim() === 'claimed', 'handoff claimed');
  await page.locator('input[placeholder="Add one line"]').fill('E2E finished store tests');
  await button('.readcol', 'Add').click();
  await waitBodyText('.readcol', 'E2E finished store tests');
  await page.locator('.readcol select').selectOption('verify');
  await page.locator('input[placeholder="Add one line"]').fill('Run go test ./...');
  await button('.readcol', 'Add').click();
  await waitBodyText('.readcol', 'Run go test ./...');
  await button('.readcol', 'Close').click();
  await waitFor(async () => (await page.locator('.readcol .badge').first().innerText()).trim() === 'closed', 'handoff closed');
  await waitButton('.readcol', 'Reopen');
  const files = fs.readdirSync(path.join(repo, 'icm', 'handoffs')).filter((f) => f.endsWith('.md'));
  const shipped = files.map((f) => readRepo(`icm/handoffs/${f}`)).find((t) => t.includes('Ship the storage tests'));
  check('handoffs: close writes status and sections to disk', shipped && shipped.includes('- status: closed') && shipped.includes('E2E finished store tests') && shipped.includes('Run go test ./...'), shipped || 'file not found');
  await button('.readcol', 'Reopen').click();
  await waitFor(async () => (await page.locator('.readcol .badge').first().innerText()).trim() === 'open', 'handoff reopened');
  check('handoffs: reopen writes open status', files.map((f) => readRepo(`icm/handoffs/${f}`)).some((t) => t.includes('Ship the storage tests') && t.includes('- status: open')));

  await page.locator('input[placeholder="Goal for the next agent"]').fill('Follow up from UI E2E');
  await button('.newbox', 'Create').click();
  await waitFor(async () => (await page.locator('.readcol h2').innerText()) === 'Follow up from UI E2E', 'new handoff detail');
  check('handoffs: Create adds a handoff file', fs.readdirSync(path.join(repo, 'icm', 'handoffs')).some((f) => f.endsWith('.md') && readRepo(`icm/handoffs/${f}`).includes('Follow up from UI E2E')));
  await waitFor(async () => (await page.locator('.listcol .row.rec').count()) === 2, 'two handoffs');
}

async function testStages() {
  await gotoView('stages');
  await waitFor(async () => (await page.locator('.listcol .row.rec').count()) === 5, 'five stages');
  await page.locator('.listcol .row.rec').filter({ hasText: '03-implementation' }).first().click();
  const content = '# Implementation\n\nEdited by UI E2E.\n';
  await page.locator('.readcol textarea').fill(content);
  await button('.readcol', 'Save 03-implementation').click();
  await waitBodyText('.readcol', 'Saved 03-implementation');
  check('stages: save writes CONTEXT.md', readRepo('icm/03-implementation/CONTEXT.md') === content, readRepo('icm/03-implementation/CONTEXT.md'));
}

async function testKnowledge() {
  await gotoView('knowledge');
  await page.waitForSelector('.panel');
  const text = await page.locator('main').innerText();
  const lower = text.toLowerCase();
  check('knowledge: topics group records with ids', lower.includes('storage') && lower.includes('ui') && lower.includes('ui e2e edited decision'), text.slice(0, 300));
  check('knowledge: global preference is grouped', text.includes('Prefer short status updates'));
  check('knowledge: records carry badges', (await page.locator('.panel .badge').count()) >= 4);
}

async function testGraph() {
  await gotoView('graph');
  await page.waitForSelector('.listcol .row.rec');
  await waitBodyText('main', 'nodes');
  check('graph: nodes and edges summary shown', /\d+ nodes · \d+ edges/.test(await page.locator('main').innerText()));
  await page.locator('.listcol .row.rec').filter({ hasText: 'StoreRecord' }).first().click();
  await waitFor(async () => (await page.locator('.readcol h3').innerText()) === 'StoreRecord', 'StoreRecord node selected');
  check('graph: selected node shows file and kind', (await page.locator('.readcol').innerText()).includes('function'));

  await button('.readcol', 'Explain').click();
  await waitFor(async () => (await page.locator('pre.panel.small').count()) === 1 && (await page.locator('pre.panel.small').innerText()).length > 0, 'explain output');
  const explained = await page.locator('pre.panel.small').innerText();
  check('graph: Explain returns text about the node', explained.includes('StoreRecord'), explained.slice(0, 120));

  const filter = page.locator('input[placeholder="Filter nodes…"]');
  await filter.fill('ReadRecord');
  await waitFor(async () => {
    const rows = await page.locator('.listcol .row.rec').allInnerTexts();
    return rows.length > 0 && rows.every((t) => t.includes('ReadRecord'));
  }, 'filter shows only ReadRecord');
  check('graph: filter narrows nodes', (await page.locator('.listcol .row.rec').count()) === 1);
  await filter.fill('');

  await page.locator('input[placeholder="Ask the graph: where is auth handled"]').fill('StoreRecord');
  await button('main', 'Query').click();
  await waitFor(async () => (await page.locator('pre.panel.small').count()) === 1 && (await page.locator('pre.panel.small').innerText()).length > 0, 'query output');
  const queried = await page.locator('pre.panel.small').innerText();
  check('graph: Query returns output', queried.includes('StoreRecord'), queried.slice(0, 120));
  await button('main', 'Rebuild graph').click();
  await waitBodyText('main', 'nodes');
  check('graph: Rebuild graph keeps the graph view', (await page.locator('main').innerText()).includes('StoreRecord'));
}

async function testSkills() {
  await gotoView('skills');
  await waitFor(async () => (await page.locator('.listcol .row.rec').count()) === 2, 'two skill copies');
  const listText = await page.locator('.listcol').innerText();
  check('skills: inventory lists claude and agents copies', listText.includes('claude') && listText.includes('agents') && listText.includes('release-notes'));
  await page.locator('.listcol .row.rec').first().click();
  await waitFor(async () => (await page.locator('.readcol h3').textContent())?.trim() === 'release-notes', 'skill detail');
  const detail = await page.locator('.readcol').innerText();
  check('skills: detail shows SKILL.md and both hashes', detail.includes('Write short notes.') && detail.includes('claude ·') && detail.includes('agents ·'));
  check('skills: inventory is read-only in the UI', (await page.locator('.readcol button').count()) === 0);
}

async function testSessions() {
  await gotoView('sessions');
  await waitFor(async () => (await page.locator('.listcol .row.rec').count()) === 1, 'one session');
  await page.locator('.listcol .row.rec').first().click();
  await waitFor(async () => (await page.locator('.readcol pre.panel').count()) === 1, 'session detail');
  const content = await page.locator('.readcol pre.panel').innerText();
  check('sessions: detail shows the summary', content.includes('UI E2E session') && content.includes('Saved from the UI E2E test.'));
  const sessionFiles = fs.readdirSync(path.join(repo, 'graphify-out', 'sessions'));
  check('sessions: summary exists as Markdown on disk', sessionFiles.some((f) => f.endsWith('.md') && readRepo(`graphify-out/sessions/${f}`).includes('Saved from the UI E2E test.')));
}

async function testAI() {
  await gotoView('ai');
  await waitBodyText('main', 'Mode:');
  const statusText = await page.locator('.panel').first().innerText();
  check('ai: status shows assist mode and command provider', statusText.includes('assist') && statusText.includes('command') && statusText.includes('Calls today: 1 of'), statusText);
  const proposalsFile = path.join(repo, 'graphify-out', 'ai', 'proposals.json');
  const before = readJson(proposalsFile);
  check('ai: two pending proposals seeded', Array.isArray(before) && before.length === 2 && before.every((p) => p.status === 'pending'), JSON.stringify(before.map((p) => p.status)));
  await waitBodyText('main', 'Pending proposals');
  const pendingPanel = page.locator('.panel').filter({ has: page.locator('h3', { hasText: 'Pending proposals' }) });
  await waitFor(async () => (await pendingPanel.locator('.row.gap.wrap').count()) === 2, 'two pending proposal rows');

  await button('main', 'Test connection').click();
  await waitFor(async () => {
    const text = await page.locator('.ok').first().innerText().catch(() => '');
    return text.length > 0 && !text.includes('Testing provider');
  }, 'provider test answer');
  check('ai: Test connection calls the fake provider', fs.existsSync(markerFile), 'marker file missing');

  const firstText = before[0].text;
  const secondText = before[1].text;
  await pendingPanel.locator('.row.gap.wrap').first().locator('button', { hasText: 'Approve' }).click();
  await waitBodyText('main', 'Proposal approved.');
  await waitFor(async () => (await pendingPanel.locator('.row.gap.wrap').count()) === 1, 'one pending proposal left');
  const afterApprove = readJson(proposalsFile);
  check('ai: approve saves the record and updates the proposal', afterApprove.some((p) => p.status === 'approved' && p.text === firstText && p.record_id) && readRepo('graphify-out/memory/LESSONS.md').includes(firstText), JSON.stringify(afterApprove.map((p) => [p.text, p.status])));
  await screenshot('12-ai-after-approve');

  await pendingPanel.locator('.row.gap.wrap').first().locator('button', { hasText: 'Reject' }).click();
  await waitBodyText('main', 'Proposal rejected.');
  await waitFor(async () => (await pendingPanel.locator('.row.gap.wrap').count()) === 0, 'no pending proposals');
  const afterReject = readJson(proposalsFile);
  check('ai: reject marks the proposal rejected and saves nothing', afterReject.some((p) => p.status === 'rejected' && p.text === secondText) && !readRepo('graphify-out/memory/LESSONS.md').includes(secondText), JSON.stringify(afterReject.map((p) => [p.text, p.status])));
  check('ai: recent proposals panel shows decisions', (await page.locator('main').innerText()).includes('approved') && (await page.locator('main').innerText()).includes('rejected'));
  const audit = readRepo('graphify-out/ai/audit.log');
  check('ai: audit log has a test call and summary entry', audit.includes('"job":"test"') && audit.includes('"job":"summary"'), audit.slice(0, 200));
}

async function testHealth() {
  await gotoView('health');
  await page.waitForSelector('pre.panel');
  const raw = await page.locator('pre.panel').innerText();
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch (error) {
    check('health: doctor JSON is valid', false, error.message);
  }
  check('health: doctor JSON has a checks list', Array.isArray(parsed.checks) && parsed.checks.length > 0 && parsed.checks.every((c) => typeof c.ok === 'boolean'), JSON.stringify(parsed).slice(0, 200));
  check('health: doctor reports safe workspace checks', parsed.checks.some((c) => String(c.name).includes('ICM folders exist') && c.ok === true), JSON.stringify(parsed.checks).slice(0, 200));
}

async function main() {
  fs.mkdirSync(screensDir, { recursive: true });
  if (!fs.existsSync(icmBin)) throw new Error(`missing ${icmBin}; run make build first`);
  // A fixed fixture path keeps the rendered root path identical between runs.
  tempRoot = process.env.ICM_UI_E2E_TMP || path.join(os.tmpdir(), 'icm-ui-e2e-fixture');
  fs.rmSync(tempRoot, { recursive: true, force: true });
  fs.mkdirSync(tempRoot, { recursive: true });
  repo = path.join(tempRoot, 'repo');
  home = path.join(tempRoot, 'home');
  promptFile = path.join(tempRoot, 'prompt.txt');
  markerFile = path.join(tempRoot, 'provider-ran');
  fs.mkdirSync(repo, { recursive: true });
  fs.mkdirSync(home, { recursive: true });
  const env = seed();
  server = await startServer(env);

  const requireFromExt = createRequire(path.join(repoRoot, 'editors', 'vscode', 'package.json'));
  let chromium;
  const playwrightModules = [];
  try {
    const local = requireFromExt('playwright-core');
    chromium = local.chromium;
    playwrightModules.push(local);
  } catch {
    // the repo dependency is missing; use the global install below
  }
  if (!chromium) {
    const globalRoot = spawnSync('npm', ['root', '-g'], { encoding: 'utf8' }).stdout?.trim();
    if (globalRoot) {
      try {
        const globalMod = require(path.join(globalRoot, 'playwright'));
        chromium = globalMod.chromium;
        playwrightModules.push(globalMod);
      } catch {
        // handled by the error below
      }
    }
  }
  if (!chromium) throw new Error('playwright-core is missing; run npm install in editors/vscode');
  let globalMod = null;
  try {
    const globalRoot = spawnSync('npm', ['root', '-g'], { encoding: 'utf8' }).stdout?.trim();
    if (globalRoot) globalMod = require(path.join(globalRoot, 'playwright'));
    if (globalMod) playwrightModules.push(globalMod);
  } catch {
    // global Playwright is optional when the repo dependency has a browser
  }
  const executablePath = findChromium(playwrightModules);
  browser = await chromium.launch({ executablePath, headless: true });
  context = await browser.newContext({
    viewport: VIEWPORT,
    deviceScaleFactor: 1,
    locale: 'en-US',
    timezoneId: 'UTC',
    colorScheme: 'light',
    reducedMotion: 'reduce',
  });
  page = await context.newPage();
  page.on('pageerror', (error) => consoleErrors.push(`pageerror: ${error.message}`));
  page.on('console', (msg) => { if (msg.type() === 'error') consoleErrors.push(`console: ${msg.text()}`); });
  await page.goto(server.info.url, { waitUntil: 'load' });
  await page.waitForSelector('.cards .card');

  check('server: startup JSON has a loopback URL', /^http:\/\/127\.0\.0\.1:\d+/.test(server.info.url), server.info.url);
  check('determinism: fixed clock is reflected in seeded files', readRepo('graphify-out/memory/LESSONS.md').includes(`[${FIXED_CLOCK_TEXT}]`), readRepo('graphify-out/memory/LESSONS.md').slice(0, 200));
  check('determinism: isolated HOME holds the AI config', fs.existsSync(path.join(home, '.icm', 'config.json')) && !fs.existsSync(path.join(os.homedir(), '.icm', 'e2e-marker-never')), home);

  await runTour();
  await testHome();
  await testMemory();
  await testConflicts();
  await testHandoffs();
  await testStages();
  await testKnowledge();
  await testGraph();
  await testSkills();
  await testSessions();
  await testAI();
  await testHealth();
  check('no browser console or page errors', consoleErrors.length === 0, consoleErrors.join(' | '));
  check('ui server wrote no errors to stderr', !serverErrors.trim(), serverErrors);
}

try {
  await main();
  console.log(`\nPASS - ${checks.length} checks, ${screenshots.length} screenshots`);
} catch (error) {
  ok = false;
  console.error(`\nFAIL - ${error.message}`);
} finally {
  try { if (context) await context.close(); } catch { /* ignore */ }
  try { if (browser) await browser.close(); } catch { /* ignore */ }
  try { if (server && server.child) server.child.kill(); } catch { /* ignore */ }
  fs.mkdirSync(outDir, { recursive: true });
  const report = {
    ok,
    checks: checks.length,
    failed: checks.filter((c) => !c.ok),
    checksDetail: checks,
    screenshots,
    viewport: VIEWPORT,
    clock: FIXED_CLOCK,
    timezone: 'UTC',
    palette: {
      paper: '#f6f4ef',
      ink: '#1f1d1a',
      ink2: '#5b554b',
      clay: '#b0563a',
      contrast: {
        inkOnPaper: Number(contrast('#1f1d1a', '#f6f4ef').toFixed(2)),
        ink2OnPaper: Number(contrast('#5b554b', '#f6f4ef').toFixed(2)),
        clayOnPaper: Number(contrast('#b0563a', '#f6f4ef').toFixed(2)),
        whiteOnClay: Number(contrast('#ffffff', '#b0563a').toFixed(2)),
      },
    },
    consoleErrors,
    durationMs: Date.now() - startedAt,
    artifactDir: path.relative(repoRoot, outDir),
  };
  fs.writeFileSync(path.join(outDir, 'report.json'), JSON.stringify(report, null, 2) + '\n');
  if (tempRoot && process.env.ICM_UI_E2E_KEEP !== '1') {
    try { fs.rmSync(tempRoot, { recursive: true, force: true }); } catch { /* ignore */ }
  } else if (tempRoot) {
    console.log(`kept temp workspace: ${tempRoot}`);
  }
  if (!ok) process.exitCode = 1;
}
