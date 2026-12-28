import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { defineConfig } from '@vscode/test-cli';

// @vscode/test-electron 2.5.2 expects "Electron" inside the macOS app bundle,
// but VS Code 1.151 ships "Code". Use an installed VS Code when one is
// present (or VSCODE_EXECUTABLE), and fall back to the download in CI.
function localExecutable() {
  const fromEnv = process.env.VSCODE_EXECUTABLE;
  if (fromEnv && fs.existsSync(fromEnv)) return fromEnv;
  const candidates = [];
  if (process.platform === 'darwin') {
    candidates.push(
      path.join(os.homedir(), 'Applications/Visual Studio Code.app/Contents/MacOS/Code'),
      '/Applications/Visual Studio Code.app/Contents/MacOS/Code',
    );
  } else if (process.platform === 'linux') {
    candidates.push('/usr/share/code/code', '/usr/bin/code');
  } else if (process.platform === 'win32') {
    candidates.push(
      path.join(os.homedir(), 'AppData', 'Local', 'Programs', 'Microsoft VS Code', 'Code.exe'),
      path.join(process.env.ProgramFiles ?? 'C:\\Program Files', 'Microsoft VS Code', 'Code.exe'),
    );
  }
  return candidates.find((candidate) => fs.existsSync(candidate));
}

const local = localExecutable();
// Keep the IPC socket path short on macOS and Linux.
const testProfile = path.join(os.tmpdir(), `icm-vscode-test-${process.pid}`);
// Do not show the full setup prompt in extension host tests.
fs.mkdirSync(path.join(testProfile, 'User'), { recursive: true });
fs.writeFileSync(
  path.join(testProfile, 'User', 'settings.json'),
  JSON.stringify({ 'icm.promptFullSetup': false }, null, 2),
);

export default defineConfig({
  files: 'out/vscode-test/**/*.test.js',
  workspaceFolder: 'test/fixture/workspace',
  extensionDevelopmentPath: '.',
  launchArgs: [
    '--disable-extensions',
    '--use-mock-keychain',
    '--password-store=basic',
    '--use-inmemory-secretstorage',
    `--user-data-dir=${testProfile}`,
    `--extensions-dir=${testProfile}-extensions`,
  ],
  ...(local ? { useInstallation: { fromPath: local } } : {}),
  mocha: {
    ui: 'tdd',
    timeout: 30000,
  },
});
