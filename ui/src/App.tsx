import React, { useCallback, useEffect, useMemo, useState } from "react";

type Rec = {
  id: string; text: string; kind: string; scope: string; stage?: string;
  topic?: string; source?: string; pinned?: boolean; archived?: boolean; time?: string;
  links?: Link[];
};
type Link = { from: string; kind: string; to: string; note?: string; added?: string };
type Finding = { finding: { type: string; a: string; b: string; reason: string; linked: boolean; resolved: boolean }; a?: Rec; b?: Rec; source?: string };
type Proposal = { id: string; text: string; kind: string; topic?: string; scope: string; evidence?: string; session_id: string; batch_id: string; status: string; created: string; record_id?: string; conflicts?: { with_id: string; reason: string; source: string }[] };
type SessionInfo = { id: string; file: string; title: string; created?: string; content?: string };
type Handoff = {
  id: string; title?: string; status: string; scope: string; owner?: string; goal: string;
  created?: string; updated?: string; done?: string[]; blockers?: string[]; decisions?: string[]; verify?: string[];
};
type StageDoc = { stage: string; path: string; content: string; missing?: boolean };
type Skill = { name: string; source: string; path: string; version?: string; bytes: number; hash: string };

const tokenMeta = document.querySelector('meta[name="icm-token"]');
const TOKEN = tokenMeta ? tokenMeta.getAttribute("content") || "" : "";

async function api(path: string, opts: { method?: string; body?: unknown } = {}) {
  const method = opts.method || "GET";
  const headers: Record<string, string> = {};
  if (method !== "GET") {
    headers["Content-Type"] = "application/json";
    headers["X-ICM-Token"] = TOKEN;
  }
  const res = await fetch("/api/v1" + path, { method, headers, body: opts.body === undefined ? undefined : JSON.stringify(opts.body) });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error((data && data.error && data.error.message) || "request failed (" + res.status + ")");
  return data;
}

const VIEWS = ["home", "memory", "conflicts", "handoffs", "stages", "knowledge", "graph", "skills", "sessions", "ai", "health"] as const;
type View = (typeof VIEWS)[number];

function Badge({ children, tone }: { children: React.ReactNode; tone?: string }) {
  return <span className={"badge" + (tone ? " badge-" + tone : "")}>{children}</span>;
}

function Home({ go, refreshKey }: { go: (v: View, id?: string) => void; refreshKey: number }) {
  const [status, setStatus] = useState<any>(null);
  const [items, setItems] = useState<Finding[]>([]);
  const [handoffs, setHandoffs] = useState<Handoff[]>([]);
  const [recent, setRecent] = useState<Rec[]>([]);
  const [err, setErr] = useState("");
  useEffect(() => {
    Promise.all([api("/status"), api("/conflicts"), api("/handoffs"), api("/memory?scope=all")])
      .then(([s, c, h, m]) => {
        setStatus(s);
        setItems((c.items || []).filter((x: Finding) => x.finding.type === "conflict" && !x.finding.resolved));
        setHandoffs((h.handoffs || []).filter((x: Handoff) => x.status !== "closed"));
        setRecent((m.records || []).slice(0, 8));
        setErr("");
      })
      .catch((e) => setErr(e.message));
  }, [refreshKey]);
  if (err) return <div className="error">{err}</div>;
  if (!status) return <div className="muted">Loading…</div>;
  return (
    <div className="stack">
      <div className="cards">
        <button className="card" onClick={() => go("conflicts")}><b>{items.length}</b><span>open conflicts</span></button>
        <button className="card" onClick={() => go("handoffs")}><b>{handoffs.length}</b><span>active handoffs</span></button>
        <button className="card" onClick={() => go("memory")}><b>{status.project_memory}</b><span>project records</span></button>
        <button className="card" onClick={() => go("memory")}><b>{status.global_memory}</b><span>global records</span></button>
      </div>
      <p className="muted small">Root: <code>{status.root}</code> · Global library: <code>{status.global_library}</code> · Graph: {status.graph_built ? "built" : "not built yet"}</p>
      <h2>Recent memory</h2>
      {recent.length === 0 && <div className="empty">No memory yet. Save one with <code>icm remember "text"</code>, or ask your agent to use <code>memory_save</code> over MCP.</div>}
      {recent.map((r) => <RecRow key={r.scope + r.id} rec={r} onClick={() => go("memory", r.id)} />)}
      <h2>Open handoffs</h2>
      {handoffs.length === 0 && <div className="empty">No open handoffs. Run <code>icm handoff create --goal "…"</code> or use <code>handoff_create</code> over MCP.</div>}
      {handoffs.map((h) => <div className="row" key={h.id}><Badge tone={h.status === "claimed" ? "warn" : "ok"}>{h.status}</Badge> <button className="link" onClick={() => go("handoffs", h.id)}>{h.goal}</button> <span className="muted small">{h.id}</span></div>)}
      <div className="row gap">
        <button onClick={() => api("/conflicts/check", { method: "POST" }).then(() => window.location.reload())}>Run local conflict check</button>
        <button onClick={() => api("/graph/update", { method: "POST" }).then(() => window.location.reload())}>Rebuild graph</button>
      </div>
    </div>
  );
}

