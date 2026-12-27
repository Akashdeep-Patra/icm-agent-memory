import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { cleanVersion, evaluateVersionStatus } from '../src/core/versionStatus';
import { CLI_COMPATIBLE_VERSION, EXTENSION_ID, EXTENSION_VERSION } from '../src/shared/version';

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
  assert.equal(pkg.icm?.cliVersion, CLI_COMPATIBLE_VERSION);
  assert.equal(`${pkg.publisher}.${pkg.name}`, EXTENSION_ID);
  const policy = pkg.contributes?.configuration?.properties?.['icm.updatePolicy'];
  assert.equal(policy?.default, 'prompt');
  assert.deepEqual(policy?.enum, ['off', 'prompt', 'auto']);
});

test('version status: matching CLI has no discrepancy and can auto-update from managed sources', () => {
  const status = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliVersion: '1.6.0',
    cliSource: 'managed',
    latestCliVersion: '1.6.0',
    latestExtensionVersion: '0.6.0',
  });
  assert.equal(status.relation, 'match');
  assert.equal(status.incompatible, false);
  assert.equal(status.cliUpdateAvailable, false);
  assert.equal(status.extensionUpdateAvailable, false);
  assert.equal(status.canAutoUpdateCli, true);
  assert.deepEqual(status.messages, []);
});

test('version status: an older CLI targets the CLI expected by this extension', () => {
  const status = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliVersion: 'v1.5.2',
    cliSource: 'path',
    latestCliVersion: '1.7.0',
    latestExtensionVersion: '0.6.0',
  });
  assert.equal(status.relation, 'older');
  assert.equal(status.incompatible, false);
  assert.equal(status.cliUpdateAvailable, true);
  assert.equal(status.cliUpdateTarget, 'v1.6.0');
  assert.equal(status.latestCliVersion, '1.7.0');
  assert.equal(status.canAutoUpdateCli, true);
  assert.match(status.messages[0] ?? '', /older than the CLI v1\.6\.0 expected by extension v0\.6\.0/);
  assert.match(status.messages[1] ?? '', /Latest CLI release is v1\.7\.0/);
});

test('version status: a CLI below the minimum supported version is incompatible', () => {
  const status = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliVersion: '1.2.0',
    cliSource: 'bundled',
  });
  assert.equal(status.relation, 'older');
  assert.equal(status.incompatible, true);
  assert.equal(status.canAutoUpdateCli, false);
  assert.equal(status.cliUpdateTarget, 'v1.6.0');
  assert.match(status.messages[0] ?? '', /older than the minimum supported CLI v1\.3\.3/);
});

test('version status: a newer CLI points to an extension update', () => {
  const status = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliVersion: '1.7.0',
    cliSource: 'config',
    latestCliVersion: '1.7.0',
    latestExtensionVersion: '0.7.0',
  });
  assert.equal(status.relation, 'newer');
  assert.equal(status.incompatible, false);
  assert.equal(status.cliUpdateAvailable, false);
  assert.equal(status.extensionUpdateAvailable, true);
  assert.equal(status.canAutoUpdateCli, false);
  assert.match(status.messages[0] ?? '', /newer than the CLI v1\.6\.0 expected/);
  assert.match(status.messages.join(' '), /Extension v0\.7\.0 is available/);
});

test('version status: missing and unknown CLI versions are distinguished', () => {
  const missing = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliFound: false,
  });
  assert.equal(missing.relation, 'missing');
  assert.equal(missing.cliUpdateAvailable, false);
  assert.match(missing.messages[0] ?? '', /CLI not found/);

  const unknown = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliVersion: 'dev',
  });
  assert.equal(unknown.relation, 'unknown');
  assert.equal(unknown.cliUpdateAvailable, false);
  assert.match(unknown.messages[0] ?? '', /not a comparable release/);
});

test('version status: extension update is detected independently of the CLI', () => {
  const status = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliVersion: '1.6.0',
    cliSource: 'managed',
    latestCliVersion: '1.6.0',
    latestExtensionVersion: '0.7.0',
  });
  assert.equal(status.relation, 'match');
  assert.equal(status.cliUpdateAvailable, false);
  assert.equal(status.extensionUpdateAvailable, true);
  assert.match(status.messages.join(' '), /Extension v0\.7\.0 is available/);
});

test('version status: an update-check error is reported without hiding the relation', () => {
  const status = evaluateVersionStatus({
    extensionVersion: '0.6.0',
    expectedCliVersion: '1.6.0',
    minCliVersion: '1.3.3',
    cliVersion: '1.5.2',
    error: 'network down',
  });
  assert.equal(status.relation, 'older');
  assert.equal(status.error, 'network down');
  assert.match(status.messages.join(' '), /Update check failed: network down/);
});

test('cleanVersion strips release tag prefixes', () => {
  assert.equal(cleanVersion('v1.6.0'), '1.6.0');
  assert.equal(cleanVersion('extension-v0.6.0'), '0.6.0');
  assert.equal(cleanVersion('  V0.7.0 '), '0.7.0');
  assert.equal(cleanVersion(undefined), '');
});
