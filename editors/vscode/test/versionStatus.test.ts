import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { cleanVersion, evaluateVersionStatus, type VersionStatusInput } from '../src/core/versionStatus';
import { CLI_TESTED_VERSION, EXTENSION_ID, EXTENSION_VERSION } from '../src/shared/version';

test('package.json extension and CLI metadata stay in sync with shared constants', () => {
  const pkg = JSON.parse(fs.readFileSync(path.join(process.cwd(), 'package.json'), 'utf8')) as {
    name: string;
    publisher: string;
    version: string;
    icm?: { cliVersion?: string };
    contributes?: {
      configuration?: { properties?: Record<string, { default?: unknown; enum?: unknown[] }> };
    };
  };
  assert.equal(pkg.version, EXTENSION_VERSION);
  assert.equal(pkg.icm?.cliVersion, CLI_TESTED_VERSION);
  assert.equal(`${pkg.publisher}.${pkg.name}`, EXTENSION_ID);
  const policy = pkg.contributes?.configuration?.properties?.['icm.updatePolicy'];
  assert.equal(policy?.default, 'prompt');
  assert.deepEqual(policy?.enum, ['off', 'prompt', 'auto']);
});

function status(overrides: Partial<VersionStatusInput> = {}) {
  return evaluateVersionStatus({
    extensionVersion: '0.8.0',
    testedCliVersion: '1.8.0',
    minCliVersion: '1.3.3',
    cliVersion: '1.8.0',
    cliSource: 'managed',
    latestCliVersion: '1.8.0',
    latestExtensionVersion: '0.8.0',
    ...overrides,
  });
}

test('version status: matching tested CLI has no discrepancy and can auto-update from managed sources', () => {
  const result = status();
  assert.equal(result.relation, 'match');
  assert.equal(result.incompatible, false);
  assert.equal(result.cliUpdateAvailable, false);
  assert.equal(result.extensionUpdateAvailable, false);
  assert.equal(result.canAutoUpdateCli, true);
  assert.deepEqual(result.messages, []);
});

test('version status: older supported CLI targets the newest CLI release, not the tested version', () => {
  const result = status({
    testedCliVersion: '1.6.0',
    latestCliVersion: '1.8.0',
    cliVersion: 'v1.5.2',
    cliSource: 'path',
  });
  assert.equal(result.relation, 'older');
  assert.equal(result.incompatible, false);
  assert.equal(result.cliUpdateAvailable, true);
  assert.equal(result.cliUpdateTarget, 'v1.8.0');
  assert.equal(result.canAutoUpdateCli, true);
  assert.match(result.messages[0] ?? '', /older than the tested CLI v1\.6\.0.*still supported/);
  assert.match(result.messages[1] ?? '', /Latest CLI release is v1\.8\.0/);
});

test('version status: newer CLI than tested is compatible and never needs an extension update', () => {
  const result = status({ cliVersion: '1.9.0' });
  assert.equal(result.relation, 'newer');
  assert.equal(result.incompatible, false);
  assert.equal(result.extensionUpdateAvailable, false);
  assert.equal(result.cliUpdateAvailable, false);
  assert.match(result.messages[0] ?? '', /newer than the tested CLI v1\.8\.0.*still supported/);
  assert.doesNotMatch(result.messages.join(' '), /update the extension/i);
});

test('version status: CLI and extension updates are independent', () => {
  const cliOnly = status({ cliVersion: '1.9.0', latestCliVersion: '2.0.0' });
  assert.equal(cliOnly.relation, 'newer');
  assert.equal(cliOnly.cliUpdateAvailable, true);
  assert.equal(cliOnly.cliUpdateTarget, 'v2.0.0');
  assert.equal(cliOnly.extensionUpdateAvailable, false);

  const extensionOnly = status({ cliVersion: '1.9.0', latestExtensionVersion: '0.9.0' });
  assert.equal(extensionOnly.relation, 'newer');
  assert.equal(extensionOnly.incompatible, false);
  assert.equal(extensionOnly.cliUpdateAvailable, false);
  assert.equal(extensionOnly.extensionUpdateAvailable, true);
  assert.match(extensionOnly.messages.join(' '), /Extension v0\.9\.0 is available/);
});

test('version status boundary matrix: minimum CLI version is inclusive', () => {
  const cases: Array<[string, boolean, string]> = [
    ['1.3.2', true, 'older'],
    ['1.3.3', false, 'older'],
    ['1.3.4', false, 'older'],
    ['1.4.0', false, 'older'],
    ['1.7.9', false, 'older'],
    ['1.8.0', false, 'match'],
    ['1.8.1', false, 'newer'],
    ['1.9.0', false, 'newer'],
    ['2.0.0', false, 'newer'],
    ['10.0.0', false, 'newer'],
  ];
  for (const [cliVersion, incompatible, relation] of cases) {
    const result = status({ cliVersion });
    assert.equal(result.incompatible, incompatible, `minimum boundary for ${cliVersion}`);
    assert.equal(result.relation, relation, `relation for ${cliVersion}`);
    assert.notEqual(result.relation, 'missing');
  }
});