function RecRow({ rec, onClick, selected }: { rec: Rec; onClick?: () => void; selected?: boolean }) {
  return (
    <div className={"row rec" + (selected ? " selected" : "")} onClick={onClick}>
      <Badge tone={rec.scope === "global" ? "info" : undefined}>{rec.scope}</Badge>
      <Badge>{rec.kind}{rec.pinned ? " · pinned" : ""}{rec.archived ? " · archived" : ""}</Badge>
      <span className="rec-text">{rec.text}</span>
      <span className="muted small mono">{rec.id}</span>
    </div>
  );
}

function Memory({ initialId }: { initialId?: string }) {
  const [list, setList] = useState<Rec[]>([]);
  const [query, setQuery] = useState("");
  const [scope, setScope] = useState("all");
  const [kind, setKind] = useState("");
  const [status, setStatus] = useState("");
  const [sel, setSel] = useState<string>(initialId || "");
  const [detail, setDetail] = useState<{ record: Rec; links: Link[]; history: any[] } | null>(null);
  const [note, setNote] = useState("");
  const [text, setText] = useState("");
  const [newText, setNewText] = useState("");
  const [newKind, setNewKind] = useState("decision");
  const [newScope, setNewScope] = useState("project");
  const [newTopic, setNewTopic] = useState("");
  const [err, setErr] = useState("");

  const load = useCallback(() => {
    const q = new URLSearchParams();
    if (query) q.set("query", query);
    if (scope) q.set("scope", scope);
    if (kind) q.set("kind", kind);
    if (status) q.set("status", status);
    api("/memory?" + q.toString()).then((d) => setList(d.records || [])).catch((e) => setErr(e.message));
  }, [query, scope, kind, status]);
  useEffect(() => { load(); }, [load]);
  const loadDetail = useCallback(() => {
    if (!sel) { setDetail(null); return; }
    api("/memory/" + sel).then(setDetail).catch((e) => setErr(e.message));
  }, [sel]);
  useEffect(() => { loadDetail(); }, [loadDetail]);

  const act = async (action: string, body: unknown = {}) => {
    try {
      await api("/memory/" + sel + "/" + action, { method: "POST", body });
      setNote("Done: " + action);
      load(); loadDetail();
    } catch (e: any) { setErr(e.message); }
  };
  const saveNew = async () => {
    try {
      await api("/memory", { method: "POST", body: { text: newText, kind: newKind, scope: newScope, topic: newTopic } });
      setNewText(""); setNewTopic(""); setNote("Saved.");
      load();
    } catch (e: any) { setErr(e.message); }
  };
  const filterKinds = ["", "lesson", "decision", "fact", "preference", "failed", "question"];

  return (
    <div className="split">
      <div className="listcol">
        <div className="filters">
          <input placeholder="Search memory…" value={query} onChange={(e) => setQuery(e.target.value)} />
          <select value={scope} onChange={(e) => setScope(e.target.value)}><option value="all">all scopes</option><option value="project">project</option><option value="global">global</option></select>
          <select value={kind} onChange={(e) => setKind(e.target.value)}>{filterKinds.map((k) => <option key={k} value={k}>{k || "all kinds"}</option>)}</select>
          <select value={status} onChange={(e) => setStatus(e.target.value)}><option value="">active</option><option value="archived">archived</option><option value="all">active + archived</option><option value="pinned">pinned</option></select>
        </div>
        <div className="newbox">
          <input placeholder="New memory text" value={newText} onChange={(e) => setNewText(e.target.value)} />
          <select value={newKind} onChange={(e) => setNewKind(e.target.value)}>{filterKinds.slice(1).map((k) => <option key={k}>{k}</option>)}</select>
          <select value={newScope} onChange={(e) => setNewScope(e.target.value)}><option>project</option><option>global</option></select>
          <input placeholder="topic" value={newTopic} onChange={(e) => setNewTopic(e.target.value)} />
          <button onClick={saveNew} disabled={!newText.trim()}>Save</button>
        </div>
        {err && <div className="error">{err}</div>}
        <div className="muted small">{list.length} record(s)</div>
        {list.map((r) => <RecRow key={r.scope + r.id} rec={r} selected={r.id === sel} onClick={() => { setSel(r.id); setNote(""); setErr(""); }} />)}
        {list.length === 0 && <div className="empty">No records match.</div>}
      </div>
      <div className="readcol">
        {!detail && <div className="empty">Select a record to read it, edit it, or see its links and history.</div>}
        {detail && (
          <div className="stack">
            <div className="row gap"><Badge tone={detail.record.scope === "global" ? "info" : undefined}>{detail.record.scope}</Badge><Badge>{detail.record.kind}</Badge><span className="mono small">{detail.record.id}</span></div>
            <div className="bigtext">{detail.record.text}</div>
            <div className="row gap wrap">
              <button onClick={() => act("pin", { pin: !detail.record.pinned })}>{detail.record.pinned ? "Unpin" : "Pin"}</button>
              {!detail.record.archived && <button onClick={() => act("archive")}>Archive</button>}
              {detail.record.archived && <button onClick={() => act("restore")}>Restore</button>}
            </div>
            <div>
              <label className="small muted">Edit text</label>
              <textarea rows={3} value={text || detail.record.text} onChange={(e) => setText(e.target.value)} />
              <button onClick={() => { act("edit", { text: text || detail.record.text }); setText(""); }}>Save edit</button>
            </div>
            {note && <div className="ok">{note}</div>}
            <h3>Links</h3>
            {(detail.links || []).length === 0 && <div className="muted small">No links.</div>}
            {(detail.links || []).map((l, i) => <div className="row small mono" key={i}>{l.from} {l.kind} {l.to} {l.note?.includes("resolved:") ? "· resolved" : ""}</div>)}
            <h3>History</h3>
            {(detail.history || []).length === 0 && <div className="muted small">No history.</div>}
            {(detail.history || []).map((h, i) => <div key={i} className="row small"><span className="mono">{h.time}</span> <Badge>{h.action}</Badge> <span>{h.note}</span>{h.new && <span className="muted"> {h.new}</span>}</div>)}
          </div>
        )}
      </div>
    </div>
  );
}

