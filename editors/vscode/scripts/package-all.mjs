// Package one general VSIX (no binary; uses PATH or the install command) and
// one VSIX per platform target with the icm binary staged under bin/<go-target>/.
// Usage: node scripts/package-all.mjs
// Build the six binaries first into ../../dist (make release) or set ICM_DIST_DIR.
import { execFileSync } from 'node:child_process';
import { copyFile, chmod, mkdir, readdir, rm, stat } from 'node:fs/promises';
import path from 'node:path';

// goTarget matches the folder the extension looks in: bin/<go-target>/icm.
// vsceTarget must be a VS Code target name accepted by `vsce package --target`.
const targets = [
  { goTarget: 'darwin-amd64', vsceTarget: 'darwin-x64', dist: 'icm-darwin-amd64' },
  { goTarget: 'darwin-arm64', vsceTarget: 'darwin-arm64', dist: 'icm-darwin-arm64' },
  { goTarget: 'linux-amd64', vsceTarget: 'linux-x64', dist: 'icm-linux-amd64' },
  { goTarget: 'linux-arm64', vsceTarget: 'linux-arm64', dist: 'icm-linux-arm64' },
  { goTarget: 'windows-amd64', vsceTarget: 'win32-x64', dist: 'icm-windows-amd64.exe' },
  { goTarget: 'windows-arm64', vsceTarget: 'win32-arm64', dist: 'icm-windows-arm64.exe' },
];
const distDir = process.env.ICM_DIST_DIR || path.resolve('../../dist');
const outDir = process.env.ICM_VSIX_DIR || path.resolve('dist-vsix');
const vsce = process.platform === 'win32' ? 'vsce.cmd' : 'vsce';

await rm(outDir, { recursive: true, force: true });
await mkdir(outDir, { recursive: true });

function runVsce(args) {
  execFileSync(vsce, args, { stdio: 'inherit', shell: process.platform === 'win32' });
}

// Always package the minified production bundle, never a dev build.
execFileSync(process.execPath, ['esbuild.mjs', '--production'], { stdio: 'inherit' });

// General package: no bundled binary. Users can install the CLI from the extension.
await rm('bin', { recursive: true, force: true });
runVsce(['package', '--no-dependencies', '--out', path.join(outDir, 'icm-agent-memory.vsix')]);

for (const { goTarget, vsceTarget, dist } of targets) {
  const source = path.join(distDir, dist);
  const info = await stat(source).catch(() => null);
  if (!info) {
    console.error(`missing binary ${source}; run "make release" first`);
    process.exit(1);
  }
  await rm('bin', { recursive: true, force: true });
  await mkdir(path.join('bin', goTarget), { recursive: true });
  const name = goTarget.startsWith('windows-') ? 'icm.exe' : 'icm';
  const dest = path.join('bin', goTarget, name);
  await copyFile(source, dest);
  if (name === 'icm') await chmod(dest, 0o755);
  runVsce([
    'package',
    '--no-dependencies',
    '--target',
    vsceTarget,
    '--out',
    path.join(outDir, `icm-agent-memory-${vsceTarget}.vsix`),
  ]);
}
await rm('bin', { recursive: true, force: true });
console.log('VSIX files:', (await readdir(outDir)).join(', '));
