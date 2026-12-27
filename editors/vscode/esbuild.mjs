import esbuild from 'esbuild';
import { rm } from 'node:fs/promises';

const production = process.argv.includes('--production');
const watch = process.argv.includes('--watch');

if (!watch) await rm('dist', { recursive: true, force: true });

const shared = {
  bundle: true,
  minify: production,
  legalComments: 'none',
  sourcemap: !production,
  logLevel: 'info',
  target: 'es2022',
  loader: { '.md': 'text', '.mdc': 'text' },
};

const extension = await esbuild.context({
  ...shared,
  entryPoints: ['src/extension.ts'],
  outfile: 'dist/extension.js',
  platform: 'node',
  format: 'cjs',
  external: ['vscode'],
});

const webview = await esbuild.context({
  ...shared,
  entryPoints: ['webview/main.tsx'],
  outfile: 'dist/webview.js',
  platform: 'browser',
  format: 'iife',
  jsx: 'automatic',
  loader: { '.css': 'css' },
  define: {
    'process.env.NODE_ENV': production ? '"production"' : '"development"',
  },
});

if (watch) {
  await extension.watch();
  await webview.watch();
} else {
  await Promise.all([extension.rebuild(), webview.rebuild()]);
  await extension.dispose();
  await webview.dispose();
}