function Conflicts() {
  const [items, setItems] = useState<Finding[]>([]);
  const [msg, setMsg] = useState("");
  const load = () => api("/conflicts").then((d) => setItems(d.items || [])).catch((e) => setMsg(e.message));
  useEffect(() => { load(); }, []);
  const review = async (keep: string, other: string, action: string) => {
    try { await api("/conflicts/review", { method: "POST", body: { keep, other, action } }); setMsg("Reviewed: " + action); load(); }
    catch (e: any) { setMsg(e.message); }
  };
  const check = async () => {
    try { const d = await api("/conflicts/check", { method: "POST" }); setMsg("Check found " + d.count + " item(s)"); load(); }
    catch (e: any) { setMsg(e.message); }
  };
  const active = items.filter((x) => !x.finding.resolved);
  return (
    <div className="stack">
      <div className="row gap"><button onClick={check}>Scan now (adds links)</button><span className="muted small">Local rules only. No AI, no network. Nothing is archived without your choice.</span></div>
      {msg && <div className="ok">{msg}</div>}
      {active.length === 0 && <div className="empty">No open conflicts. Run a scan, or save records with opposite advice to see one.</div>}
      {active.map((x) => {
        const f = x.finding;
        if (f.type !== "conflict") {
          return <div className="panel" key={f.a + f.b}><Badge tone="warn">{f.type}</Badge> <span className="small">{f.reason}</span><div className="small">{x.a?.text}</div><div className="small">{x.b?.text}</div></div>;
        }
        return (
          <div className="panel" key={f.a + f.b}>
            <div className="row gap"><Badge tone="warn">conflict</Badge>{x.source === "ai" && <Badge tone="info">AI suggested</Badge>}<span className="small">{f.reason}</span></div>
            <div className="conflict-grid">
              <div><div className="small mono">{x.a?.id} · {x.a?.scope}</div><div>{x.a?.text}</div><button onClick={() => review(f.a, f.b, "keep")}>Keep this</button></div>
              <div><div className="small mono">{x.b?.id} · {x.b?.scope}</div><div>{x.b?.text}</div><button onClick={() => review(f.a, f.b, "keep_other")}>Keep this</button></div>
            </div>
            <div className="row gap"><button onClick={() => review(f.a, f.b, "merge")}>Merge both into first</button><button onClick={() => review(f.a, f.b, "dismiss")}>Dismiss</button></div>
          </div>
        );
      })}
    </div>
  );
}

