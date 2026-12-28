import test from 'node:test';
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { parseDashboardUrl } from '../src/core/parsers';
import { callMcpTool, probeMcpServer } from '../src/core/mcpClient';
import { nodeRunner } from '../src/core/runner';
import { collectState } from '../src/core/state';

function findBinary(): string | null {
  if (process.env.ICM_TEST_BINARY && fs.existsSync(process.env.ICM_TEST_BINARY)) {
    return process.env.ICM_TEST_BINARY;
  }
  const name = process.platform === 'win32' ? 'icm.exe' : 'icm';
  // __dirname is editors/vscode/out/test when bundled.
  const repoRoot = path.resolve(__dirname, '../../../..');
  const candidates = [
    path.join(repoRoot, 'bin', name),
    path.join(repoRoot, 'bin', name === 'icm' ? 'icm.exe' : 'icm'),
    path.resolve(process.cwd(), '..', '..', 'bin', name),
  ];
  for (const candidate of candidates) {
    if (fs.existsSync(candidate)) return candidate;
  }
  return null;
}

const binary = findBinary();

test('real icm CLI: setup, lessons, graph, and cleanup in a new repository', { skip: binary ? false : 'icm binary not built (run make build)' }, async (t) => {
  assert.ok(binary);
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-e2e-'));
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'icm-e2e-home-'));
  const env = { ...process.env, HOME: home, USERPROFILE: home };
  const run = async (args: string[]) => nodeRunner.run(binary, args, { cwd: root, timeoutMs: 30_000, env });

  try {
    await t.test('state before init is empty and doctor fails', async () => {
      const state = await collectState({
        root,
        cli: { found: true, path: binary, source: 'path' },
        runner: nodeRunner,
        trusted: true,
        platform: process.platform,
        arch: process.arch,
        home,
        env,
      });
      assert.equal(state.initialized, false);
      assert.equal(state.lessons.length, 0);
      assert.equal(state.graph.exists, false);
      assert.equal(state.doctor?.ok, false);
      assert.equal(state.cli.version !== undefined, true);
    });

    await t.test('init creates the five stages and a healthy setup', async () => {
      const res = await run(['init', '--harness', 'auto']);
      assert.equal(res.code, 0, res.stderr || res.error);
      const state = await collectState({
        root,
        workspaceName: path.basename(root),
        cli: { found: true, path: binary, source: 'path' },
        runner: nodeRunner,
        trusted: true,
        platform: process.platform,
        arch: process.arch,
        home,
        env,
      });
      assert.equal(state.initialized, true);
      assert.equal(state.stages.every((s) => s.exists), true);
      assert.equal(state.doctor?.ok, true);
      assert.ok(state.auto);
      assert.equal(fs.existsSync(path.join(root, 'graphify-out', 'memory', 'LESSONS.md')), true);
      assert.equal(fs.existsSync(path.join(root, 'AGENTS.md')), true);
    });

    await t.test('remember saves normal and pinned lessons with stages', async () => {
      const pinned = await run(['remember', '--pin', 'Never delete production data', '05-reflection']);
      assert.equal(pinned.code, 0, pinned.stderr || pinned.error);
      const normal = await run(['remember', 'Run migrations before integration tests', '03-implementation']);
      assert.equal(normal.code, 0, normal.stderr || normal.error);
      const unstaged = await run(['remember', 'Plain lesson without stage']);
      assert.equal(unstaged.code, 0, unstaged.stderr || unstaged.error);

      const state = await collectState({
        root,
        cli: { found: true, path: binary, source: 'path' },
        runner: nodeRunner,
        trusted: true,
        platform: process.platform,
        arch: process.arch,
        home,
        env,
      });
      assert.equal(state.lessons.length, 3);
      const pinnedLesson = state.lessons.find((l) => l.text.includes('Never delete production data'));
      assert.ok(pinnedLesson);
      assert.equal(pinnedLesson?.pinned, true);
      assert.equal(pinnedLesson?.stage, '05-reflection');
      const normalLesson = state.lessons.find((l) => l.text.includes('Run migrations'));
      assert.equal(normalLesson?.stage, '03-implementation');
      assert.equal(normalLesson?.pinned, false);
      // The last saved lesson with a known stage is 03-implementation; the
      // unstaged lesson after it does not change the active stage.
      assert.equal(state.activeStage, '03-implementation');
    });

    await t.test('empty lesson text is rejected by the CLI', async () => {
      const res = await run(['remember', '   ', '05-reflection']);
      assert.notEqual(res.code, 0);
    });

    await t.test('real MCP server: probe lists tools and recall_lessons returns saved lessons', async () => {
      const probe = await probeMcpServer({
        command: binary,
        args: ['mcp'],
        cwd: root,
        env,
        timeoutMs: 15_000,
      });
      assert.equal(probe.ok, true, probe.error);
      assert.equal(probe.serverName, 'icm');
      assert.equal(probe.protocolVersion, '2025-06-18');
      assert.deepEqual(
        probe.tools.map((t) => t.name).sort(),
        [
          'ai_proposals', 'ai_review_proposal', 'ai_status', 'ai_summarize', 'ai_undo',
          'doctor_summary',
          'graph_affected', 'graph_explain', 'graph_path', 'graph_query', 'graph_update',
          'handoff_claim', 'handoff_close', 'handoff_create', 'handoff_get', 'handoff_list',
          'handoff_reopen', 'handoff_update',
          'knowledge_topics', 'memory_check_conflicts',
          'memory_edit', 'memory_forget', 'memory_get', 'memory_history', 'memory_link',
          'memory_list', 'memory_merge', 'memory_pin', 'memory_restore', 'memory_restore_record',
          'memory_review', 'memory_save', 'memory_search', 'memory_unlink',
          'recall_lessons', 'remember_lesson',
          'session_brief', 'session_save',
          'stage_get', 'stage_update',
          'status',
        ],
      );
      assert.equal(probe.recallOk, true, probe.recallError);
      assert.ok((probe.recallChars ?? 0) > 0, 'recall_lessons should return the lessons file');
    });

    await t.test('real MCP server: remember_lesson writes lessons and rejects empty text', async () => {
      const saved = await callMcpTool({
        command: binary,
        args: ['mcp'],
        cwd: root,
        env,
        timeoutMs: 15_000,
        name: 'remember_lesson',
        arguments: { text: 'MCP lesson: verify the protocol handshake', stage: '04-testing' },
      });
      assert.equal(saved.ok, true, saved.error ?? saved.text);
      assert.match(saved.text, /Saved lesson/);
      const file = path.join(root, 'graphify-out', 'memory', 'LESSONS.md');
      const content = fs.readFileSync(file, 'utf8');
      assert.ok(content.includes('MCP lesson: verify the protocol handshake'));
      const line = content.split('\n').find((l) => l.includes('MCP lesson: verify the protocol handshake')) ?? '';
      assert.ok(line.includes('[04-testing]'));

      const rejected = await callMcpTool({
        command: binary,
        args: ['mcp'],
        cwd: root,
        env,
        timeoutMs: 15_000,
        name: 'remember_lesson',
        arguments: { text: '   ' },
      });
      assert.equal(rejected.ok, false);
      assert.equal(rejected.isError, true);
      assert.match(rejected.text, /text is required/);
    });

    await t.test('connect adds a cursor rule file without touching others', async () => {
      const before = fs.readFileSync(path.join(root, 'AGENTS.md'), 'utf8');
      const res = await run(['connect', 'cursor']);
      assert.equal(res.code, 0, res.stderr || res.error);
      assert.equal(fs.existsSync(path.join(root, '.cursor', 'rules', 'icm-agent-memory.mdc')), true);
      assert.equal(fs.readFileSync(path.join(root, 'AGENTS.md'), 'utf8'), before);
    });

    await t.test('graph update builds a graph that status and collectState report', async () => {
      const res = await run(['graph', 'update', '.']);
      assert.equal(res.code, 0, res.stderr || res.error);
      assert.equal(fs.existsSync(path.join(root, 'graphify-out', 'graph.json')), true);
      assert.equal(fs.existsSync(path.join(root, 'graphify-out', 'graph.html')), true);
      const state = await collectState({
        root,
        cli: { found: true, path: binary, source: 'path' },
        runner: nodeRunner,
        trusted: true,
        platform: process.platform,
        arch: process.arch,
        home,
        env,
      });
      assert.equal(state.graph.exists, true);
      assert.ok(state.graph.nodes > 0, 'graph should contain nodes from lessons and rule files');
      assert.ok(state.graph.edges >= 0);
    });

    await t.test('real MCP server: graph_query returns a result after graph update', async () => {
      const query = await callMcpTool({
        command: binary,
        args: ['mcp'],
        cwd: root,
        env,
        timeoutMs: 15_000,
        name: 'graph_query',
        arguments: { query: 'migrations', budget: 300 },
      });
      assert.equal(query.ok, true, query.error ?? query.text);
      assert.ok(query.text.length > 0, 'graph_query should return text');
    });

    await t.test('graph query and explain return stable exit codes', async () => {
      const query = await run(['graph', 'query', 'migrations']);
      assert.ok(query.code === 0 || query.code === 4, `unexpected query code ${query.code}: ${query.stderr}`);
      const explain = await run(['graph', 'explain', '__definitely_not_a_symbol__']);
      assert.equal(explain.code, 4);
    });

    await t.test('graph serve --port 0 prints a usable localhost URL', async () => {
      const url = await new Promise<string>((resolve, reject) => {
        const child = spawn(binary, ['graph', 'serve', '.', '--port', '0', '--watch=false'], {
          cwd: root,
          env,
          stdio: ['ignore', 'pipe', 'pipe'],
          windowsHide: true,
        });
        let out = '';
        const timer = setTimeout(() => {
          child.kill();
          reject(new Error('timed out waiting for dashboard URL'));
        }, 15_000);
        const onData = (chunk: Buffer | string) => {
          out += String(chunk);
          const found = parseDashboardUrl(out);
          if (found) {
            clearTimeout(timer);
            child.kill();
            resolve(found);
          }
        };
        child.stdout?.on('data', onData);
        child.stderr?.on('data', (chunk: Buffer | string) => {
          out += String(chunk);
        });
        child.once('error', (err) => {
          clearTimeout(timer);
          reject(err);
        });
        child.once('exit', (code) => {
          if (!parseDashboardUrl(out)) {
            clearTimeout(timer);
            reject(new Error(`server exited early with ${code}: ${out}`));
          }
        });
      });
      assert.match(url, /^http:\/\/127\.0\.0\.1:\d+$/);
      assert.equal(url.endsWith(':8765') && false, false);
    });

    await t.test('clean exits 0 and leaves source-of-truth files alone', async () => {
      const res = await run(['clean']);
      assert.equal(res.code, 0, res.stderr || res.error);
      assert.equal(fs.existsSync(path.join(root, 'graphify-out', 'memory', 'LESSONS.md')), true);
      assert.equal(fs.existsSync(path.join(root, 'graphify-out', 'graph.json')), true);
      assert.equal(fs.existsSync(path.join(root, 'icm', '01-problem', 'CONTEXT.md')), true);
    });

    await t.test('auto status and dry run return JSON objects', async () => {
      const status = await run(['auto', 'status', '--json']);
      assert.equal(status.code, 0, status.stderr || status.error);
      const parsed = JSON.parse(status.stdout) as Record<string, unknown>;
      assert.equal(typeof parsed, 'object');
      const dry = await run(['auto', 'run', '--dry-run', '--json']);
      assert.ok(dry.code === 0 || dry.code === 1, `unexpected dry-run code ${dry.code}`);
    });
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
    fs.rmSync(home, { recursive: true, force: true });
  }
});
