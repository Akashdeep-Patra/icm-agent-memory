import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import nodePath from 'node:path';

const repoRoot = nodePath.resolve(__dirname, '../../../..');
const workflowDir = nodePath.join(repoRoot, '.github', 'workflows');
const workflowFiles = fs
  .readdirSync(workflowDir)
  .filter((name) => name.endsWith('.yml') || name.endsWith('.yaml'))
  .sort();

function read(name: string): string {
  return fs.readFileSync(nodePath.join(workflowDir, name), 'utf8');
}

test('workflow actions are pinned to reviewed full commit SHAs', () => {
  assert.ok(workflowFiles.length >= 4);
  for (const name of workflowFiles) {
    const text = read(name);
    for (const line of text.split(/\r?\n/)) {
      const match = /^\s*-?\s*uses:\s*(\S+)(.*)$/.exec(line);
      if (!match) continue;
      const ref = match[1] ?? '';
      assert.doesNotMatch(ref, /@v\d+(\.\d+)*$/, `${name}: mutable tag ${ref}`);
      assert.match(ref, /^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+@[0-9a-f]{40}$/, `${name}: not pinned to a full SHA: ${ref}`);
      assert.match(match[2] ?? '', /#\s*v?\d+\.\d+\.\d+/, `${name}: missing readable version comment for ${ref}`);
    }
  }
});

test('checkouts drop persisted credentials except where a release tag is pushed', () => {
  const extensionPublish = read('extension-publish.yml');
  assert.match(extensionPublish, /uses: actions\/checkout@[0-9a-f]{40}[^\n]*\n\s+with:\s*\n\s+fetch-depth:\s*0\s*\n\s+persist-credentials:\s*false/);

  for (const name of ['ci.yml', 'extension.yml', 'release.yml']) {
    const text = read(name);
    const checkouts = text.match(/uses: actions\/checkout@/g) ?? [];
    const disabled = text.match(/persist-credentials:\s*false/g) ?? [];
    const expectedDisabled = name === 'release.yml' ? checkouts.length - 1 : checkouts.length;
    assert.equal(disabled.length, expectedDisabled, `${name}: checkout credential policy`);
  }
});

test('extension publish keeps write and OIDC permissions on the publish job only', () => {
  const text = read('extension-publish.yml');
  const jobsIndex = text.indexOf('\njobs:');
  assert.ok(jobsIndex > 0);
  const top = text.slice(0, jobsIndex);
  assert.match(top, /permissions:\s*\n\s+contents:\s*read/);
  assert.doesNotMatch(top, /contents:\s*write|id-token:\s*write/);
  const publishJob = text.slice(text.indexOf('\n  publish:'));
  assert.match(publishJob, /permissions:\s*\n\s+contents:\s*write\s*\n\s+id-token:\s*write/);
});

test('extension publish bundles the latest stable CLI release into platform packages', () => {
  const extensionPublish = read('extension-publish.yml');
  assert.match(extensionPublish, /git describe --tags --match 'v\[0-9\]\*' --abbrev=0/);
  assert.match(extensionPublish, /-X main\.version=\$\{CLI_VERSION\}/);
  assert.match(extensionPublish, /npm run package:all/);
  assert.match(extensionPublish, /gh release create "\$TAG" dist-vsix\/\*\.vsix/);
  const packageAll = fs.readFileSync(nodePath.join(repoRoot, 'editors', 'vscode', 'scripts', 'package-all.mjs'), 'utf8');
  assert.match(packageAll, /--target/);
  assert.match(packageAll, /bin', goTarget/);
  assert.match(packageAll, /icm-agent-memory\.vsix/);
});

test('workflows never put repository tokens in clone URLs', () => {
  for (const name of workflowFiles) {
    const text = read(name);
    assert.doesNotMatch(text, /x-access-token:[^@\s]+@github\.com/i, name);
    assert.doesNotMatch(text, /https:\/\/[^/\s]*\$\{?[A-Z_]*TOKEN\}?@github\.com/i, name);
  }
  const release = read('release.yml');
  assert.match(release, /http\.https:\/\/github\.com\/\.extraheader/);
});
