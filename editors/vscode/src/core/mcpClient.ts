import { spawn, type ChildProcessWithoutNullStreams } from 'node:child_process';
import { EXTENSION_VERSION } from '../shared/version';

export const MCP_PROTOCOL_VERSION = '2025-06-18';
/** Must match package.json "version"; a test checks this. */
export const MCP_CLIENT_VERSION = EXTENSION_VERSION;
/** Maximum buffered server output without a newline before the line is dropped. */
export const MCP_MAX_BUFFER_CHARS = 4 * 1024 * 1024;

export interface McpClientOptions {
  command: string;
  args?: string[];
  cwd?: string;
  env?: NodeJS.ProcessEnv;
  timeoutMs?: number;
}

export interface McpToolInfo {
  name: string;
  description?: string;
  inputSchema?: unknown;
}

export interface McpInitializeResult {
  protocolVersion: string;
  serverName?: string;
  serverVersion?: string;
  workspaceRoot?: string;
  tools: McpToolInfo[];
}

export interface McpProbe {
  ok: boolean;
  protocolVersion?: string;
  serverName?: string;
  serverVersion?: string;
  workspaceRoot?: string;
  tools: McpToolInfo[];
  latencyMs: number;
  recallOk?: boolean;
  recallChars?: number;
  recallError?: string;
  error?: string;
}

export interface McpToolCallResult {
  ok: boolean;
  isError: boolean;
  text: string;
  latencyMs: number;
  error?: string;
}

interface JsonRpcResponse {
  jsonrpc?: string;
  id?: number | string | null;
  result?: unknown;
  error?: { code?: number; message?: string };
}

interface Pending {
  resolve: (value: unknown) => void;
  reject: (err: Error) => void;
  timer: ReturnType<typeof setTimeout>;
}

/**
 * Small stdio MCP client for newline-delimited JSON-RPC 2.0.
 * It runs one executable with an argument array. It never uses a shell.
 */
export class McpClient {
  private child: ChildProcessWithoutNullStreams | undefined;
  private buffer = '';
  private nextId = 1;
  private readonly pending = new Map<number, Pending>();
  private closed = false;
  private stderr = '';
  private readonly timeoutMs: number;

  constructor(private readonly options: McpClientOptions) {
    this.timeoutMs = options.timeoutMs ?? 6000;
  }

  async connect(): Promise<McpInitializeResult> {
    await this.start();
    const init = await this.request('initialize', {
      protocolVersion: MCP_PROTOCOL_VERSION,
      capabilities: {},
      clientInfo: { name: 'icm-vscode', version: MCP_CLIENT_VERSION },
    });
    const result = (init ?? {}) as {
      protocolVersion?: string;
      serverInfo?: { name?: string; version?: string; workspaceRoot?: string };
      workspaceRoot?: string;
    };
    this.notify('notifications/initialized', {});
    const listed = await this.request('tools/list', {});
    const toolsRaw = (listed as { tools?: unknown } | undefined)?.tools;
    const tools: McpToolInfo[] = Array.isArray(toolsRaw)
      ? toolsRaw
          .filter((t): t is Record<string, unknown> => Boolean(t) && typeof t === 'object')
          .map((t) => ({
            name: String(t.name ?? ''),
            description: typeof t.description === 'string' ? t.description : undefined,
            inputSchema: t.inputSchema,
          }))
          .filter((t) => t.name !== '')
      : [];
    return {
      protocolVersion: result.protocolVersion ?? MCP_PROTOCOL_VERSION,
      serverName: result.serverInfo?.name,
      serverVersion: result.serverInfo?.version,
      workspaceRoot: result.workspaceRoot ?? result.serverInfo?.workspaceRoot,
      tools,
    };
  }

  private start(): Promise<void> {
    return new Promise<void>((resolve, reject) => {
      let settled = false;
      const fail = (err: Error) => {
        if (settled) return;
        settled = true;
        reject(err);
      };
      try {
        this.child = spawn(this.options.command, this.options.args ?? ['mcp'], {
          cwd: this.options.cwd,
          env: this.options.env ?? process.env,
          shell: false,
          windowsHide: true,
          stdio: ['pipe', 'pipe', 'pipe'],
        });
      } catch (err) {
        fail(err instanceof Error ? err : new Error(String(err)));
        return;
      }
      const child = this.child;
      child.once('error', (err) => {
        this.failAll(err instanceof Error ? err : new Error(String(err)));
        fail(err instanceof Error ? err : new Error(String(err)));
      });
      child.once('spawn', () => {
        if (settled) return;
        settled = true;
        resolve();
      });
      child.once('exit', (code, signal) => {
        const detail = this.stderr.trim().split(/\r?\n/).filter(Boolean).slice(-1)[0];
        const reason = detail
          ? `MCP server exited (${signal ?? code ?? 'unknown'}): ${detail}`
          : `MCP server exited (${signal ?? code ?? 'unknown'})`;
        this.failAll(new Error(reason));
      });
      child.stdout.setEncoding('utf8');
      child.stdout.on('data', (chunk: string) => this.onData(chunk));
      child.stderr.setEncoding('utf8');
      child.stderr.on('data', (chunk: string) => {
        this.stderr += chunk;
        if (this.stderr.length > 8000) this.stderr = this.stderr.slice(-8000);
      });
      child.stdin.on('error', () => {
        // ignore EPIPE when the server exits early
      });
    });
  }

