// Performance checks for the extension bundle and the icm CLI commands the
// extension uses. Budgets are generous to stay stable on shared CI runners.
//
// Usage: npm run test:perf
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const extRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = path.resolve(extRoot, '..', '..');
const icmName = process.platform === 'win32' ? 'icm.exe' : 'icm';
const icmBin = process.env.ICM_BIN || path.join(repoRoot, 'bin', icmName);

let failed = false;
function report(name, value, budget, unit = 'ms') {
  const ok = value <= budget;
  if (!ok) failed = true;
  console.log(`${ok ? 'ok  ' : 'FAIL'} - ${name}: ${value} ${unit} (budget ${budget} ${unit})`);
}

if (!fs.existsSync(icmBin)) {
  console.error(`Missing icm binary at ${icmBin}. Build it first: make build (or set ICM_BIN).`);
  process.exit(1);
}

// 1. Bundle size budgets (production build).
const sizes = [
  // Version checks, update policy, and security validation add about 8 KiB.
  ['extension.js', 'dist/extension.js', 170 * 1024],
  ['webview.js', 'dist/webview.js', 350 * 1024],
  ['webview.css', 'dist/webview.css', 50 * 1024],
];
let total = 0;
for (const [label, rel, budget] of sizes) {
  const file = path.join(extRoot, rel);
  if (!fs.existsSync(file)) {
    console.error(`Missing ${rel}. Run "npm run build:production" first.`);
    process.exit(1);
  }
  const size = fs.statSync(file).size;
  total += size;
  report(`bundle ${label}`, size, budget, 'bytes');
}
report('bundle total', total, 600 * 1024, 'bytes');

// 2. CLI latency for the commands the sidebar calls.
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-perf-'));
const workspace = path.join(tmp, 'workspace');
fs.mkdirSync(workspace);
for (let i = 0; i < 20; i++) {
  fs.writeFileSync(
    path.join(workspace, `file${i}.go`),
    `package main\n\nfunc Handler${i}() { Helper${(i + 1) % 20}() }\nfunc Helper${i}() {}\n`,
  );
}
const env = {
  ...process.env,
  PATH: `${path.dirname(icmBin)}${path.delimiter}${process.env.PATH ?? ''}`,
  ICM_SKIP_GRAPH: '1',
};
function timed(args, runs = 3) {
  const samples = [];
  for (let i = 0; i < runs; i++) {
    const start = process.hrtime.bigint();
    execFileSync(icmBin, args, { cwd: workspace, env, stdio: 'ignore' });
    samples.push(Number(process.hrtime.bigint() - start) / 1e6);
  }
  samples.sort((a, b) => a - b);
  return Math.round(samples[Math.floor(samples.length / 2)]);
}
try {
  timed(['init', '--harness', 'agents'], 1);
  report('icm detect', timed(['detect']), 1500);
  report('icm status', timed(['status']), 1500);
  report('icm recall', timed(['recall']), 1500);
  report('icm remember', timed(['remember', 'perf lesson', '05-reflection']), 3000);
  report('icm graph update (20 files)', timed(['graph', 'update', '.'], 1), 15000);

  // MCP handshake: initialize, tools/list, and recall_lessons over stdio.
  const mcpInput = [
    { jsonrpc: '2.0', id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'perf', version: '1' } } },
    { jsonrpc: '2.0', method: 'notifications/initialized', params: {} },
    { jsonrpc: '2.0', id: 2, method: 'tools/list', params: {} },
    { jsonrpc: '2.0', id: 3, method: 'tools/call', params: { name: 'recall_lessons', arguments: {} } },
  ]
    .map((m) => JSON.stringify(m))
    .join('\n');
  const samples = [];
  let mcpOut = '';
  for (let i = 0; i < 3; i++) {
    const start = process.hrtime.bigint();
    const res = spawnSync(icmBin, ['mcp'], { cwd: workspace, env, input: `${mcpInput}\n`, encoding: 'utf8', timeout: 15000 });
    samples.push(Number(process.hrtime.bigint() - start) / 1e6);
    mcpOut = res.stdout ?? '';
  }
  samples.sort((a, b) => a - b);
  const mcpMs = Math.round(samples[Math.floor(samples.length / 2)]);
  report('icm mcp handshake (initialize + tools/list + recall)', mcpMs, 1500);
  if (!mcpOut.includes('recall_lessons') || !mcpOut.includes('remember_lesson')) {
    failed = true;
    console.log('FAIL - icm mcp handshake did not return the expected tools');
  }
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}

if (failed) {
  console.error('Performance budgets failed.');
  process.exit(1);
}
console.log('Performance checks passed.');
