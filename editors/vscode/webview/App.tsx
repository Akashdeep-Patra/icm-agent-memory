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
import { Icon, type IconName } from './icons';

type TabId = 'stages' | 'lessons' | 'tools' | 'mcp';

const TABS: { id: TabId; label: string; icon: IconName }[] = [
  { id: 'stages', label: 'Stages', icon: 'layers' },
  { id: 'lessons', label: 'Lessons', icon: 'book' },
  { id: 'tools', label: 'Tools', icon: 'wrench' },
  { id: 'mcp', label: 'MCP', icon: 'server' },
];

const STAGE_ICONS: Record<string, IconName> = {
  '01-problem': 'stage-problem',
  '02-planning': 'stage-planning',
  '03-implementation': 'stage-implementation',
  '04-testing': 'stage-testing',
  '05-reflection': 'stage-reflection',
};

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
  const icon: IconName = result.kind === 'error' ? 'alert' : result.kind === 'success' ? 'check' : 'info';
  return (
    <div
      className={`result result-${result.kind}`}
      role={role}
      aria-live={result.kind === 'error' ? 'assertive' : 'polite'}
    >
      <span className="result-icon">
        <Icon name={icon} size={14} />
      </span>
      <div className="result-body">
        <div className="result-text">{result.text}</div>
        {result.detail ? (
          <details className="result-detail">
            <summary>Details</summary>
            <pre>{result.detail}</pre>
          </details>
        ) : null}
      </div>
    </div>
  );
}

function InlineResult({ result }: { result: NonNullable<ViewModel['lastResult']> }) {
  const icon: IconName = result.kind === 'error' ? 'alert' : result.kind === 'success' ? 'check' : 'info';
  return (
    <div
      className={`inline-result inline-result-${result.kind}`}
      role={result.kind === 'error' ? 'alert' : 'status'}
      aria-live={result.kind === 'error' ? 'assertive' : 'polite'}
    >
      <span className="inline-result-icon">
        <Icon name={icon} size={14} />
      </span>
      <div className="inline-result-body">
        <div className="inline-result-text">{result.text}</div>
        {result.detail ? <pre className="inline-result-output">{result.detail}</pre> : null}
        <button type="button" className="link" onClick={() => post({ type: 'showOutput' })}>
          Show full output
        </button>
      </div>
    </div>
  );
}

function SetupPanel({ state }: { state: ViewModel }) {
  if (!state.trusted) {
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <div className="card-head">
          <span className="card-icon">
            <Icon name="plug" size={15} />
          </span>
          <h2 id="setup-title">Trust this workspace</h2>
        </div>
        <p className="card-copy">
          ICM runs the <code>icm</code> command against repository files. Trust the workspace to enable setup.
        </p>
      </section>
    );
  }
  if (!state.cli.found) {
    const configuredMissing = state.cli.source === 'config';
    const hasFolder = Boolean(state.root);
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <div className="card-head">
          <span className="card-icon">
            <Icon name={configuredMissing ? 'alert' : 'terminal'} size={15} />
          </span>
          <h2 id="setup-title">{configuredMissing ? 'icm.path is not valid' : 'Install the icm CLI'}</h2>
        </div>
        <p className="card-copy">
          {configuredMissing
            ? 'The icm.path setting points to a file that does not exist. Clear it or fix the path.'
            : hasFolder
              ? 'One guided path: download and verify the icm CLI, initialize this repository, connect an agent, and run the setup check. The extension asks before it downloads or writes anything.'
              : 'The extension needs the icm CLI. It can download the release binary for this platform and verify its SHA-256 checksum.'}
        </p>
        <div className="actions">
          {!configuredMissing ? (
            <button
              type="button"
              className="primary"
              onClick={() => post(hasFolder ? { type: 'fullSetup' } : { type: 'installCli' })}
            >
              <Icon name={hasFolder ? 'play' : 'terminal'} size={13} />
              {hasFolder ? 'Install CLI & Set Up' : 'Install CLI'}
            </button>
          ) : null}
          {!configuredMissing && hasFolder ? (
            <button type="button" className="secondary" onClick={() => post({ type: 'installCli' })}>
              <Icon name="terminal" size={13} />
              Install CLI only
            </button>
          ) : null}
          <button type="button" className="secondary" onClick={() => post({ type: 'openSettings' })}>
            <Icon name="settings" size={13} />
            Open settings
          </button>
        </div>
        <p className="hint">
          Platform: {state.platform.os}/{state.platform.arch}. You can also install with Homebrew, Scoop, winget, or Go, then
          set <code>icm.path</code>.
        </p>
      </section>
    );
  }
  if (!state.root) {
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <div className="card-head">
          <span className="card-icon">
            <Icon name="folder" size={15} />
          </span>
          <h2 id="setup-title">Open a folder</h2>
        </div>
        <p className="card-copy">Open a project folder to set up ICM memory, lessons, and the local graph.</p>
      </section>
    );
  }
  if (!state.initialized) {
    return (
      <section className="card setup" aria-labelledby="setup-title">
        <div className="card-head">
          <span className="card-icon">
            <Icon name="layers" size={15} />
          </span>
          <h2 id="setup-title">Set up ICM in {state.workspaceName ?? 'this repository'}</h2>
        </div>
        <p className="card-copy">One guided path: initialize the repository, connect an agent, and run the setup check.</p>
        <ul className="checklist">
          <li>
            <Icon name="check" size={13} />
            <span>
              Five stage folders under <code>icm/</code>
            </span>
          </li>
          <li>
            <Icon name="check" size={13} />
            <span>
              Rule files for your agents and <code>icm/auto.json</code>
            </span>
          </li>
          <li>
            <Icon name="check" size={13} />
            <span>
              <code>graphify-out/memory/LESSONS.md</code> for plain-file lessons
            </span>
          </li>
        </ul>
        <div className="actions">
          <button type="button" className="primary" onClick={() => post({ type: 'setupAll' })}>
            <Icon name="play" size={13} />
            Set Up Repository
          </button>
          <button
            type="button"
            className="secondary"
            onClick={() => post({ type: 'runTool', tool: 'init', args: { harness: 'auto' } })}
          >
            <Icon name="layers" size={13} />
            Initialize only
          </button>
        </div>
        <p className="hint">Existing files are never overwritten.</p>
      </section>
    );
  }
  return null;
}