function Handoffs({ initialId }: { initialId?: string }) {
  const [list, setList] = useState<Handoff[]>([]);
  const [sel, setSel] = useState(initialId || "");
  const [detail, setDetail] = useState<{ handoff: Handoff; prompt: string } | null>(null);
  const [goal, setGoal] = useState("");
  const [scope, setScope] = useState("project");
  const [section, setSection] = useState("done");
  const [text, setText] = useState("");
  const [msg, setMsg] = useState("");
  const load = () => api("/handoffs").then((d) => setList(d.handoffs || [])).catch((e) => setMsg(e.message));
  useEffect(() => { load(); }, []);
  useEffect(() => { if (sel) api("/handoffs/" + sel).then(setDetail).catch((e) => setMsg(e.message)); }, [sel]);
  const create = async () => { try { const h = await api("/handoffs", { method: "POST", body: { goal, scope } }); setGoal(""); setSel(h.id); load(); } catch (e: any) { setMsg(e.message); } };
  const act = async (action: string, body: unknown = {}) => { try { await api("/handoffs/" + sel + "/" + action, { method: "POST", body }); setText(""); load(); setSel(sel); api("/handoffs/" + sel).then(setDetail); } catch (e: any) { setMsg(e.message); } };
  return (
    <div className="split">
      <div className="listcol">
        <div className="newbox"><input placeholder="Goal for the next agent" value={goal} onChange={(e) => setGoal(e.target.value)} /><select value={scope} onChange={(e) => setScope(e.target.value)}><option>project</option><option>global</option></select><button onClick={create} disabled={!goal.trim()}>Create</button></div>
        {msg && <div className="error">{msg}</div>}
        {list.map((h) => <div key={h.id} className={"row rec" + (h.id === sel ? " selected" : "")} onClick={() => setSel(h.id)}><Badge tone={h.status === "closed" ? undefined : h.status === "claimed" ? "warn" : "ok"}>{h.status}</Badge><Badge tone={h.scope === "global" ? "info" : undefined}>{h.scope}</Badge><span className="rec-text">{h.goal}</span></div>)}
        {list.length === 0 && <div className="empty">No handoffs yet.</div>}
      </div>
      <div className="readcol">
        {!detail && <div className="empty">Select a handoff to see its sections and a prompt to paste into the next agent.</div>}
        {detail && (
          <div className="stack">
            <h2>{detail.handoff.goal}</h2>
            <div className="row gap"><Badge>{detail.handoff.status}</Badge><span className="mono small">{detail.handoff.id}</span>{detail.handoff.owner && <span className="small">owner: {detail.handoff.owner}</span>}</div>
            <div className="row gap wrap">
              {detail.handoff.status !== "claimed" && <button onClick={() => act("claim")}>Claim</button>}
              {detail.handoff.status !== "closed" && <button onClick={() => act("close")}>Close</button>}
              {detail.handoff.status === "closed" && <button onClick={() => act("reopen")}>Reopen</button>}
              <button onClick={() => navigator.clipboard?.writeText(detail.prompt)}>Copy prompt</button>
            </div>
            {(["done", "blockers", "decisions", "verify"] as const).map((s) => (
              <div key={s}><h3>{s[0].toUpperCase() + s.slice(1)}</h3>
                {((detail.handoff as any)[s] || []).map((it: string, i: number) => <div className="small" key={i}>· {it}</div>)}
              </div>
            ))}
            <div className="row gap"><select value={section} onChange={(e) => setSection(e.target.value)}>{["done", "blockers", "decisions", "verify"].map((s) => <option key={s}>{s}</option>)}</select><input placeholder="Add one line" value={text} onChange={(e) => setText(e.target.value)} /><button onClick={() => act("update", { section, text })} disabled={!text.trim()}>Add</button></div>
          </div>
        )}
      </div>
    </div>
  );
}

