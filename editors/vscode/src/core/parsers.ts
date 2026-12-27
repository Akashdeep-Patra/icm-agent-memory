import type { DoctorCheck, DoctorResult, Lesson } from '../shared/protocol';

const LESSON_RE = /^- \[([0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2})\](?: \[([^\]]+)\])? (.*)$/;
const PIN_RE = /^\s*\[pinned\]\s*/i;

/** Parse one lesson line from graphify-out/memory/LESSONS.md. Returns null for non-lesson lines. */
export function parseLessonLine(rawLine: string, lineNumber: number): Lesson | null {
  const line = rawLine.replace(/\r$/, '');
  const match = LESSON_RE.exec(line);
  if (!match) return null;
  const timestamp = match[1] ?? '';
  let stage = match[2] ?? '';
  let text = match[3] ?? '';
  let pinned = false;
  // A pinned lesson without a stage is written as "- [time] [pinned] text".
  if (stage.toLowerCase() === 'pinned') {
    pinned = true;
    stage = '';
  }
  if (PIN_RE.test(text)) {
    pinned = true;
    text = text.replace(PIN_RE, '');
  } else if (/\[pinned\]/i.test(text)) {
    pinned = true;
  }
  return { line: lineNumber, timestamp, stage, pinned, text };
}

export function parseLessons(markdown: string): Lesson[] {
  const lessons: Lesson[] = [];
  const lines = markdown.split('\n');
  for (let i = 0; i < lines.length; i++) {
    const lesson = parseLessonLine(lines[i] ?? '', i + 1);
    if (lesson) lessons.push(lesson);
  }
  return lessons;
}

/** Parse output of `icm doctor`. */
export function parseDoctor(output: string): DoctorResult {
  const checks: DoctorCheck[] = [];
  for (const raw of output.split(/\r?\n/)) {
    const line = raw.trimEnd();
    const match = /^(ok|FAIL|info)\s+-\s+(.*)$/.exec(line);
    if (!match) continue;
    const tag = match[1];
    const label = (match[2] ?? '').trim();
    const status: DoctorCheck['status'] = tag === 'ok' ? 'ok' : tag === 'FAIL' ? 'fail' : 'info';
    checks.push({ status, label });
  }
  const failed = checks.some((c) => c.status === 'fail');
  return { ok: !failed && /doctor: all checks passed/.test(output), checks, raw: output };
}

export interface ParsedStatus {
  project?: string;
  harness?: string;
  version?: string;
  graphBuilt: boolean;
  nodes: number;
  edges: number;
  lessonsCount?: number;
}

/** Parse output of `icm status`. */
export function parseStatus(output: string): ParsedStatus {
  const result: ParsedStatus = { graphBuilt: false, nodes: 0, edges: 0 };
  for (const raw of output.split(/\r?\n/)) {
    const line = raw.trim();
    const project = /^project:\s*(.+)$/.exec(line);
    if (project) {
      result.project = (project[1] ?? '').trim();
      continue;
    }
    const harness = /^harness:\s*(.+)$/.exec(line);
    if (harness) {
      result.harness = (harness[1] ?? '').trim();
      continue;
    }
    const version = /^icm:\s*(.+)$/.exec(line);
    if (version) {
      result.version = (version[1] ?? '').trim();
      continue;
    }
    const graph = /^graph:\s*built-in\s*\((.+)\)$/.exec(line);
    if (graph) {
      const body = graph[1] ?? '';
      const counts = /(\d+)\s+nodes,\s*(\d+)\s+edges/.exec(body);
      if (counts) {
        result.graphBuilt = true;
        result.nodes = Number(counts[1]);
        result.edges = Number(counts[2]);
      } else {
        result.graphBuilt = false;
      }
      continue;
    }
    const lessons = /^lessons file:\s*(.+?)\s*\((\d+)\s+lessons?\)$/.exec(line);
    if (lessons) {
      result.lessonsCount = Number(lessons[2]);
    }
  }
  return result;
}

/** Parse `icm detect` output: the first non-empty line. */
export function parseDetect(output: string): string | null {
  for (const raw of output.split(/\r?\n/)) {
    const line = raw.trim();
    if (line) return line;
  }
  return null;
}

/** Parse `icm version` output: "icm 1.2.3". */
export function parseVersion(output: string): string | null {
  for (const raw of output.split(/\r?\n/)) {
    const match = /^icm\s+(\S+)/.exec(raw.trim());
    if (match) return match[1] ?? null;
  }
  return null;
}

/** Parse the URL printed by `icm graph serve`: "Graph dashboard: http://127.0.0.1:PORT". */
export function parseDashboardUrl(output: string): string | null {
  const match = /Graph dashboard:\s*(https?:\/\/\S+)/.exec(output);
  return match ? (match[1] ?? null) : null;
}

export function safeJsonParse<T>(text: string): T | null {
  try {
    return JSON.parse(text) as T;
  } catch {
    return null;
  }
}

/** Human-readable age label for a timestamp. */
export function formatAge(updatedAt: string | undefined, now: Date = new Date()): string {
  if (!updatedAt) return 'not built';
  const time = Date.parse(updatedAt);
  if (Number.isNaN(time)) return 'unknown age';
  const diffMs = Math.max(0, now.getTime() - time);
  const minutes = Math.floor(diffMs / 60_000);
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes}m old`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h old`;
  const days = Math.floor(hours / 24);
  return `${days}d old`;
}

/** Short summary of a failed CLI run: prefer FAIL/error lines over noise. */
export function summarizeCliFailure(raw: string): string {
  const lines = raw.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);
  const match = lines.find((line) => /^FAIL\b/i.test(line) || /^error:/i.test(line));
  return match ?? lines[0] ?? '';
}
