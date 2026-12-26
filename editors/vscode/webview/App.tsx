import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  HARNESSES,
  STAGES,
  type ExtensionMessage,
  type StageId,
  type ViewModel,
} from '../src/shared/protocol';
import { TOOL_GROUPS, TOOLS, type ToolDef, type ToolInput } from '../src/shared/tools';
import { post } from './api';

type TabId = 'stages' | 'lessons' | 'tools';

const TABS: { id: TabId; label: string }[] = [
  { id: 'stages', label: 'Stages' },
  { id: 'lessons', label: 'Lessons' },
  { id: 'tools', label: 'Tools' },
];

function Logo() {
  return (
    <svg className="logo" width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <circle cx="12" cy="5" r="2" stroke="currentColor" strokeWidth="1.6" />
      <circle cx="5" cy="12" r="2" stroke="currentColor" strokeWidth="1.6" />
      <circle cx="19" cy="12" r="2" stroke="currentColor" strokeWidth="1.6" />
      <circle cx="12" cy="19" r="2" stroke="currentColor" strokeWidth="1.6" />
      <path
        d="M10.6 6.6 6.4 10.4M13.4 6.6l4.2 3.8M6.4 13.6l4.2 3.8M17.6 13.6l-4.2 3.8M7 12h10M12 7v10"
        stroke="currentColor"
        strokeWidth="1.6"
        strokeLinecap="round"
      />
    </svg>
  );
}

function shortPath(value: string | null | undefined): string {
  if (!value) return '';
  const parts = value.split(/[\\/]/);
  if (parts.length <= 3) return value;
  return `…/${parts.slice(-2).join('/')}`;
}

function formatUpdated(iso: string | undefined): string {
  if (!iso) return 'not written yet';
  const time = Date.parse(iso);
  if (Number.isNaN(time)) return 'unknown';
  const minutes = Math.max(0, Math.floor((Date.now() - time) / 60_000));
  if (minutes < 1) return 'just now';
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  return `${Math.floor(hours / 24)}d ago`;
}

function ResultBanner({ state }: { state: ViewModel }) {
  const result = state.lastResult;
  if (!result) return null;
  const role = result.kind === 'error' ? 'alert' : 'status';
  return (
    <div className={`result result-${result.kind}`} role={role} aria-live={result.kind === 'error' ? 'assertive' : 'polite'}>
      <div className="result-text">{result.text}</div>
      {result.detail ? (
        <details className="result-detail">
          <summary>Details</summary>
          <pre>{result.detail}</pre>
        </details>
      ) : null}
    </div>
  );
}

function SetupPanel({ state }: { state: ViewModel }) {
  if (!state.trusted) {
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <h2 id="setup-title">Trust this workspace</h2>
        <p>ICM runs the <code>icm</code> command against repository files. Trust the workspace to enable setup.</p>
      </section>
    );
  }
  if (!state.cli.found) {
    const configuredMissing = state.cli.source === 'config';
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <h2 id="setup-title">{configuredMissing ? 'icm.path is not valid' : 'Install the icm CLI'}</h2>
        <p>
          {configuredMissing
            ? 'The icm.path setting points to a file that does not exist. Clear it or fix the path.'
            : 'The extension needs the icm CLI. It can download the release binary for this platform and verify its SHA-256 checksum.'}
        </p>
        <div className="actions">
          {!configuredMissing ? (
            <button type="button" className="primary" onClick={() => post({ type: 'installCli' })}>
              Install CLI
            </button>
          ) : null}
          <button type="button" className="secondary" onClick={() => post({ type: 'openSettings' })}>
            Open settings
          </button>
        </div>
        <p className="hint">
          Platform: {state.platform.os}/{state.platform.arch}. You can also install with Homebrew, Scoop, winget, or Go, then set{' '}
          <code>icm.path</code>.
        </p>
      </section>
    );
  }
  if (!state.root) {
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <h2 id="setup-title">Open a folder</h2>
        <p>Open a project folder to set up ICM memory, lessons, and the local graph.</p>
      </section>
    );
  }
  if (!state.initialized) {
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <h2 id="setup-title">Set up ICM in {state.workspaceName ?? 'this repository'}</h2>
        <p>One guided path: initialize the repository, connect an agent, and run the setup check.</p>
        <ul className="checklist">
          <li>Five stage folders under <code>icm/</code></li>
          <li>Rule files for your agents and <code>icm/auto.json</code></li>
          <li><code>graphify-out/memory/LESSONS.md</code> for plain-file lessons</li>
        </ul>
        <div className="actions">
          <button type="button" className="primary" onClick={() => post({ type: 'setupAll' })}>
            Set Up Repository
          </button>
          <button type="button" className="secondary" onClick={() => post({ type: 'runTool', tool: 'init', args: { harness: 'auto' } })}>
            Initialize only
          </button>
        </div>
        <p className="hint">Existing files are never overwritten.</p>
      </section>
    );
  }
  return null;
}