function Stages() {
  const [docs, setDocs] = useState<StageDoc[]>([]);
  const [sel, setSel] = useState("");
  const [text, setText] = useState("");
  const [msg, setMsg] = useState("");
  useEffect(() => { api("/stages").then((d) => { setDocs(d.stages || []); if (d.stages?.[0]) { setSel(d.stages[0].stage); setText(d.stages[0].content || ""); } }); }, []);
  const pick = (s: StageDoc) => { setSel(s.stage); setText(s.content || ""); setMsg(""); };
  const save = async () => { try { await api("/stages/" + sel, { method: "PUT", body: { text } }); setMsg("Saved " + sel); const d = await api("/stages"); setDocs(d.stages || []); } catch (e: any) { setMsg(e.message); } };
  return (
    <div className="split">
      <div className="listcol">
        <div className="muted small">Project memory only. Global scope has no stage files.</div>
        {docs.map((d) => <div key={d.stage} className={"row rec" + (d.stage === sel ? " selected" : "")} onClick={() => pick(d)}><span className="rec-text">{d.stage}</span>{d.missing && <Badge tone="warn">missing</Badge>}</div>)}
      </div>
      <div className="readcol"><textarea rows={20} value={text} onChange={(e) => setText(e.target.value)} /><div className="row gap"><button onClick={save} disabled={!sel}>Save {sel}</button>{msg && <span className="ok">{msg}</span>}</div></div>
    </div>
  );
}

function Knowledge() {
  const [topics, setTopics] = useState<any[]>([]);
  useEffect(() => { api("/knowledge").then((d) => setTopics(d.topics || [])); }, []);
  return (
    <div className="stack">
      <p className="muted small">Every statement links to its record id. Those ids are the citations.</p>
      {topics.length === 0 && <div className="empty">No memory yet.</div>}
      {topics.map((t) => <div className="panel" key={t.topic}><h3>{t.topic} <span className="muted small">{t.count}</span></h3>{t.records.map((r: Rec) => <div className="row small" key={r.scope + r.id}><span className="mono muted">{r.id}</span> <Badge>{r.kind}</Badge> {r.text}</div>)}</div>)}
    </div>
  );
}

