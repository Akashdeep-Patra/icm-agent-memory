import { defineConfig } from '@vscode/test-cli';

export default defineConfig({
  files: 'out/vscode-test/**/*.test.js',
  workspaceFolder: 'test/fixture/workspace',
  extensionDevelopmentPath: '.',
  launchArgs: ['--disable-extensions'],
  mocha: {
    ui: 'tdd',
    timeout: 30000,
  },
});
