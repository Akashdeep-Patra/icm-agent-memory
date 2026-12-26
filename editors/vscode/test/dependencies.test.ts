import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';

// These minimums come from the Dependabot alerts on editors/vscode/package-lock.json.
const MIN_SAFE: Record<string, string> = {
  minimatch: '11.0.8', // GHSA-g3hv-75wg-m249 and GHSA-c859-jr93-m5j4
  glob: '14.0.6', // GHSA-qxr8-q827-836c
};

const extRoot = path.resolve(__dirname, '..', '..');

function parse(version: string): [number, number, number] {
  const match = /^(\d+)\.(\d+)\.(\d+)/.exec(version);
  assert.ok(match, `invalid version: ${version}`);
  return [Number(match[1]), Number(match[2]), Number(match[3])];
}

function atLeast(version: string, minimum: string): boolean {
  const a = parse(version);
  const b = parse(minimum);
  for (let i = 0; i < 3; i++) {
    if (a[i]! !== b[i]!) return a[i]! > b[i]!;
  }
  return true;
}

function lockedVersions(lock: { packages?: Record<string, { version?: string }> }): Record<string, string[]> {
  const found: Record<string, Set<string>> = { minimatch: new Set(), glob: new Set() };
  for (const [key, entry] of Object.entries(lock.packages ?? {})) {
    const marker = 'node_modules/';
    const index = key.lastIndexOf(marker);
    if (index < 0 || !entry.version) continue;
    const name = key.slice(index + marker.length);
    if (name in found) found[name]!.add(entry.version);
  }
  return Object.fromEntries(Object.entries(found).map(([name, versions]) => [name, [...versions].sort()]));
}

test('package-lock.json resolves only patched minimatch and glob versions', () => {
  const lock = JSON.parse(fs.readFileSync(path.join(extRoot, 'package-lock.json'), 'utf8'));
  const versions = lockedVersions(lock);
  for (const [name, minimum] of Object.entries(MIN_SAFE)) {
    assert.ok(versions[name]?.length, `no locked ${name} package found`);
    for (const version of versions[name]!) {
      assert.ok(atLeast(version, minimum), `${name}@${version} is older than the patched ${minimum}`);
    }
  }
});

test('package.json overrides keep transitive minimatch and glob at patched versions', () => {
  const pkg = JSON.parse(fs.readFileSync(path.join(extRoot, 'package.json'), 'utf8')) as {
    overrides?: Record<string, string>;
  };
  for (const [name, minimum] of Object.entries(MIN_SAFE)) {
    const value = pkg.overrides?.[name];
    assert.ok(value, `package.json overrides.${name} is missing`);
    const pinned = value.replace(/^[\^~>=<\s]+/, '');
    assert.ok(atLeast(pinned, minimum), `overrides.${name} (${value}) is older than ${minimum}`);
  }
});

test('installed minimatch and glob match the patched lockfile versions', () => {
  const lock = JSON.parse(fs.readFileSync(path.join(extRoot, 'package-lock.json'), 'utf8'));
  const versions = lockedVersions(lock);
  for (const name of Object.keys(MIN_SAFE)) {
    const installedPath = path.join(extRoot, 'node_modules', name, 'package.json');
    if (!fs.existsSync(installedPath)) continue;
    const installed = (JSON.parse(fs.readFileSync(installedPath, 'utf8')) as { version: string }).version;
    assert.ok(versions[name]?.includes(installed), `installed ${name}@${installed} is not in package-lock.json`);
  }
});