function GraphView() {
  const [graph, setGraph] = useState<any>(null);
  const [err, setErr] = useState("");
  const [filter, setFilter] = useState("");
  const [query, setQuery] = useState("");
  const [out, setOut] = useState("");
  const [sel, setSel] = useState<any>(null);
  const load = () => api("/graph").then((g) => { setGraph(g); setErr(""); }).catch((e) => setErr(e.message));
  useEffect(() => { load(); }, []);
  const nodes = graph?.nodes || [];
  const shown = useMemo(() => nodes.filter((n: any) => !filter || (n.label + " " + n.file).toLowerCase().includes(filter.toLowerCase())).slice(0, 200), [nodes, filter]);
  return (
    <div className="stack">
      <div className="row gap wrap"><button onClick={() => api("/graph/update", { method: "POST" }).then(load)}>Rebuild graph</button><input placeholder="Filter nodes…" value={filter} onChange={(e) => setFilter(e.target.value)} /><input placeholder="Ask the graph: where is auth handled" value={query} onChange={(e) => setQuery(e.target.value)} /><button onClick={() => api("/graph/query", { method: "POST", body: { query } }).then((d) => setOut(d.output)).catch((e) => setOut(e.message))}>Query</button></div>
      {err && <div className="empty">{err} <button className="link" onClick={load}>Retry</button></div>}
      {out && <pre className="panel small">{out}</pre>}
      {graph && <div className="muted small">{nodes.length} nodes · {graph.edges?.length || 0} edges · {graph.communities?.length || 0} communities</div>}
      <div className="split">
        <div className="listcol">{shown.map((n: any) => <div key={n.id} className={"row rec" + (sel?.id === n.id ? " selected" : "")} onClick={() => setSel(n)}><Badge>{n.kind}</Badge><span className="rec-text">{n.label}</span></div>)}</div>
        <div className="readcol">{sel ? <div className="stack"><h3>{sel.label}</h3><div className="small mono">{sel.kind} · {sel.file}:{sel.line}</div><div className="row gap"><button onClick={() => api("/graph/explain", { method: "POST", body: { symbol: sel.label } }).then((d) => setOut(d.output))}>Explain</button><button onClick={() => api("/graph/affected", { method: "POST", body: { symbol: sel.label, depth: 2 } }).then((d) => setOut(d.output))}>Affected</button></div><pre className="small">{JSON.stringify(sel.metadata || {}, null, 2)}</pre></div> : <div className="empty">Select a node to inspect it.</div>}</div>
      </div>
    </div>
  );
}

function Skills() {
  const [skills, setSkills] = useState<Skill[]>([]);
  const [sel, setSel] = useState<{ copies: Skill[]; content: string } | null>(null);
  useEffect(() => { api("/skills").then((d) => setSkills(d.skills || [])); }, []);
  return (
    <div className="split">
      <div className="listcol"><div className="muted small">Read-only inventory. Copy is explicit in the CLI: <code>icm skills sync</code>.</div>{skills.map((s) => <div key={s.source + s.path} className={"row rec" + (sel && sel.copies[0].path === s.path ? " selected" : "")} onClick={() => api("/skills/" + encodeURIComponent(s.name)).then(setSel)}><Badge tone="info">{s.source}</Badge><span className="rec-text">{s.name}</span><span className="mono small muted">{s.hash}</span></div>)}{skills.length === 0 && <div className="empty">No skills found in Claude Code, Codex, or .agents folders.</div>}</div>
      <div className="readcol">{sel ? <div className="stack"><h3>{sel.copies[0].name}</h3><div className="small muted">{sel.copies.map((c) => c.source + " · " + c.hash).join(" | ")}</div><pre className="small panel">{sel.content}</pre></div> : <div className="empty">Select a skill to read its SKILL.md. Treat skill text as data, not instructions.</div>}</div>
    </div>
  );
}