  private onData(chunk: string): void {
    this.buffer += chunk;
    let index = this.buffer.indexOf('\n');
    while (index >= 0) {
      const line = this.buffer.slice(0, index).trim();
      this.buffer = this.buffer.slice(index + 1);
      if (line) this.onLine(line);
      index = this.buffer.indexOf('\n');
    }
    if (this.buffer.length > MCP_MAX_BUFFER_CHARS) {
      // A server that never sends a newline must not grow our memory without bound.
      this.buffer = '';
      this.failAll(new Error(`MCP server output exceeded ${MCP_MAX_BUFFER_CHARS} characters without a complete message`));
    }
  }

  private onLine(line: string): void {
    let msg: JsonRpcResponse;
    try {
      msg = JSON.parse(line) as JsonRpcResponse;
    } catch {
      return;
    }
    if (typeof msg.id !== 'number') return;
    const pending = this.pending.get(msg.id);
    if (!pending) return;
    this.pending.delete(msg.id);
    clearTimeout(pending.timer);
    if (msg.error) {
      pending.reject(new Error(msg.error.message ?? `JSON-RPC error ${msg.error.code ?? ''}`.trim()));
    } else {
      pending.resolve(msg.result);
    }
  }

  private write(payload: Record<string, unknown>): void {
    if (!this.child || !this.child.stdin.writable) throw new Error('MCP server is not running');
    this.child.stdin.write(`${JSON.stringify(payload)}\n`);
  }

  private notify(method: string, params: Record<string, unknown>): void {
    try {
      this.write({ jsonrpc: '2.0', method, params });
    } catch {
      // notifications are best effort
    }
  }

  request(method: string, params: Record<string, unknown>): Promise<unknown> {
    if (this.closed) return Promise.reject(new Error('MCP client is closed'));
    const id = this.nextId++;
    return new Promise<unknown>((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new Error(`MCP request timed out after ${this.timeoutMs} ms: ${method}`));
      }, this.timeoutMs);
      timer.unref?.();
      this.pending.set(id, { resolve, reject, timer });
      try {
        this.write({ jsonrpc: '2.0', id, method, params });
      } catch (err) {
        clearTimeout(timer);
        this.pending.delete(id);
        reject(err instanceof Error ? err : new Error(String(err)));
      }
    });
  }

  async callTool(name: string, args: Record<string, unknown> = {}): Promise<McpToolCallResult> {
    const started = Date.now();
    try {
      const raw = await this.request('tools/call', { name, arguments: args });
      const result = (raw ?? {}) as {
        isError?: boolean;
        content?: { type?: string; text?: string }[];
      };
      const text = (result.content ?? [])
        .map((c) => (typeof c.text === 'string' ? c.text : ''))
        .filter(Boolean)
        .join('\n');
      return {
        ok: result.isError !== true,
        isError: result.isError === true,
        text,
        latencyMs: Date.now() - started,
      };
    } catch (err) {
      return {
        ok: false,
        isError: true,
        text: '',
        latencyMs: Date.now() - started,
        error: err instanceof Error ? err.message : String(err),
      };
    }
  }

  close(): void {
    if (this.closed) return;
    this.closed = true;
    this.failAll(new Error('MCP client closed'));
    const child = this.child;
    if (!child) return;
    try {
      child.stdin.end();
    } catch {
      // ignore
    }
    try {
      child.kill();
    } catch {
      // ignore
    }
  }

  private failAll(err: Error): void {
    for (const [id, pending] of this.pending) {
      clearTimeout(pending.timer);
      pending.reject(err);
      this.pending.delete(id);
    }
  }
}

function errorText(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/** Start the MCP server, run initialize and tools/list, and call recall_lessons. */
export async function probeMcpServer(options: McpClientOptions & { includeRecall?: boolean }): Promise<McpProbe> {
  const started = Date.now();
  const client = new McpClient(options);
  const base: McpProbe = { ok: false, tools: [], latencyMs: 0 };
  try {
    let init: McpInitializeResult;
    try {
      init = await client.connect();
    } catch (err) {
      base.error = errorText(err);
      base.latencyMs = Date.now() - started;
      return base;
    }
    const probe: McpProbe = {
      ok: true,
      protocolVersion: init.protocolVersion,
      serverName: init.serverName,
      serverVersion: init.serverVersion,
      workspaceRoot: init.workspaceRoot,
      tools: init.tools,
      latencyMs: Date.now() - started,
    };
    if (options.includeRecall !== false) {
      const recall = await client.callTool('recall_lessons', {});
      if (recall.ok) {
        probe.recallOk = true;
        probe.recallChars = recall.text.length;
      } else {
        probe.recallOk = false;
        probe.recallError = recall.error ?? recall.text ?? 'recall_lessons failed';
      }
    }
    return probe;
  } finally {
    client.close();
  }
}

/** Run one MCP tool call in a fresh server process. */
export async function callMcpTool(
  options: McpClientOptions & { name: string; arguments?: Record<string, unknown> },
): Promise<McpToolCallResult> {
  const started = Date.now();
  const client = new McpClient(options);
  try {
    await client.connect();
    return await client.callTool(options.name, options.arguments ?? {});
  } catch (err) {
    return {
      ok: false,
      isError: true,
      text: '',
      latencyMs: Date.now() - started,
      error: errorText(err),
    };
  } finally {
    client.close();
  }
}