function StagesTab({ state }: { state: ViewModel }) {
  return (
    <div role="tabpanel" id="panel-stages" aria-labelledby="tab-stages" className="panel">
      <div className="panel-head">
        <h2>ICM stages</h2>
        <span className="meta">Active: {state.activeStage ?? 'none'}</span>
      </div>
      <ol className="stage-list">
        {state.stages.map((stage, index) => {
          const active = stage.id === state.activeStage;
          return (
            <li key={stage.id}>
              <button
                type="button"
                className={`stage ${active ? 'stage-active' : ''} ${stage.exists ? '' : 'stage-missing'}`}
                onClick={() => post({ type: 'openStage', stage: stage.id as StageId })}
                aria-current={active ? 'step' : undefined}
                title={stage.exists ? `Open ${stage.file}` : `${stage.file} is missing. Setup creates it.`}
              >
                <span className="stage-index" aria-hidden="true">
                  {index + 1}
                </span>
                <span className="stage-body">
                  <span className="stage-title">
                    {stage.title}
                    {active ? <span className="pill pill-accent">active</span> : null}
                    {!stage.exists ? <span className="pill pill-muted">missing</span> : null}
                  </span>
                  <span className="stage-hint">{stage.hint}</span>
                  <span className="stage-file">{stage.file}</span>
                </span>
              </button>
            </li>
          );
        })}
      </ol>
      <section className="section" aria-labelledby="graph-title">
        <h3 id="graph-title">Local graph</h3>
        <div className="graph-stats">
          <div>
            <span className="stat-value">{state.graph.exists ? state.graph.nodes : '—'}</span>
            <span className="stat-label">nodes</span>
          </div>
          <div>
            <span className="stat-value">{state.graph.exists ? state.graph.edges : '—'}</span>
            <span className="stat-label">edges</span>
          </div>
          <div>
            <span className="stat-value">{state.graph.exists ? formatUpdated(state.graph.updatedAt) : 'not built'}</span>
            <span className="stat-label">updated</span>
          </div>
        </div>
        <div className="actions">
          <button type="button" className="primary" onClick={() => post({ type: 'openGraph' })}>
            Open graph
          </button>
          <button type="button" className="secondary" onClick={() => post({ type: 'openGraphLive' })}>
            Live view
          </button>
          <button type="button" className="secondary" onClick={() => post({ type: 'updateGraph' })}>
            {state.graph.exists ? 'Rebuild graph' : 'Build graph'}
          </button>
        </div>
      </section>
      <section className="section" aria-labelledby="session-title">
        <h3 id="session-title">Session brief</h3>
        <p className="hint">Show the harness, rule file, recent lessons, and stages that agents load at session start.</p>
        <button type="button" className="secondary" onClick={() => post({ type: 'runTool', tool: 'session' })}>
          Run icm session
        </button>
      </section>
    </div>
  );
}