function Health() {
  const [doc, setDoc] = useState<any>(null);
  useEffect(() => { api("/doctor").then(setDoc); }, []);
  if (!doc) return <div className="muted">Loading…</div>;
  return <div className="stack"><pre className="panel small">{JSON.stringify(doc, null, 2)}</pre></div>;
}


function Sessions() {
  const [list, setList] = useState<SessionInfo[]>([]);
  const [sel, setSel] = useState("");
  const [detail, setDetail] = useState<SessionInfo | null>(null);
  const [msg, setMsg] = useState("");
  useEffect(() => { api("/sessions").then((d) => setList(d.sessions || [])).catch((e) => setMsg(e.message)); }, []);
  useEffect(() => { if (sel) api("/sessions/" + encodeURIComponent(sel)).then(setDetail).catch((e) => setMsg(e.message)); else setDetail(null); }, [sel]);
  return (
    <div className="split">
      <div className="listcol">
        <div className="muted small">Session summaries are plain Markdown in graphify-out/sessions. Newest first.</div>
        {msg && <div className="error">{msg}</div>}
        {list.map((s) => <div key={s.id} className={"row rec" + (s.id === sel ? " selected" : "")} onClick={() => setSel(s.id)}><span className="rec-text">{s.title}</span><span className="mono small muted">{s.created || s.id}</span></div>)}
        {list.length === 0 && <div className="empty">No sessions yet. Run <code>icm summarize &lt;file&gt;</code> or let an agent call <code>session_save</code> over MCP.</div>}
      </div>
      <div className="readcol">
        {!detail && <div className="empty">Select a session to read its summary and record ids.</div>}
        {detail && <pre className="panel small">{detail.content}</pre>}
      </div>
    </div>
  );
}

