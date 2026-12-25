// Publish the VSIX files in dist-vsix/ to the Visual Studio Marketplace and/or Open VSX.
//
// Usage:
//   node scripts/publish.mjs [marketplace] [openvsx] [--dry-run] [--oidc] [--trusted]
//
// Auth:
//   marketplace: VSCE_PAT env var, or --oidc (GitHub Actions trusted publishing)
//   openvsx:     OVSX_PAT env var, or --trusted (GitHub Actions trusted publishing;
//                the first release of an extension still needs a PAT)
//
// The universal package is always sent first, then the six platform packages.
// A token is never printed.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';

const args = process.argv.slice(2);
const flags = new Set(args.filter((a) => a.startsWith('--')));
const known = new Set(['--dry-run', '--oidc', '--trusted']);
for (const flag of flags) {
  if (!known.has(flag)) {
    console.error(`Unknown option: ${flag}`);
    process.exit(2);
  }
}
const dryRun = flags.has('--dry-run');
const useOidc = flags.has('--oidc');
const useTrusted = flags.has('--trusted');
const registries = args.filter((a) => !a.startsWith('--'));
const all = ['marketplace', 'openvsx'];
const requested = registries.length > 0 ? registries : all;
for (const registry of requested) {
  if (!all.includes(registry)) {
    console.error(`Unknown registry: ${registry}. Use marketplace and/or openvsx.`);
    process.exit(2);
  }
}

const pkg = JSON.parse(readFileSync('package.json', 'utf8'));
const distDir = process.env.ICM_VSIX_DIR || path.resolve('dist-vsix');
// Order matters for the Marketplace: universal first, then target packages.
const files = [
  'icm-agent-memory.vsix',
  'icm-agent-memory-darwin-arm64.vsix',
  'icm-agent-memory-darwin-x64.vsix',
  'icm-agent-memory-linux-arm64.vsix',
  'icm-agent-memory-linux-x64.vsix',
  'icm-agent-memory-win32-arm64.vsix',
  'icm-agent-memory-win32-x64.vsix',
];
const missing = files.filter((file) => !existsSync(path.join(distDir, file)));
if (missing.length > 0) {
  console.error('Missing VSIX files:');
  for (const file of missing) console.error(`  ${path.join(distDir, file)}`);
  console.error('Run "npm run package:all" first.');
  process.exit(1);
}

const binExt = process.platform === 'win32' ? '.cmd' : '';
function toolPath(name) {
  const resolved = path.resolve('node_modules', '.bin', name + binExt);
  if (!existsSync(resolved)) {
    console.error(`Cannot find ${name}. Run "npm install" in editors/vscode first.`);
    process.exit(1);
  }
  return resolved;
}

function runStep(label, command, commandArgs) {
  console.log(`\n[${label}] ${path.basename(command)} ${commandArgs.join(' ')}`);
  if (dryRun) return;
  const result = spawnSync(command, commandArgs, {
    stdio: 'inherit',
    env: process.env,
    shell: process.platform === 'win32',
  });
  if (result.error) {
    console.error(`[${label}] ${result.error.message}`);
    process.exit(1);
  }
  if (result.status !== 0) {
    console.error(`[${label}] failed with exit code ${result.status ?? 'unknown'}`);
    process.exit(result.status ?? 1);
  }
}

function publishMarketplace() {
  if (!useOidc && !process.env.VSCE_PAT) {
    const message =
      'VSCE_PAT is not set. Create an Azure DevOps token with Marketplace > Manage for all accessible organizations ' +
      'and set VSCE_PAT, or run in GitHub Actions with trusted publishing and --oidc.';
    if (!dryRun) {
      console.error(message);
      process.exit(1);
    }
    console.warn(`note: ${message}`);
  }
  if (useOidc && process.env.VSCE_PAT) {
    console.error('Use either VSCE_PAT or --oidc, not both.');
    process.exit(1);
  }
  const vsce = toolPath('vsce');
  for (const file of files) {
    const commandArgs = ['publish', '--no-dependencies', '--packagePath', path.join(distDir, file)];
    if (useOidc) commandArgs.push('--oidc');
    runStep('marketplace', vsce, commandArgs);
  }
}

function publishOpenVsx() {
  if (!useTrusted && !process.env.OVSX_PAT) {
    const message =
      'OVSX_PAT is not set. Create an Open VSX access token at https://open-vsx.org/user-settings/tokens and set OVSX_PAT. ' +
      'Trusted publishing (--trusted) works only after a first release exists.';
    if (!dryRun) {
      console.error(message);
      process.exit(1);
    }
    console.warn(`note: ${message}`);
  }
  if (useTrusted && process.env.OVSX_PAT) {
    console.error('Use either OVSX_PAT or --trusted, not both.');
    process.exit(1);
  }
  const ovsx = toolPath('ovsx');
  for (const file of files) {
    const commandArgs = ['publish', path.join(distDir, file)];
    if (useTrusted) commandArgs.push('--trusted-publishing');
    runStep('openvsx', ovsx, commandArgs);
  }
}

console.log(
  `${dryRun ? 'Dry run' : 'Publishing'} ${pkg.publisher}.${pkg.name} v${pkg.version} to: ${requested.join(', ')}`,
);
for (const registry of requested) {
  if (registry === 'marketplace') publishMarketplace();
  else publishOpenVsx();
}
console.log(dryRun ? '\nDry run complete. No upload happened.' : '\nPublish complete.');