function sameResult(a: ViewModel['lastResult'], b: ViewModel['lastResult'] | undefined): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return a.kind === b.kind && a.text === b.text && a.detail === b.detail;
}

function StagesTab({ state }: { state: ViewModel }) {
  const sessionBaseline = useRef<ViewModel['lastResult']>(undefined);
  const sawBusy = useRef(false);
  const [sessionPending, setSessionPending] = useState(false);
  const [sessionResult, setSessionResult] = useState<ViewModel['lastResult']>(null);

  useEffect(() => {
    if (!sessionPending) {
      // Hide the inline result when a later action replaces it.
      if (sessionResult && !sameResult(sessionResult, state.lastResult)) setSessionResult(null);
      return;
    }
    if (state.busy) sawBusy.current = true;
    const result = state.lastResult;
    const changed = Boolean(result) && !sameResult(result, sessionBaseline.current);
    if (changed || (sawBusy.current && !state.busy)) {
      sawBusy.current = false;
      setSessionPending(false);
      setSessionResult(result ?? null);
    }
  }, [sessionPending, sessionResult, state.lastResult, state.busy]);

  const runSession = () => {
    sessionBaseline.current = state.lastResult;
    sawBusy.current = false;
    setSessionResult(null);
    setSessionPending(true);
    post({ type: 'runTool', tool: 'session' });
  };

  const sessionRunning = sessionPending || state.busy === 'Session brief';

  return (
    <div role="tabpanel" id="panel-stages" aria-labelledby="tab-stages" className="panel">
      <section className="card section-card" aria-labelledby="stages-title">
        <div className="panel-head">
          <h2 id="stages-title">
            <Icon name="layers" size={14} />
            ICM stages
          </h2>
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
                    {String(index + 1).padStart(2, '0')}
                  </span>
                  <span className="stage-body">
                    <span className="stage-title">
                      <Icon name={STAGE_ICONS[stage.id] ?? 'layers'} size={14} className="stage-glyph" />
                      {stage.title}
                      {active ? <span className="pill pill-accent">Active</span> : null}
                      {!stage.exists ? <span className="pill pill-muted">Missing</span> : null}
                    </span>
                    <span className="stage-hint">{stage.hint}</span>
                    <span className="stage-file">{stage.file}</span>
                  </span>
                </button>
              </li>
            );
          })}
        </ol>
      </section>

      <section className="card section-card" aria-labelledby="graph-title">
        <div className="card-head">
          <span className="card-icon">
            <Icon name="graph" size={15} />
          </span>
          <h3 id="graph-title">Local graph</h3>
        </div>
        <div className="graph-stats">
          <div className="stat">
            <span className="stat-value">{state.graph.exists ? state.graph.nodes : '—'}</span>
            <span className="stat-label">nodes</span>
          </div>
          <div className="stat">
            <span className="stat-value">{state.graph.exists ? state.graph.edges : '—'}</span>
            <span className="stat-label">edges</span>
          </div>
          <div className="stat">
            <span className="stat-value">{state.graph.exists ? formatUpdated(state.graph.updatedAt) : 'not built'}</span>
            <span className="stat-label">updated</span>
          </div>
        </div>
        <div className="actions">
          <button type="button" className="primary" onClick={() => post({ type: 'openGraph' })}>
            <Icon name="graph" size={13} />
            Open graph
          </button>
          <button type="button" className="secondary" onClick={() => post({ type: 'openGraphLive' })}>
            <Icon name="live" size={13} />
            Live view
          </button>
          <button type="button" className="ghost" onClick={() => post({ type: 'updateGraph' })}>
            <Icon name="build" size={13} />
            {state.graph.exists ? 'Rebuild graph' : 'Build graph'}
          </button>
        </div>
      </section>

      <section className="card section-card" aria-labelledby="session-title">
        <div className="card-head">
          <span className="card-icon">
            <Icon name="terminal" size={15} />
          </span>
          <h3 id="session-title">Session brief</h3>
        </div>
        <p className="hint">Show the harness, rule file, recent lessons, and stages that agents load at session start.</p>
        <div className="actions">
          <button
            type="button"
            className="secondary"
            disabled={Boolean(state.busy) || sessionPending}
            aria-busy={sessionRunning}
            onClick={runSession}
          >
            {sessionRunning ? <span className="spinner" aria-hidden="true" /> : <Icon name="play" size={13} />}
            {sessionRunning ? 'Running icm session…' : 'Run icm session'}
          </button>
        </div>
        {sessionResult ? <InlineResult result={sessionResult} /> : null}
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
        <div className="card-head">
          <span className="card-icon">
            <Icon name="book" size={15} />
          </span>
          <h2 id="add-lesson-title">Save a lesson</h2>
        </div>
        <label className="field">
          <span className="field-label">Lesson text</span>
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
            <span className="field-label">Stage</span>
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
            <span>
              <Icon name="pin" size={12} />
              Pin (keep during trimming)
            </span>
          </label>
        </div>
        <div className="actions">
          <button type="submit" className="primary" disabled={!state.cli.found || !state.initialized || !text.trim()}>
            <Icon name="check" size={13} />
            Save lesson
          </button>
          <button type="button" className="secondary" onClick={() => post({ type: 'openLessons' })}>
            <Icon name="open" size={13} />
            Open LESSONS.md
          </button>
        </div>
        {!state.initialized ? <p className="hint">Set up the repository first.</p> : null}
        <p className="hint">
          Lessons are plain Markdown in graphify-out/memory/LESSONS.md. Review them before you commit; they can include code
          snippets.
        </p>
      </form>

      <div className="filters">
        <label className="field grow search-field">
          <span className="sr-only">Search lessons</span>
          <span className="search-icon" aria-hidden="true">
            <Icon name="search" size={13} />
          </span>
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search lessons"
            aria-label="Search lessons"
          />
        </label>
        <label className="field filter-field">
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

      <div className="panel-head list-head">
        <h2>
          <Icon name="book" size={14} />
          Lessons
        </h2>
        <span className="meta">
          {lessons.length} of {state.lessons.length}
        </span>
      </div>

      {lessons.length === 0 ? (
        <div className="empty">
          <span className="empty-icon">
            <Icon name="book" size={20} />
          </span>
          <span>
            {state.lessons.length === 0
              ? 'No lessons yet. Save one above, or select code in the editor and right-click "ICM: Remember Selection as Lesson".'
              : 'No lessons match your filter.'}
          </span>
        </div>
      ) : (
        <ul className="lesson-list">
          {lessons.map((lesson) => (
            <li key={`${lesson.line}-${lesson.timestamp}`}>
              <button
                type="button"
                className={`lesson ${lesson.pinned ? 'lesson-pinned' : ''}`}
                onClick={() => post({ type: 'openLessons', line: lesson.line })}
                title={`Open line ${lesson.line} in LESSONS.md`}
              >
                <span className="lesson-text">{lesson.text}</span>
                <span className="lesson-meta">
                  {lesson.stage ? <span className="pill">{lesson.stage}</span> : null}
                  {lesson.pinned ? (
                    <span className="pill pill-accent">
                      <Icon name="pin" size={10} />
                      Pinned
                    </span>
                  ) : null}
                  <span className="lesson-time">{lesson.timestamp}</span>
                  <span className="lesson-open" aria-hidden="true">
                    <Icon name="open" size={12} />
                  </span>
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
        <span className="field-label">
          {input.label}
          {input.required ? (
            <span className="req" aria-hidden="true">
              {' '}
              *
            </span>
          ) : null}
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
      <span className="field-label">{input.label}</span>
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
          <div className="tool-copy">
            <span className="tool-title">{tool.title}</span>
            <span className="tool-desc">{tool.description}</span>
          </div>
          <button
            type="button"
            className="secondary small"
            disabled={!enabled}
            onClick={() => post({ type: 'runTool', tool: tool.id, args: {} })}
          >
            <Icon name="play" size={11} />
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
            <Icon name={open ? 'chevronDown' : 'chevronRight'} size={12} />
          </span>
          <span className="tool-copy">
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
              <Icon name="play" size={11} />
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
  const [openGroups, setOpenGroups] = useState<Record<string, boolean>>({
    workflow: true,
    memory: true,
    graph: false,
    automation: false,
    maintenance: false,
  });
  const enabled = state.cli.found && Boolean(state.root) && state.trusted;
  return (
    <div role="tabpanel" id="panel-tools" aria-labelledby="tab-tools" className="panel">
      <div className="info-box">
        <span className="info-icon">
          <Icon name="info" size={14} />
        </span>
        <p className="hint">
          Every icm command is here. Commands run in the project root with argument arrays, never through a shell. Output
          opens in the "ICM Agent Memory" output channel.
        </p>
      </div>
      {TOOL_GROUPS.map((group) => {
        const tools = TOOLS.filter((t) => t.group === group.id);
        const open = openGroups[group.id] ?? false;
        return (
          <section key={group.id} className={`tool-group ${open ? 'tool-group-open' : ''}`} aria-labelledby={`group-${group.id}`}>
            <button
              type="button"
              className="group-toggle"
              aria-expanded={open}
              aria-controls={`group-list-${group.id}`}
              onClick={() => setOpenGroups((prev) => ({ ...prev, [group.id]: !open }))}
            >
              <span className="chev" aria-hidden="true">
                <Icon name={open ? 'chevronDown' : 'chevronRight'} size={12} />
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

function McpTab({ state }: { state: ViewModel }) {
  const mcp = state.mcp;
  const enabled = state.cli.found && Boolean(state.root) && state.trusted;
  const plan = mcp.plan;
  const [selected, setSelected] = useState<string[]>([]);
  const [includeGlobal, setIncludeGlobal] = useState(false);
  useEffect(() => {
    if (!plan) return;
    setSelected(plan.selectedAgents);
    setIncludeGlobal(plan.includeGlobal);
  }, [plan?.selectedAgents.join(','), plan?.includeGlobal]);

  const moveSelection = (next: string[], global: boolean) => {
    setSelected(next);
    setIncludeGlobal(global);
    post({ type: 'mcpPlan', agents: next, includeGlobal: global });
  };
  const toggleAgent = (id: string, checked: boolean) => {
    const idToSend = id;
    const next = checked ? Array.from(new Set([...selected, idToSend])) : selected.filter((x) => x !== idToSend);
    moveSelection(next, includeGlobal);
  };
  const hasGlobalOption = Boolean(plan?.agents.some((a) => a.requiresGlobalOptIn));
  const providerAgent = mcp.agents.find((a) => a.providerActive);
  const duplicateProject = providerAgent && mcp.agents.some((a) => a.id === 'vscode' && a.canRemove);

  return (
    <div role="tabpanel" id="panel-mcp" aria-labelledby="tab-mcp" className="panel mcp-panel">
      <section className="card mcp-summary" aria-label="MCP summary">
        <div className="panel-head">
          <h2>
            <Icon name="server" size={14} />
            Connections
          </h2>
        </div>
        <p className="meta mcp-summary-meta">
          {mcp.summary.configured} configured, {mcp.summary.verified} verified, {mcp.summary.needsAttention} needs attention
        </p>
        <p className="hint">
          A connection is a promise. Configured means the file entry is valid. Verified means the real command passed an MCP
          handshake, tool list, recall, version, and workspace check. MCP server verified does not prove an agent session is active.
        </p>
        {mcp.undo ? (
          <div className="actions">
            <button type="button" className="ghost small mcp-undo" onClick={() => post({ type: 'mcpUndo' })} disabled={!enabled}>
              Undo last change ({mcp.undo.files} file{mcp.undo.files === 1 ? '' : 's'})
            </button>
          </div>
        ) : null}
      </section>

      <section className="card section-card mcp-ide" aria-labelledby="mcp-editor-title">
        <div className="panel-head">
          <h2 id="mcp-editor-title">
            <Icon name="live" size={14} />
            This editor
          </h2>
          <span className={`pill ${mcp.ideProviderRegistered ? 'pill-ok' : 'pill-muted'}`}>
            {mcp.ideProviderRegistered ? 'Provider registered' : mcp.ideProviderSupported ? 'Provider idle' : 'Provider not supported'}
          </span>
        </div>
        <p className="hint">
          {mcp.ideProviderRegistered
            ? `Active path: editor provider in ${mcp.ideName || 'this editor'}. No .vscode/mcp.json entry is needed, because the provider starts icm mcp with --root.`
            : mcp.ideProviderSupported
              ? `The editor provider registers when the CLI is found and the workspace is trusted. Project config files are separate.`
              : 'This editor version has no MCP provider API. Use a project config file, or let another agent connect.'}
        </p>
        {duplicateProject ? (
          <p className="hint hint-error">
            ICM is in both the editor provider and .vscode/mcp.json. Remove the project entry or use the shared config only.
          </p>
        ) : null}
        {mcp.probeError ? <p className="hint hint-error">{mcp.probeError}</p> : null}
        {mcp.probeOk === true && mcp.probeMs !== undefined ? (
          <p className="hint">
            Server responds in {mcp.probeMs} ms{mcp.serverVersion ? ` · v${mcp.serverVersion}` : ''}
            {mcp.recallOk ? ' · recall_lessons works' : ''}.
          </p>
        ) : null}
        {mcp.tools.length > 0 ? (
          <div className="tool-chips" aria-label="MCP tools">
            {mcp.tools.map((name) => (
              <span key={name} className="chip">
                <code>{name}</code>
              </span>
            ))}
          </div>
        ) : null}
        <div className="actions">
          <button type="button" className="primary" onClick={() => post({ type: 'mcpTest' })} disabled={!enabled}>
            <Icon name="play" size={13} />
            Test MCP server
          </button>
          <button type="button" className="secondary" onClick={() => post({ type: 'mcpRefresh' })}>
            <Icon name="refresh" size={13} />
            Refresh connection
          </button>
          {mcp.ideProviderRegistered ? (
            <button
              type="button"
              className="ghost"
              onClick={() => post({ type: 'mcpPlan', agents: ['vscode-project'], includeGlobal: false })}
              disabled={!enabled}
            >
              Write .vscode/mcp.json (shared)
            </button>
          ) : null}
          <button type="button" className="ghost" onClick={() => post({ type: 'runTool', tool: 'mcp-info', args: {} })}>
            <Icon name="terminal" size={13} />
            CLI help
          </button>
        </div>
        {!enabled ? <p className="hint">Install the CLI, open a folder, and trust the workspace to test the server.</p> : null}
      </section>

      <section className="card section-card mcp-agents-section" aria-labelledby="mcp-agents-title">
        <div className="panel-head">
          <h2 id="mcp-agents-title">
            <Icon name="plug" size={14} />
            Agents
          </h2>
          <button
            type="button"
            className="secondary small mcp-connect-agents"
            onClick={() => post({ type: 'mcpPlan', agents: selected, includeGlobal })}
            disabled={!enabled}
          >
            <Icon name="plug" size={12} />
            Connect agents
          </button>
        </div>
        <p className="hint">
          Evidence comes from environment variables, installed extensions, and user config folders, not from files ICM writes.
          Every Test runs the exact command in that agent's config for this workspace.
        </p>
        {mcp.agents.some((a) => a.state === 'needs-attention') ? (
          <div className="actions">
            <button type="button" className="secondary small mcp-repair-all" onClick={() => post({ type: 'mcpRepairAll' })} disabled={!enabled}>
              <Icon name="wrench" size={12} />
              Repair all
            </button>
          </div>
        ) : null}
        {plan ? (
          <div className="mcp-plan" aria-label="Connect plan">
            <div className="panel-head">
              <h3>Connect plan</h3>
              {plan.errors.length > 0 ? <span className="pill pill-error">{plan.errors.length} problem(s)</span> : <span className="pill pill-muted">{plan.files.length} change(s)</span>}
            </div>
            <p className="hint">Choose agents. Global paths need the opt-in checkbox. Files are locked and checked again before each write.</p>
            <ul className="mcp-plan-agents">
              {plan.agents.map((agent) => {
                const checked = selected.includes(agent.id);
                return (
                  <li key={agent.id}>
                    <label className="mcp-plan-agent">
                      <input type="checkbox" checked={checked} onChange={(e) => toggleAgent(agent.id, e.target.checked)} disabled={!enabled} />
                      <span>{agent.title}</span>
                      <span className="meta">{agent.evidence.length > 0 ? agent.evidence.join(' · ') : 'No external evidence'}</span>
                    </label>
                  </li>
                );
              })}
            </ul>
            {hasGlobalOption ? (
              <label className="mcp-plan-agent">
                <input type="checkbox" checked={includeGlobal} onChange={(e) => moveSelection(selected, e.target.checked)} disabled={!enabled} />
                <span>Also write global files (~/.claude skill) — explicit opt-in</span>
              </label>
            ) : null}
            {plan.warnings && plan.warnings.length > 0 ? (
              <ul className="mcp-plan-errors">
                {plan.warnings.map((warning) => (
                  <li key={warning} className="hint">{warning}</li>
                ))}
              </ul>
            ) : null}
            {plan.errors.length > 0 ? (
              <ul className="mcp-plan-errors">
                {plan.errors.map((err) => (
                  <li key={err} className="hint hint-error">{err}</li>
                ))}
              </ul>
            ) : null}
            {plan.files.length === 0 ? (
              <p className="hint">No files will change for this selection.</p>
            ) : (
              <ul className="mcp-plan-files">
                {plan.files.map((file) => (
                  <li key={`${file.agentId}:${file.path}`} className="mcp-plan-file" data-plan-file={file.displayPath}>
                    <div className="mcp-target-head">
                      <span className="mcp-target-title"><code>{file.displayPath}</code></span>
                      <span className="pill pill-muted">{file.action}{file.global ? ' · global opt-in' : ''}</span>
                    </div>
                    <pre className="mcp-diff">{file.diff}</pre>
                  </li>
                ))}
              </ul>
            )}
            <div className="actions">
              <button
                type="button"
                className="primary small mcp-apply-plan"
                onClick={() => post({ type: 'mcpApplyPlan', agents: selected, includeGlobal })}
                disabled={!enabled || (plan.files.length === 0 && plan.errors.length === 0)}
              >
                Apply plan
              </button>
              <button type="button" className="ghost small mcp-cancel-plan" onClick={() => post({ type: 'mcpCancelPlan' })}>
                Cancel
              </button>
            </div>
          </div>
        ) : null}
        {mcp.agents.length === 0 ? (
          <div className="empty">
            <span className="empty-icon">
              <Icon name="plug" size={20} />
            </span>
            <span>Open a folder to inspect agent connections.</span>
          </div>
        ) : (
          <ul className="mcp-list">
            {mcp.agents.map((agent) => (
              <li
                key={agent.id}
                className={`mcp-target mcp-agent mcp-state-${agent.state}`}
                data-mcp-agent={agent.id}
                data-mcp-target={agent.id}
              >
                <div className="mcp-target-head">
                  <span className="mcp-target-title">
                    {agent.title}
                    {agent.providerActive ? <span className="pill pill-accent">This editor provider</span> : null}
                  </span>
                  <span
                    className={`pill ${
                      agent.state === 'verified'
                        ? 'pill-ok'
                        : agent.state === 'needs-attention'
                          ? 'pill-error'
                          : agent.state === 'configured'
                            ? 'pill-accent'
                            : 'pill-muted'
                    }`}
                  >
                    {agent.stateLabel}
                  </span>
                </div>
                <div className="mcp-target-path">
                  {agent.configPath ? <code>{agent.configPath}</code> : <span>Shared rule files only</span>}
                </div>
                <p className="hint mcp-evidence">
                  Evidence: {agent.evidence.length > 0 ? agent.evidence.join('; ') : 'no external evidence'}
                </p>
                {agent.command ? (
                  <p className="hint mcp-command"><code>{agent.command} {agent.args?.join(' ')}</code></p>
                ) : null}
                {agent.issue ? <p className="hint hint-error mcp-issue">{agent.issue}</p> : null}
                {agent.fix ? <p className="hint mcp-fix">Fix: {agent.fix}</p> : null}
                {agent.artifacts.some((a) => a.createdByIcm) ? (
                  <p className="hint mcp-created">
                    Created by ICM: {agent.artifacts.filter((a) => a.createdByIcm).map((a) => a.path).join(', ')}
                  </p>
                ) : null}
                {agent.lastTest ? (
                  <p className={`hint ${agent.lastTest.ok ? '' : 'hint-error'}`}>
                    {agent.lastTest.ok ? 'Last test passed' : `Last test failed: ${agent.lastTest.error ?? 'unknown'}`}
                    {agent.lastTest.ms !== undefined ? ` · ${agent.lastTest.ms} ms` : ''}
                    {agent.lastTest.serverVersion ? ` · server v${agent.lastTest.serverVersion}` : ''}
                  </p>
                ) : null}
                <div className="actions">
                  {agent.state !== 'not-present' && agent.state !== 'available' && agent.state !== 'removed' ? (
                    <button
                      type="button"
                      className="secondary small mcp-test"
                      onClick={() => post({ type: 'mcpTestAgent', agent: agent.id })}
                      disabled={!enabled}
                    >
                      <Icon name="play" size={12} />
                      Test
                    </button>
                  ) : null}
                  {agent.configPath && (agent.configured || agent.state === 'needs-attention') ? (
                    <button
                      type="button"
                      className="ghost small mcp-open"
                      onClick={() => post({ type: 'mcpOpenConfig', target: agent.id })}
                    >
                      <Icon name="open" size={12} />
                      Open file
                    </button>
                  ) : null}
                  {agent.state === 'needs-attention' && !agent.manual ? (
                    <button
                      type="button"
                      className="ghost small mcp-repair"
                      onClick={() => post({ type: 'mcpRepairAgent', agent: agent.id })}
                      disabled={!enabled}
                    >
                      Repair
                    </button>
                  ) : null}
                  {agent.canConnect && !agent.manual ? (
                    <button
                      type="button"
                      className="secondary small mcp-connect"
                      onClick={() => post({ type: 'mcpPlan', agents: [agent.id], includeGlobal: false })}
                      disabled={!enabled}
                    >
                      <Icon name="plug" size={12} />
                      Connect
                    </button>
                  ) : null}
                  {agent.manual ? (
                    <button
                      type="button"
                      className="secondary small mcp-copy-codex"
                      onClick={() => post({ type: 'mcpCopyCodexSnippet' })}
                      disabled={!enabled}
                    >
                      Copy Codex snippet
                    </button>
                  ) : null}
                  {agent.canRemove ? (
                    <button
                      type="button"
                      className="ghost small mcp-disconnect"
                      onClick={() => post({ type: 'mcpDisconnect', target: agent.id })}
                      disabled={!state.trusted}
                    >
                      Remove
                    </button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="card section-card mcp-rules-section" aria-labelledby="mcp-rules-title">
        <div className="panel-head">
          <h2 id="mcp-rules-title">
            <Icon name="book" size={14} />
            Shared rule files
          </h2>
          <span className="meta">{mcp.rules.filter((r) => r.exists).length}/{mcp.rules.length} present</span>
        </div>
        <p className="hint">These files are read by agents. "Created by ICM" shows only when a file still matches the ICM template.</p>
        {mcp.rules.length === 0 ? (
          <p className="hint">Open a folder to inspect shared rule files.</p>
        ) : (
          <ul className="mcp-rule-list">
            {mcp.rules.map((rule) => (
              <li key={rule.path} className="mcp-rule" data-rule={rule.path}>
                <code>{rule.path}</code>
                <span className={`pill ${rule.createdByIcm ? 'pill-ok' : rule.custom ? 'pill-accent' : 'pill-muted'}`}>
                  {rule.createdByIcm ? 'Created by ICM' : rule.custom ? 'Custom' : 'Missing'}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

function ConnectCard({ state }: { state: ViewModel }) {
  const [harness, setHarness] = useState<string>(state.detectedAgents[0] ?? 'agents');
  const enabled = state.cli.found && state.initialized;
  return (
    <section className="card section-card connect-card" aria-labelledby="connect-title">
      <div className="card-head">
        <span className="card-icon">
          <Icon name="plug" size={15} />
        </span>
        <h3 id="connect-title">Connect an agent</h3>
      </div>
      <p className="hint">
        Adds missing rule files for one agent. Detected here:{' '}
        {state.detectedAgents.length > 0 ? state.detectedAgents.join(', ') : 'none yet'}.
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
          <Icon name="plug" size={13} />
          Connect {harness}
        </button>
      </div>
      {harness === 'claude' ? (
        <p className="hint">For claude, connect also copies SKILL.md to ~/.claude/skills/icm-guide/SKILL.md.</p>
      ) : null}
      {harness === 'vscode' ? (
        <p className="hint">For vscode, connect adds AGENTS.md and .github/copilot-instructions.md.</p>
      ) : null}
    </section>
  );
}

function VersionNotice({ state }: { state: ViewModel }) {
  const version = state.versionStatus;
  if (!state.trusted || !state.cli.found) return null;
  const mismatch =
    version.incompatible ||
    version.relation === 'older' ||
    version.relation === 'newer' ||
    version.relation === 'unknown';
  if (!mismatch && !version.cliUpdateAvailable && !version.extensionUpdateAvailable && version.messages.length === 0) {
    return null;
  }
  const warn = version.incompatible;
  return (
    <section className={`card version-card ${warn ? 'version-warn' : 'version-info'}`} aria-labelledby="version-title">
      <div className="card-head">
        <span className="card-icon">
          <Icon name={warn ? 'alert' : 'info'} size={15} />
        </span>
        <h2 id="version-title">Version check</h2>
        <span className={`pill ${warn ? 'pill-error' : 'pill-accent'}`}>
          {version.incompatible
            ? 'CLI too old'
            : version.cliUpdateAvailable || version.extensionUpdateAvailable
              ? 'Update available'
              : version.relation === 'newer'
                ? 'Newer CLI'
                : version.relation === 'older'
                  ? 'Older CLI'
                  : 'Version unknown'}
        </span>
      </div>
      <p className="card-copy">
        Extension <strong>v{version.extensionVersion}</strong> is tested with CLI <strong>v{version.testedCliVersion}</strong>; minimum CLI <strong>v{version.minCliVersion}</strong>.
        Selected CLI: <strong>{version.cliVersion ? `v${version.cliVersion}` : 'unknown'}</strong>.
      </p>
      {version.messages.length > 0 ? (
        <ul className="version-messages">
          {version.messages.map((message, index) => (
            <li key={index}>{message}</li>
          ))}
        </ul>
      ) : null}
      <div className="actions">
        {version.cliUpdateTarget ? (
          <button type="button" className="primary" onClick={() => post({ type: 'updateCli' })}>
            <Icon name="refresh" size={13} />
            Update CLI
          </button>
        ) : null}
        {version.extensionUpdateAvailable ? (
          <button type="button" className="secondary" onClick={() => post({ type: 'openExtension' })}>
            <Icon name="open" size={13} />
            Show Extension
          </button>
        ) : null}
        <button type="button" className="ghost" onClick={() => post({ type: 'checkUpdates' })}>
          <Icon name="search" size={13} />
          Check updates
        </button>
      </div>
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
        <h2 id="health-title">
          <span className="card-icon">
            <Icon name="check" size={14} />
          </span>
          Setup health
        </h2>
        <span className={`pill ${ok ? 'pill-ok' : 'pill-error'}`}>
          {ok ? 'Healthy' : failed > 0 ? `${failed} failed` : 'Unknown'}
        </span>
      </div>
      <dl className="health-grid">
        <div className="health-stat">
          <dt>CLI · ext</dt>
          <dd
            title={`CLI ${state.cli.version ?? 'unknown'} · extension ${state.versionStatus.extensionVersion} · tested CLI ${state.versionStatus.testedCliVersion} · minimum CLI ${state.versionStatus.minCliVersion}`}
          >
            {(state.cli.version ?? 'found') + ' / ' + state.versionStatus.extensionVersion}
          </dd>
        </div>
        <div className="health-stat">
          <dt>Harness</dt>
          <dd>{state.harness ?? 'unknown'}</dd>
        </div>
        <div className="health-stat">
          <dt>Lessons</dt>
          <dd>{state.lessons.length}</dd>
        </div>
        <div className="health-stat">
          <dt>Graph</dt>
          <dd>{state.graph.exists ? `${state.graph.nodes} nodes` : 'not built'}</dd>
        </div>
        <div className="health-stat">
          <dt>Automation</dt>
          <dd>{state.auto ? (state.auto.enabled ? 'enabled' : 'disabled') : 'not configured'}</dd>
        </div>
        <div className="health-stat">
          <dt>Cleanup</dt>
          <dd>{state.auto ? (state.auto.cleanupEnabled ? 'enabled' : 'disabled') : 'not configured'}</dd>
        </div>
      </dl>
      <div className="actions">
        <button
          type="button"
          className="ghost small"
          onClick={() => post({ type: 'runTool', tool: 'doctor', args: {} })}
        >
          <Icon name="check" size={12} />
          Run doctor
        </button>
        <button
          type="button"
          className="ghost small"
          onClick={() => post({ type: 'runTool', tool: 'status', args: {} })}
        >
          <Icon name="info" size={12} />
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
            <span className="brand-mark">
              <Icon name="logo" size={18} />
            </span>
            <span className="brand-title">ICM Agent Memory</span>
          </div>
        </header>
        <div className="loading">
          <span className="spinner" aria-hidden="true" />
          <span>Loading ICM…</span>
        </div>
      </main>
    );
  }

  const lessonCount = state.lessons.length;

  return (
    <main className="app">
      <header className="topbar">
        <div className="brand">
          <span className="brand-mark">
            <Icon name="logo" size={18} />
          </span>
          <div className="brand-copy">
            <div className="brand-title">ICM Agent Memory</div>
            <div className="brand-sub" title={state.root ?? undefined}>
              <Icon name={state.root ? 'folder' : 'info'} size={11} />
              <span>{state.root ? (state.workspaceName ?? shortPath(state.root)) : 'no folder'}</span>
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
          <Icon name="refresh" size={14} />
        </button>
      </header>

      {state.busy ? (
        <div className="busy" role="status" aria-live="polite">
          <span className="spinner" aria-hidden="true" />
          <span>{state.busy}…</span>
        </div>
      ) : null}

      <ResultBanner state={state} />
      <SetupPanel state={state} />
      <HealthStrip state={state} />
      <VersionNotice state={state} />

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
                <Icon name={t.icon} size={13} />
                <span>{t.label}</span>
                {t.id === 'lessons' && lessonCount > 0 ? <span className="tab-count">{lessonCount}</span> : null}
              </button>
            ))}
          </div>
          {tab === 'stages' ? <StagesTab state={state} /> : null}
          {tab === 'lessons' ? <LessonsTab state={state} /> : null}
          {tab === 'tools' ? <ToolsTab state={state} /> : null}
          {tab === 'mcp' ? <McpTab state={state} /> : null}
          <ConnectCard state={state} />
        </>
      ) : null}

      <footer className="footer">
        <span className={`footer-status ${state.cli.found ? 'is-ok' : 'is-error'}`} title={state.cli.path ?? undefined}>
          <span className="status-dot" aria-hidden="true" />
          <span title={state.versionStatus.messages.join(' ') || undefined}>
            {state.cli.found
              ? `icm${state.cli.version ? ` v${state.cli.version}` : ''} · ${state.cli.source ?? 'auto'}${
                  state.versionStatus.incompatible
                    ? ' · CLI update needed'
                    : state.versionStatus.cliUpdateAvailable
                      ? ' · CLI update available'
                      : state.versionStatus.relation === 'newer'
                        ? ' · newer CLI'
                        : state.versionStatus.relation === 'older'
                          ? ' · older CLI'
                          : ''
                }`
              : 'icm not found'}
          </span>
        </span>
        <button type="button" className="link" onClick={() => post({ type: 'openSettings' })}>
          <Icon name="settings" size={12} />
          Settings
        </button>
      </footer>
    </main>
  );
}