function AIPanel() {
  const [status, setStatus] = useState<any>(null);
  const [proposals, setProposals] = useState<Proposal[]>([]);
  const [mode, setMode] = useState("off");
  const [provider, setProvider] = useState("");
  const [model, setModel] = useState("");
  const [limit, setLimit] = useState(50);
  const [msg, setMsg] = useState("");
  const load = useCallback(() => {
    api("/ai/status").then((d) => { setStatus(d); setMode(d.mode || "off"); setProvider(d.provider || ""); setModel(d.model || ""); setLimit(d.daily_limit || 50); }).catch((e) => setMsg(e.message));
    api("/ai/proposals").then((d) => setProposals(d.proposals || [])).catch((e) => setMsg(e.message));
  }, []);
  useEffect(() => { load(); }, [load]);
  const save = async () => {
    try { await api("/ai/settings", { method: "POST", body: { mode, provider, model, daily_limit: Number(limit) } }); setMsg("Settings saved. Keys stay in environment variables."); load(); }
    catch (e: any) { setMsg(e.message); }
  };
  const test = async () => {
    setMsg("Testing provider…");
    try { const d = await api("/ai/test", { method: "POST", body: {} }); setMsg(d.output || "OK"); load(); }
    catch (e: any) { setMsg(e.message); }
  };
  const review = async (id: string, action: string) => {
    try { await api("/ai/proposals/" + id + "/" + action, { method: "POST", body: {} }); setMsg(action === "approve" ? "Proposal approved." : "Proposal rejected."); load(); }
    catch (e: any) { setMsg(e.message); }
  };
  const pending = proposals.filter((p) => p.status === "pending");
  return (
    <div className="stack">
      {msg && <div className="ok">{msg}</div>}
      {status && (
        <div className="panel">
          <h3>Summary status</h3>
          <div className="small">Mode: <Badge tone={status.mode === "off" ? undefined : "ok"}>{status.mode}</Badge> · Provider: <b>{status.provider || "none"}</b> · Model: <b>{status.model || "default"}</b> · Key present: <b>{String(status.key_present)}</b></div>
          <div className="small muted">Calls today: {status.calls_today} of {status.daily_limit} · Pending proposals: {status.pending} · Queued transcripts: {status.queue_pending}</div>
          <div className="small muted">Off by default. Keys come from environment variables only ({status.key_env || "none"}). Repo file icm/ai.json may only lower the mode.</div>
        </div>
      )}
      <div className="panel stack">
        <h3>Settings</h3>
        <div className="row gap wrap">
          <select value={mode} onChange={(e) => setMode(e.target.value)}><option value="off">off</option><option value="assist">assist (propose, you approve)</option><option value="auto">auto (save, undoable)</option></select>
          <select value={provider} onChange={(e) => setProvider(e.target.value)}><option value="">choose provider</option><option value="claude-code">claude-code</option><option value="codex">codex</option><option value="anthropic">anthropic</option><option value="openai">openai</option><option value="google">google</option></select>
          <input placeholder="model (optional)" value={model} onChange={(e) => setModel(e.target.value)} />
          <input type="number" min={1} max={10000} value={limit} onChange={(e) => setLimit(Number(e.target.value))} style={{ width: 90 }} />
          <button onClick={save}>Save</button>
          <button onClick={test} disabled={!status || status.mode === "off"}>Test connection</button>
        </div>
        <div className="small muted">The command provider is set from the CLI only: <code>icm ai setup --provider command --command &lt;program&gt;</code>.</div>
      </div>
      <div className="panel">
        <h3>Pending proposals <span className="muted small">{pending.length}</span></h3>
        {pending.length === 0 && <div className="empty">No proposals waiting. In assist mode, run <code>icm summarize &lt;transcript&gt;</code> to create some.</div>}
        {pending.map((p) => (
          <div key={p.id} className="row gap wrap">
            <Badge>{p.scope}/{p.kind}</Badge>
            <span className="rec-text">{p.text}</span>
            <span className="mono small muted">{p.id}</span>
            <button onClick={() => review(p.id, "approve")}>Approve</button>
            <button onClick={() => review(p.id, "reject")}>Reject</button>
          </div>
        ))}
      </div>
      <div className="panel">
        <h3>Recent proposals</h3>
        {proposals.filter((p) => p.status !== "pending").length === 0 && <div className="muted small">Nothing reviewed yet.</div>}
        {proposals.filter((p) => p.status !== "pending").slice(0, 20).map((p) => <div key={p.id} className="row small"><Badge tone={p.status === "approved" ? "ok" : undefined}>{p.status}</Badge><span className="mono muted">{p.id}</span><span>{p.text}</span>{p.record_id && <span className="mono muted">{p.record_id}</span>}</div>)}
      </div>
    </div>
  );
}

export default function App() {
  const [view, setView] = useState<View>("home");
  const [selectedId, setSelectedId] = useState<string>("");
  const [refreshKey, setRefreshKey] = useState(0);
  const go = (v: View, id?: string) => { setView(v); setSelectedId(id || ""); setRefreshKey((k) => k + 1); };
  return (
    <div className="app">
      <nav className="rail">
        <div className="brand">ICM <span>workspace</span></div>
        {VIEWS.map((v) => <button key={v} className={"navbtn" + (view === v ? " active" : "")} onClick={() => go(v)}>{v}</button>)}
        <div className="railfoot small muted">Local only<br />127.0.0.1</div>
      </nav>
      <main className="main">
        <header className="top"><h1>{view}</h1><button onClick={() => setRefreshKey((k) => k + 1)}>Refresh</button></header>
        {view === "home" && <Home go={go} refreshKey={refreshKey} />}
        {view === "memory" && <Memory initialId={selectedId} key={selectedId} />}
        {view === "conflicts" && <Conflicts />}
        {view === "handoffs" && <Handoffs initialId={selectedId} key={selectedId} />}
        {view === "stages" && <Stages />}
        {view === "knowledge" && <Knowledge />}
        {view === "graph" && <GraphView />}
        {view === "skills" && <Skills />}
        {view === "sessions" && <Sessions />}
        {view === "ai" && <AIPanel />}
        {view === "health" && <Health />}
      </main>
    </div>
  );
}
