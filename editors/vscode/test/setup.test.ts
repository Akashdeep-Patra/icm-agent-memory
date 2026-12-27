import test from 'node:test';
import assert from 'node:assert/strict';
import {
  FULL_SETUP_PROMPT_KEY,
  fullSetupConsentMessage,
  fullSetupPromptDecision,
  fullSetupStartDecision,
} from '../src/core/setup';

test('full setup prompt appears only for a trusted folder with a missing, unconfigured CLI', () => {
  const base = {
    trusted: true,
    enabled: true,
    root: '/repo',
    cliFound: false,
    cliSource: null,
    alreadyPrompted: false,
    running: false,
  };
  assert.deepEqual(fullSetupPromptDecision(base), { prompt: true, reason: 'cli-missing' });
  assert.equal(fullSetupPromptDecision({ ...base, trusted: false }).reason, 'untrusted');
  assert.equal(fullSetupPromptDecision({ ...base, enabled: false }).reason, 'prompt-disabled');
  assert.equal(fullSetupPromptDecision({ ...base, root: null }).reason, 'no-folder');
  assert.equal(fullSetupPromptDecision({ ...base, cliFound: true }).reason, 'cli-found');
  assert.equal(fullSetupPromptDecision({ ...base, cliSource: 'config' }).reason, 'invalid-config');
  assert.equal(fullSetupPromptDecision({ ...base, alreadyPrompted: true }).reason, 'already-prompted');
  assert.equal(fullSetupPromptDecision({ ...base, running: true }).reason, 'running');
  assert.equal(FULL_SETUP_PROMPT_KEY.length > 0, true);
});

test('full setup start guard blocks untrusted, missing folder, invalid config, busy, and existing CLI', () => {
  const base = {
    trusted: true,
    root: '/repo',
    cliFound: false,
    configuredMissing: false,
    running: false,
  };
  assert.deepEqual(fullSetupStartDecision(base), { ok: true, reason: 'ok' });
  assert.equal(fullSetupStartDecision({ ...base, trusted: false }).reason, 'untrusted');
  assert.equal(fullSetupStartDecision({ ...base, root: null }).reason, 'no-folder');
  assert.equal(fullSetupStartDecision({ ...base, configuredMissing: true }).reason, 'invalid-config');
  assert.equal(fullSetupStartDecision({ ...base, running: true }).reason, 'running');
  assert.equal(fullSetupStartDecision({ ...base, cliFound: true }).reason, 'cli-found');
});

test('full setup consent names the release, checksum check, overwrite rule, and install-only choice', () => {
  const text = fullSetupConsentMessage({
    root: '/repo',
    initialized: false,
    platform: 'darwin',
    arch: 'arm64',
    version: 'latest',
    managedDir: '/storage/bin',
  });
  assert.match(text, /latest stable CLI release/);
  assert.match(text, /darwin\/arm64/);
  assert.match(text, /SHA256SUMS/);
  assert.match(text, /64 MiB limit/);
  assert.match(text, /icm init --harness auto/);
  assert.match(text, /icm doctor/);
  assert.match(text, /Existing files are never overwritten/);
  assert.match(text, /Install CLI Only/);
  const pinned = fullSetupConsentMessage({
    root: '/repo',
    initialized: true,
    platform: 'linux',
    arch: 'x64',
    version: 'v1.5.2',
    managedDir: '/storage/bin',
  });
  assert.match(pinned, /CLI release v1\.5\.2/);
  assert.match(pinned, /finish setup/);
  assert.doesNotMatch(pinned, /set up \/repo/);
});
