// Copy a built icm binary into bin/<target>/ for a platform-specific VSIX.
// Usage: node scripts/stage-binary.mjs <path-to-binary> <target>
// target: darwin-amd64 | darwin-arm64 | linux-amd64 | linux-arm64 | windows-amd64 | windows-arm64
import { chmod, copyFile, mkdir, rm, stat } from 'node:fs/promises';
import path from 'node:path';

const [, , source, target] = process.argv;
const targets = new Set([
  'darwin-amd64',
  'darwin-arm64',
  'linux-amd64',
  'linux-arm64',
  'windows-amd64',
  'windows-arm64',
]);
if (!source || !target || !targets.has(target)) {
  console.error('usage: node scripts/stage-binary.mjs <path-to-binary> <target>');
  process.exit(2);
}
const info = await stat(source).catch(() => null);
if (!info || !info.isFile()) {
  console.error(`binary not found: ${source}`);
  process.exit(1);
}
const name = target.startsWith('windows-') ? 'icm.exe' : 'icm';
const destDir = path.join('bin', target);
await rm('bin', { recursive: true, force: true });
await mkdir(destDir, { recursive: true });
const dest = path.join(destDir, name);
await copyFile(source, dest);
if (name === 'icm') await chmod(dest, 0o755);
console.log(`staged ${source} -> ${dest}`);