test('version status boundary matrix: tested CLI version is informational', () => {
  const lower = status({ cliVersion: '1.7.9', latestCliVersion: '1.8.0' });
  const equal = status({ cliVersion: '1.8.0', latestCliVersion: '1.8.0' });
  const higher = status({ cliVersion: '1.8.1', latestCliVersion: '1.8.1' });
  assert.equal(lower.relation, 'older');
  assert.equal(equal.relation, 'match');
  assert.equal(higher.relation, 'newer');
  for (const result of [lower, equal, higher]) {
    assert.equal(result.incompatible, false);
    assert.equal(result.canAutoUpdateCli, true);
  }
  assert.equal(lower.extensionUpdateAvailable, false);
  assert.equal(higher.extensionUpdateAvailable, false);
});

test('version status boundary matrix: update target follows the newest CLI release', () => {
  const older = status({ cliVersion: '1.7.9', latestCliVersion: '1.8.0' });
  const equal = status({ cliVersion: '1.8.0', latestCliVersion: '1.8.0' });
  const newer = status({ cliVersion: '1.8.1', latestCliVersion: '1.8.0' });
  assert.equal(older.cliUpdateAvailable, true);
  assert.equal(older.cliUpdateTarget, 'v1.8.0');
  assert.equal(equal.cliUpdateAvailable, false);
  assert.equal(equal.cliUpdateTarget, undefined);
  assert.equal(newer.cliUpdateAvailable, false);
  assert.equal(newer.cliUpdateTarget, undefined);
});

test('version status: a CLI below the minimum supported version is incompatible and can update from bundled', () => {
  const result = status({ cliVersion: '1.2.0', cliSource: 'bundled', latestCliVersion: '1.8.0' });
  assert.equal(result.relation, 'older');
  assert.equal(result.incompatible, true);
  assert.equal(result.canAutoUpdateCli, true);
  assert.equal(result.cliUpdateTarget, 'v1.8.0');
  assert.match(result.messages[0] ?? '', /older than the minimum supported CLI v1\.3\.3/);
});

test('version status: only an explicit icm.path disables automatic CLI updates', () => {
  const sources: Array<[string, boolean]> = [
    ['managed', true],
    ['bundled', true],
    ['path', true],
    ['common', true],
    ['config', false],
    ['', false],
    [null as unknown as string, false],
  ];
  for (const [cliSource, expected] of sources) {
    assert.equal(status({ cliSource }).canAutoUpdateCli, expected, `source ${String(cliSource)}`);
  }
});

test('version status: missing and unknown CLI versions are distinguished', () => {
  const missing = evaluateVersionStatus({
    extensionVersion: '0.8.0',
    testedCliVersion: '1.8.0',
    minCliVersion: '1.3.3',
    cliFound: false,
  });
  assert.equal(missing.relation, 'missing');
  assert.equal(missing.cliUpdateAvailable, false);
  assert.match(missing.messages[0] ?? '', /CLI not found.*tested with CLI v1\.8\.0/);

  const unknown = evaluateVersionStatus({
    extensionVersion: '0.8.0',
    testedCliVersion: '1.8.0',
    minCliVersion: '1.3.3',
    cliVersion: 'dev',
  });
  assert.equal(unknown.relation, 'unknown');
  assert.equal(unknown.cliUpdateAvailable, false);
  assert.match(unknown.messages[0] ?? '', /not a comparable release/);
});

test('version status: extension update is detected independently of the CLI', () => {
  const result = status({
    extensionVersion: '0.7.0',
    latestExtensionVersion: '0.8.0',
  });
  assert.equal(result.relation, 'match');
  assert.equal(result.cliUpdateAvailable, false);
  assert.equal(result.extensionUpdateAvailable, true);
  assert.match(result.messages.join(' '), /Extension v0\.8\.0 is available/);
});

test('version status: an update-check error is reported without hiding the relation', () => {
  const result = status({ cliVersion: '1.5.2', error: 'network down' });
  assert.equal(result.relation, 'older');
  assert.equal(result.error, 'network down');
  assert.match(result.messages.join(' '), /Update check failed: network down/);
});

test('cleanVersion strips release tag prefixes', () => {
  assert.equal(cleanVersion('v1.6.0'), '1.6.0');
  assert.equal(cleanVersion('extension-v0.6.0'), '0.6.0');
  assert.equal(cleanVersion('  V0.8.0 '), '0.8.0');
  assert.equal(cleanVersion(undefined), '');
});
