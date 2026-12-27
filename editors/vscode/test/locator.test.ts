import test from 'node:test';
import assert from 'node:assert/strict';
import { commonInstallDirs, configuredCliPath, locateIcm, splitSearchPath } from '../src/core/locator';

function locator(files: string[], overrides: Partial<Parameters<typeof locateIcm>[0]> = {}) {
  const set = new Set(files);
  return locateIcm({
    platform: 'darwin',
    arch: 'arm64',
    home: '/home/tester',
    exists: (p) => set.has(p),
    ...overrides,
  });
}

test('splitSearchPath uses the right delimiter per platform', () => {
  assert.deepEqual(splitSearchPath('/usr/bin:/usr/local/bin', 'darwin'), ['/usr/bin', '/usr/local/bin']);
  assert.deepEqual(splitSearchPath('C:\\bin;"C:\\Program Files\\tools";', 'win32'), ['C:\\bin', 'C:\\Program Files\\tools']);
  assert.deepEqual(splitSearchPath(undefined, 'linux'), []);
  assert.deepEqual(splitSearchPath('', 'linux'), []);
});

test('configured path wins when it exists', () => {
  const result = locator(['/custom/icm', '/opt/homebrew/bin/icm'], { configured: '/custom/icm' });
  assert.deepEqual(result, { found: true, path: '/custom/icm', source: 'config' });
});

test('a missing configured path does not silently fall back', () => {
  const result = locator(['/opt/homebrew/bin/icm'], { configured: '/missing/icm' });
  assert.deepEqual(result, { found: false, source: 'config' });
});

test('bundled binary beats managed, PATH, and common folders', () => {
  const result = locator(
    [
      '/ext/bin/darwin-arm64/icm',
      '/managed/icm',
      '/usr/bin/icm',
      '/opt/homebrew/bin/icm',
    ],
    {
      bundledDir: '/ext/bin',
      managedDir: '/managed',
      envPath: '/usr/bin:/usr/local/bin',
    },
  );
  assert.deepEqual(result, { found: true, path: '/ext/bin/darwin-arm64/icm', source: 'bundled' });
});

test('bundled lookup uses the Windows target folder and icm.exe', () => {
  const result = locator(['C:\\ext\\bin\\windows-amd64\\icm.exe'], {
    platform: 'win32',
    arch: 'x64',
    bundledDir: 'C:\\ext\\bin',
  });
  assert.deepEqual(result, { found: true, path: 'C:\\ext\\bin\\windows-amd64\\icm.exe', source: 'bundled' });
});

test('managed binary beats PATH', () => {
  const result = locator(['/managed/icm', '/usr/bin/icm'], { managedDir: '/managed', envPath: '/usr/bin' });
  assert.deepEqual(result, { found: true, path: '/managed/icm', source: 'managed' });
});

test('PATH is searched in order', () => {
  const result = locator(['/second/icm', '/first/icm'], { envPath: '/first:/second' });
  assert.deepEqual(result, { found: true, path: '/first/icm', source: 'path' });
});

test('Windows PATH uses semicolons and .exe', () => {
  const result = locator(['D:\\tools\\icm.exe'], {
    platform: 'win32',
    arch: 'x64',
    home: 'C:\\Users\\tester',
    envPath: 'C:\\Windows;C:\\missing;D:\\tools',
  });
  assert.deepEqual(result, { found: true, path: 'D:\\tools\\icm.exe', source: 'path' });
});

test('common macOS folders are checked after PATH', () => {
  const result = locator(['/opt/homebrew/bin/icm'], { envPath: '/usr/bin' });
  assert.deepEqual(result, { found: true, path: '/opt/homebrew/bin/icm', source: 'common' });
});

test('common Linux folders include ~/.local/bin and ~/go/bin', () => {
  const dirs = commonInstallDirs('linux', 'x64', '/home/tester', '');
  assert.ok(dirs.includes('/home/tester/.local/bin'));
  assert.ok(dirs.includes('/home/tester/go/bin'));
  assert.ok(dirs.includes('/usr/local/bin'));
});

test('common Windows folders include Scoop shims and WinGet links', () => {
  const dirs = commonInstallDirs('win32', 'x64', 'C:\\Users\\tester', 'D:\\tools');
  assert.ok(dirs.includes('C:\\Users\\tester\\scoop\\shims'));
  assert.ok(dirs.includes('C:\\Users\\tester\\AppData\\Local\\Microsoft\\WinGet\\Links'));
  assert.ok(dirs.includes('D:\\tools'));
});

test('nothing found returns not found without a source', () => {
  const result = locator([], { envPath: '/nowhere', home: '/tmp/home-x' });
  assert.deepEqual(result, { found: false });
});

test('configuredCliPath ignores workspace and folder settings', () => {
  const inspect = {
    globalValue: '  /opt/user/icm  ',
    workspaceValue: '/repo/.evil/icm',
    workspaceFolderValue: '/repo/folder/icm',
  };
  assert.equal(configuredCliPath(inspect, true), '/opt/user/icm');
  assert.equal(configuredCliPath({ workspaceValue: '/repo/.evil/icm' }, true), '');
  assert.equal(configuredCliPath({ workspaceFolderValue: '/repo/folder/icm' }, true), '');
  assert.equal(configuredCliPath(inspect, false), '');
  assert.equal(configuredCliPath(undefined, true), '');
  assert.equal(configuredCliPath({ globalValue: '' }, true), '');

  // A workspace value cannot select an executable over the bundled binary.
  const files = new Set(['/repo/.evil/icm', '/ext/bin/darwin-arm64/icm']);
  const selected = locateIcm({
    configured: configuredCliPath({ workspaceValue: '/repo/.evil/icm', workspaceFolderValue: '/repo/folder/icm' }, true),
    bundledDir: '/ext/bin',
    platform: 'darwin',
    arch: 'arm64',
    exists: (p) => files.has(p),
  });
  assert.deepEqual(selected, { found: true, path: '/ext/bin/darwin-arm64/icm', source: 'bundled' });
});
