import { build } from 'esbuild';
import { readdir, rm } from 'node:fs/promises';
import path from 'node:path';

async function findTests(dir, skip) {
  const out = [];
  for (const entry of await readdir(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      if (skip.has(entry.name)) continue;
      out.push(...(await findTests(full, skip)));
    } else if (entry.name.endsWith('.test.ts')) {
      out.push(full);
    }
  }
  return out;
}

const withVscode = process.argv.includes('--vscode');

const tests = await findTests('test', new Set(withVscode ? ['fixture'] : ['vscode', 'fixture']));
if (tests.length === 0) {
  console.error('No test files found under test/');
  process.exit(1);
}
const outdir = withVscode ? 'out/vscode-test' : 'out/test';
await rm(outdir, { recursive: true, force: true });
await build({
  entryPoints: tests,
  outbase: 'test',
  outdir,
  bundle: true,
  platform: 'node',
  format: 'cjs',
  target: 'node20',
  sourcemap: 'inline',
  logLevel: 'info',
  external: ['vscode'],
  loader: { '.md': 'text', '.mdc': 'text' },
});
console.log(`Built ${tests.length} test files into ${outdir}`);