function LessonsTab({ state }: { state: ViewModel }) {
  const [query, setQuery] = useState('');
  const [stageFilter, setStageFilter] = useState('all');
  const [text, setText] = useState('');
  const [stage, setStage] = useState<string>(state.activeStage ?? '05-reflection');
  const [pin, setPin] = useState(false);
  const lastResultRef = useRef<ViewModel['lastResult']>(null);

  useEffect(() => {
    const result = state.lastResult;
    if (result && result !== lastResultRef.current && result.kind === 'success' && result.text.startsWith('Saved')) {
      setText('');
    }
    lastResultRef.current = result;
  }, [state.lastResult]);

  const lessons = useMemo(() => {
    const q = query.trim().toLowerCase();
    return state.lessons
      .slice()
      .reverse()
      .filter((lesson) => {
        if (stageFilter !== 'all' && lesson.stage !== stageFilter) return false;
        if (!q) return true;
        return lesson.text.toLowerCase().includes(q) || lesson.stage.toLowerCase().includes(q);
      });
  }, [state.lessons, query, stageFilter]);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (!text.trim()) return;
    post({ type: 'remember', text, stage, pin });
  };

  const stagesPresent = useMemo(() => {
    const set = new Set(state.lessons.map((l) => l.stage).filter(Boolean));
    return Array.from(set).sort();
  }, [state.lessons]);

  return (
    <div role="tabpanel" id="panel-lessons" aria-labelledby="tab-lessons" className="panel">
      <form className="card lesson-form" onSubmit={submit} aria-labelledby="add-lesson-title">
        <h2 id="add-lesson-title">Save a lesson</h2>
        <label className="field">
          <span>Lesson text</span>
          <textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="Run migrations before integration tests"
            rows={2}
            maxLength={2000}
          />
        </label>
        <div className="form-row">
          <label className="field">
            <span>Stage</span>
            <select value={stage} onChange={(e) => setStage(e.target.value)}>
              {STAGES.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.id} · {s.title}
                </option>
              ))}
            </select>
          </label>
          <label className="checkbox">
            <input type="checkbox" checked={pin} onChange={(e) => setPin(e.target.checked)} />
            <span>Pin (keep during trimming)</span>
          </label>
        </div>
        <div className="actions">
          <button type="submit" className="primary" disabled={!state.cli.found || !state.initialized || !text.trim()}>
            Save lesson
          </button>
          <button type="button" className="secondary" onClick={() => post({ type: 'openLessons' })}>
            Open LESSONS.md
          </button>
        </div>
        {!state.initialized ? <p className="hint">Set up the repository first.</p> : null}
        <p className="hint">Lessons are plain Markdown in graphify-out/memory/LESSONS.md. Review them before you commit; they can include code snippets.</p>
      </form>

      <div className="filters">
        <label className="field grow">
          <span className="sr-only">Search lessons</span>
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search lessons"
            aria-label="Search lessons"
          />
        </label>
        <label className="field">
          <span className="sr-only">Filter by stage</span>
          <select value={stageFilter} onChange={(e) => setStageFilter(e.target.value)} aria-label="Filter by stage">
            <option value="all">All stages</option>
            {stagesPresent.map((id) => (
              <option key={id} value={id}>
                {id}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className="panel-head">
        <h2>Lessons</h2>
        <span className="meta">
          {lessons.length} of {state.lessons.length}
        </span>
      </div>

      {lessons.length === 0 ? (
        <div className="empty">
          {state.lessons.length === 0
            ? 'No lessons yet. Save one above, or select code in the editor and right-click "ICM: Remember Selection as Lesson".'
            : 'No lessons match your filter.'}
        </div>
      ) : (
        <ul className="lesson-list">
          {lessons.map((lesson) => (
            <li key={`${lesson.line}-${lesson.timestamp}`}>
              <button
                type="button"
                className="lesson"
                onClick={() => post({ type: 'openLessons', line: lesson.line })}
                title={`Open line ${lesson.line} in LESSONS.md`}
              >
                <span className="lesson-text">{lesson.text}</span>
                <span className="lesson-meta">
                  {lesson.stage ? <span className="pill">{lesson.stage}</span> : null}
                  {lesson.pinned ? <span className="pill pill-accent">pinned</span> : null}
                  <span className="lesson-time">{lesson.timestamp}</span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function ToolField({
  toolId,
  input,
  value,
  onChange,
}: {
  toolId: string;
  input: ToolInput;
  value: string;
  onChange: (value: string) => void;
}) {
  const id = `tool-${toolId}-${input.key}`;
  if (input.kind === 'text') {
    const isLong = toolId === 'remember' && input.key === 'text';
    return (
      <label className="field" htmlFor={id}>
        <span>
          {input.label}
          {input.required ? <span className="req" aria-hidden="true"> *</span> : null}
        </span>
        {isLong ? (
          <textarea id={id} value={value} onChange={(e) => onChange(e.target.value)} placeholder={input.placeholder} rows={2} />
        ) : (
          <input id={id} type="text" value={value} onChange={(e) => onChange(e.target.value)} placeholder={input.placeholder} />
        )}
      </label>
    );
  }
  const options = input.options ?? [];
  return (
    <label className="field" htmlFor={id}>
      <span>{input.label}</span>
      <select id={id} value={value} onChange={(e) => onChange(e.target.value)}>
        {options.map((option) => (
          <option key={option} value={option}>
            {option}
          </option>
        ))}
      </select>
    </label>
  );
}

function ToolCard({
  tool,
  open,
  onToggle,
  enabled,
}: {
  tool: ToolDef;
  open: boolean;
  onToggle: () => void;
  enabled: boolean;
}) {
  const [values, setValues] = useState<Record<string, string>>(() => {
    const init: Record<string, string> = {};
    for (const input of tool.inputs) init[input.key] = input.defaultValue ?? input.options?.[0] ?? '';
    return init;
  });

  const run = (event: React.FormEvent) => {
    event.preventDefault();
    post({ type: 'runTool', tool: tool.id, args: values });
  };

  if (tool.inputs.length === 0) {
    return (
      <li className="tool-row">
        <div className="tool-head">
          <div>
            <span className="tool-title">{tool.title}</span>
            <span className="tool-desc">{tool.description}</span>
          </div>
          <button type="button" className="secondary small" disabled={!enabled} onClick={() => post({ type: 'runTool', tool: tool.id, args: {} })}>
            Run
          </button>
        </div>
      </li>
    );
  }

  return (
    <li className="tool-row">
      <div className="tool-head">
        <button type="button" className="tool-toggle" aria-expanded={open} onClick={onToggle}>
          <span className="chev" aria-hidden="true">
            {open ? '▾' : '▸'}
          </span>
          <span>
            <span className="tool-title">{tool.title}</span>
            <span className="tool-desc">{tool.description}</span>
          </span>
        </button>
      </div>
      {open ? (
        <form className="tool-form" onSubmit={run}>
          {tool.inputs.map((input) => (
            <ToolField
              key={input.key}
              toolId={tool.id}
              input={input}
              value={values[input.key] ?? ''}
              onChange={(value) => setValues((prev) => ({ ...prev, [input.key]: value }))}
            />
          ))}
          {tool.confirm ? <p className="hint">{tool.confirm}</p> : null}
          <div className="actions">
            <button type="submit" className="primary small" disabled={!enabled}>
              Run {tool.id}
            </button>
          </div>
        </form>
      ) : null}
    </li>
  );
}

function ToolsTab({ state }: { state: ViewModel }) {
  const [openTool, setOpenTool] = useState<string | null>(null);
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({ workflow: true, memory: true, graph: false, automation: false, maintenance: false });
  const enabled = state.cli.found && Boolean(state.root) && state.trusted;
  return (
    <div role="tabpanel" id="panel-tools" aria-labelledby="tab-tools" className="panel">
      <p className="hint">
        Every icm command is here. Commands run in the project root with argument arrays, never through a shell. Output opens in the
        "ICM Agent Memory" output channel.
      </p>
      {TOOL_GROUPS.map((group) => {
        const tools = TOOLS.filter((t) => t.group === group.id);
        const open = openGroups[group.id] ?? false;
        return (
          <section key={group.id} className="tool-group" aria-labelledby={`group-${group.id}`}>
            <button
              type="button"
              className="group-toggle"
              aria-expanded={open}
              aria-controls={`group-list-${group.id}`}
              onClick={() => setOpenGroups((prev) => ({ ...prev, [group.id]: !open }))}
            >
              <span className="chev" aria-hidden="true">
                {open ? '▾' : '▸'}
              </span>
              <h2 id={`group-${group.id}`}>{group.title}</h2>
              <span className="meta">{tools.length}</span>
            </button>
            {open ? (
              <ul className="tool-list" id={`group-list-${group.id}`}>
                {tools.map((tool) => (
                  <ToolCard
                    key={tool.id}
                    tool={tool}
                    open={openTool === tool.id}
                    onToggle={() => setOpenTool((cur) => (cur === tool.id ? null : tool.id))}
                    enabled={enabled}
                  />
                ))}
              </ul>
            ) : null}
          </section>
        );
      })}
    </div>
  );
}

function ConnectCard({ state }: { state: ViewModel }) {
  const [harness, setHarness] = useState<string>(state.detectedAgents[0] ?? 'agents');
  const enabled = state.cli.found && state.initialized;
  return (
    <section className="section" aria-labelledby="connect-title">
      <h3 id="connect-title">Connect an agent</h3>
      <p className="hint">
        Adds missing rule files for one agent. Detected here: {state.detectedAgents.length > 0 ? state.detectedAgents.join(', ') : 'none yet'}.
      </p>
      <div className="connect-row">
        <label className="field grow" htmlFor="connect-harness">
          <span className="sr-only">Agent harness</span>
          <select id="connect-harness" value={harness} onChange={(e) => setHarness(e.target.value)}>
            {HARNESSES.map((h) => (
              <option key={h} value={h}>
                {h}
                {state.detectedAgents.includes(h) ? ' (detected)' : ''}
              </option>
            ))}
          </select>
        </label>
        <button
          type="button"
          className="secondary"
          disabled={!enabled}
          onClick={() => post({ type: 'connect', harness })}
        >
          Connect {harness}
        </button>
      </div>
      {harness === 'claude' ? <p className="hint">For claude, connect also copies SKILL.md to ~/.claude/skills/icm-guide/SKILL.md.</p> : null}
      {harness === 'vscode' ? (
        <p className="hint">For vscode, connect adds AGENTS.md and .github/copilot-instructions.md.</p>
      ) : null}
    </section>
  );
}

function HealthStrip({ state }: { state: ViewModel }) {
  if (!state.initialized) return null;
  const checks = state.doctor?.checks ?? [];
  const failed = checks.filter((c) => c.status === 'fail').length;
  const ok = state.doctor?.ok ?? false;
  return (
    <section className="card health" aria-labelledby="health-title">
      <div className="health-head">
        <h2 id="health-title">Setup health</h2>
        <span className={`pill ${ok ? 'pill-ok' : 'pill-error'}`}>{ok ? 'healthy' : failed > 0 ? `${failed} failed` : 'unknown'}</span>
      </div>
      <dl className="health-grid">
        <div>
          <dt>CLI</dt>
          <dd title={state.cli.path}>{state.cli.version ?? 'found'}</dd>
        </div>
        <div>
          <dt>Harness</dt>
          <dd>{state.harness ?? 'unknown'}</dd>
        </div>
        <div>
          <dt>Lessons</dt>
          <dd>{state.lessons.length}</dd>
        </div>
        <div>
          <dt>Graph</dt>
          <dd>{state.graph.exists ? `${state.graph.nodes} nodes` : 'not built'}</dd>
        </div>
        <div>
          <dt>Automation</dt>
          <dd>{state.auto ? (state.auto.enabled ? 'enabled' : 'disabled') : 'not configured'}</dd>
        </div>
        <div>
          <dt>Cleanup</dt>
          <dd>{state.auto ? (state.auto.cleanupEnabled ? 'enabled' : 'disabled') : 'not configured'}</dd>
        </div>
      </dl>
      <div className="actions">
        <button type="button" className="secondary small" onClick={() => post({ type: 'runTool', tool: 'doctor', args: {} })}>
          Run doctor
        </button>
        <button type="button" className="secondary small" onClick={() => post({ type: 'runTool', tool: 'status', args: {} })}>
          Show status
        </button>
      </div>
    </section>
  );
}

export function App() {
  const [state, setState] = useState<ViewModel | null>(null);
  const [tab, setTab] = useState<TabId>('stages');
  const tabRefs = useRef<Record<string, HTMLButtonElement | null>>({});

  useEffect(() => {
    const onMessage = (event: MessageEvent<ExtensionMessage>) => {
      if (event.data && event.data.type === 'state') setState(event.data.state);
    };
    window.addEventListener('message', onMessage);
    post({ type: 'ready' });
    return () => window.removeEventListener('message', onMessage);
  }, []);

  const onTabKeyDown = useCallback(
    (event: React.KeyboardEvent<HTMLButtonElement>, index: number) => {
      if (event.key !== 'ArrowRight' && event.key !== 'ArrowLeft' && event.key !== 'Home' && event.key !== 'End') return;
      event.preventDefault();
      let next = index;
      if (event.key === 'ArrowRight') next = (index + 1) % TABS.length;
      else if (event.key === 'ArrowLeft') next = (index - 1 + TABS.length) % TABS.length;
      else if (event.key === 'Home') next = 0;
      else next = TABS.length - 1;
      const target = TABS[next];
      if (!target) return;
      setTab(target.id);
      tabRefs.current[target.id]?.focus();
    },
    [],
  );

  if (!state) {
    return (
      <main className="app" aria-busy="true">
        <header className="topbar">
          <div className="brand">
            <Logo />
            <span>ICM Agent Memory</span>
          </div>
        </header>
        <p className="loading">Loading ICM…</p>
      </main>
    );
  }

  const lessonCount = state.lessons.length;

  return (
    <main className="app">
      <header className="topbar">
        <div className="brand">
          <Logo />
          <div>
            <div className="brand-title">ICM Agent Memory</div>
            <div className="brand-sub" title={state.root ?? undefined}>
              {state.root ? (state.workspaceName ?? shortPath(state.root)) : 'no folder'}
            </div>
          </div>
        </div>
        <button
          type="button"
          className="icon-button"
          onClick={() => post({ type: 'refresh' })}
          title="Refresh"
          aria-label="Refresh ICM state"
        >
          <svg width="14" height="14" viewBox="0 0 16 16" fill="none" aria-hidden="true">
            <path d="M13 8a5 5 0 1 1-1.5-3.5M13 2.5v2.7h-2.7" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </button>
      </header>

      {state.busy ? (
        <div className="busy" role="status" aria-live="polite">
          <span className="spinner" aria-hidden="true" />
          {state.busy}…
        </div>
      ) : null}

      <ResultBanner state={state} />
      <SetupPanel state={state} />
      <HealthStrip state={state} />

      {state.initialized ? (
        <>
          <div className="tabs" role="tablist" aria-label="ICM views">
            {TABS.map((t, index) => (
              <button
                key={t.id}
                ref={(el) => {
                  tabRefs.current[t.id] = el;
                }}
                type="button"
                role="tab"
                id={`tab-${t.id}`}
                aria-selected={tab === t.id}
                aria-controls={`panel-${t.id}`}
                tabIndex={tab === t.id ? 0 : -1}
                className={`tab ${tab === t.id ? 'tab-active' : ''}`}
                onClick={() => setTab(t.id)}
                onKeyDown={(e) => onTabKeyDown(e, index)}
              >
                {t.label}
                {t.id === 'lessons' && lessonCount > 0 ? <span className="tab-count">{lessonCount}</span> : null}
              </button>
            ))}
          </div>
          {tab === 'stages' ? <StagesTab state={state} /> : null}
          {tab === 'lessons' ? <LessonsTab state={state} /> : null}
          {tab === 'tools' ? <ToolsTab state={state} /> : null}
          <ConnectCard state={state} />
        </>
      ) : null}

      <footer className="footer">
        <span>
          {state.cli.found ? `icm${state.cli.version ? ` v${state.cli.version}` : ''} · ${state.cli.source ?? 'auto'}` : 'icm not found'}
        </span>
        <button type="button" className="link" onClick={() => post({ type: 'openSettings' })}>
          Settings
        </button>
      </footer>
    </main>
  );
}
