(function () {
  'use strict';
  var payload = JSON.parse(document.getElementById('graph-data').textContent);
  var canvas = document.getElementById('canvas');
  var ctx = canvas.getContext('2d');
  var $ = function (id) { return document.getElementById(id); };
  var fallbackPalette = ['#d98264', '#d8b16b', '#8fbc9b', '#7fb7b0', '#8fa8c8', '#c092b4', '#b9a88a', '#a6b07a', '#c98d8d', '#9aa3b2'];
  var cachedPalette = null;
  var cachedFont = null;
  var state = {
    data: normalize(payload),
    positions: {},
    selected: null,
    hovered: null,
    community: null,
    kind: null,
    query: '',
    showLabels: true,
    etag: ''
  };
  var view = { x: 0, y: 0, scale: 1 };
  var size = { w: 800, h: 600, dpr: 1 };
  var drag = { mode: null, node: null, lastX: 0, lastY: 0 };
  var dirty = true;
  var raf = 0;

  function normalize(raw) {
    raw = raw || {};
    return {
      version: raw.version || '',
      generated_at: raw.generated_at || '',
      root: raw.root || '',
      nodes: Array.isArray(raw.nodes) ? raw.nodes.map(function (n) { return Object.assign({}, n); }) : [],
      edges: Array.isArray(raw.edges) ? raw.edges.map(function (e) { return Object.assign({}, e); }) : [],
      communities: Array.isArray(raw.communities) ? raw.communities.map(function (c) { return Object.assign({}, c); }) : [],
      stats: raw.stats || {}
    };
  }

  function mapNodes() {
    var m = {};
    state.data.nodes.forEach(function (n) { m[n.id] = n; });
    return m;
  }

  function communityIndex() {
    var m = {};
    state.data.communities.forEach(function (c, i) { m[c.id] = i; });
    return m;
  }

  function getVar(name) {
    return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  }

  function getPalette() {
    if (cachedPalette) return cachedPalette;
    var out = [];
    for (var i = 0; i < fallbackPalette.length; i++) {
      out.push(getVar('--node-' + i) || fallbackPalette[i]);
    }
    cachedPalette = out;
    return out;
  }

  function bodyFont() {
    if (cachedFont) return cachedFont;
    cachedFont = getComputedStyle(document.body).fontFamily || 'system-ui, sans-serif';
    return cachedFont;
  }

  function colorFor(node, cidx, pal) {
    var idx = cidx[node.community];
    if (idx === undefined) return getVar('--ink-3') || '#8a8376';
    return pal[idx % pal.length];
  }

  function layout(data, keepPositions) {
    var nextPositions = {};
    var groups = {};
    data.nodes.forEach(function (n) {
      var key = n.community || 'unassigned';
      if (!groups[key]) groups[key] = [];
      groups[key].push(n);
    });
    var keys = Object.keys(groups).sort();
    var total = Math.max(1, data.nodes.length);
    var baseR = Math.max(130, Math.min(1100, Math.sqrt(total) * 72));
    keys.forEach(function (key, gi) {
      var members = groups[key].slice().sort(function (a, b) { return a.id < b.id ? -1 : a.id > b.id ? 1 : 0; });
      var angle = keys.length === 1 ? 0 : (gi / keys.length) * Math.PI * 2;
      var ring = keys.length === 1 ? 0 : baseR * (0.72 + 0.28 * (gi % 2));
      var cx = Math.cos(angle) * ring;
      var cy = Math.sin(angle) * ring;
      var spread = keys.length === 1 ? Math.min(460, Math.max(70, Math.sqrt(members.length) * 48)) : Math.min(240, Math.max(36, Math.sqrt(members.length) * 32));
      members.forEach(function (n, mi) {
        var old = keepPositions ? state.positions[n.id] : null;
        if (old) {
          n.x = old.x; n.y = old.y;
        } else {
          var a = mi * 2.399963229728653;
          var r = spread * Math.sqrt((mi + 0.5) / Math.max(1, members.length));
          n.x = cx + Math.cos(a) * r;
          n.y = cy + Math.sin(a) * r;
        }
        nextPositions[n.id] = { x: n.x, y: n.y };
      });
    });
    var degree = {};
    data.edges.forEach(function (e) {
      degree[e.source] = (degree[e.source] || 0) + 1;
      degree[e.target] = (degree[e.target] || 0) + 1;
    });
    data.nodes.forEach(function (n) {
      n.degree = degree[n.id] || 0;
      n.r = 4.2 + Math.min(10.5, Math.sqrt(n.degree) * 1.75);
    });
    state.positions = nextPositions;
  }

  function bounds(nodes) {
    if (!nodes.length) return { minX: -100, minY: -100, maxX: 100, maxY: 100 };
    var minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    nodes.forEach(function (n) {
      minX = Math.min(minX, n.x - n.r); minY = Math.min(minY, n.y - n.r);
      maxX = Math.max(maxX, n.x + n.r); maxY = Math.max(maxY, n.y + n.r);
    });
    return { minX: minX, minY: minY, maxX: maxX, maxY: maxY };
  }

  function fit(nodes) {
    var target = nodes || state.data.nodes;
    if (!target.length) { view = { x: 0, y: 0, scale: 1 }; dirty = true; return; }
    var b = bounds(target);
    var dx = Math.max(40, b.maxX - b.minX), dy = Math.max(40, b.maxY - b.minY);
    var pad = 56;
    view.scale = Math.max(0.16, Math.min(2.4, Math.min((size.w - pad * 2) / dx, (size.h - pad * 2) / dy)));
    view.x = -(b.minX + b.maxX) / 2;
    view.y = -(b.minY + b.maxY) / 2;
    dirty = true;
  }

  function screen(n) {
    return { x: size.w / 2 + (n.x + view.x) * view.scale, y: size.h / 2 + (n.y + view.y) * view.scale };
  }

  function resize() {
    var rect = canvas.getBoundingClientRect();
    size.w = Math.max(1, rect.width);
    size.h = Math.max(1, rect.height);
    size.dpr = window.devicePixelRatio || 1;
    canvas.width = Math.round(size.w * size.dpr);
    canvas.height = Math.round(size.h * size.dpr);
    ctx.setTransform(size.dpr, 0, 0, size.dpr, 0, 0);
    dirty = true;
  }

  function matchesText(n, q) {
    if (!q) return true;
    var hay = (n.label || '') + ' ' + (n.id || '') + ' ' + (n.file || '') + ' ' + (n.kind || '') + ' ' + (n.summary || '');
    return hay.toLowerCase().indexOf(q) !== -1;
  }

  function filterState() {
    var q = state.query.trim().toLowerCase();
    var base = {};
    var matched = {};
    state.data.nodes.forEach(function (n) {
      if (state.community && n.community !== state.community) return;
      if (state.kind && n.kind !== state.kind) return;
      base[n.id] = true;
      if (matchesText(n, q)) matched[n.id] = true;
    });
    var visible = {};
    if (!q) {
      Object.keys(base).forEach(function (id) { visible[id] = true; });
    } else {
      Object.keys(matched).forEach(function (id) { visible[id] = true; });
      state.data.edges.forEach(function (e) {
        if (matched[e.source] && base[e.target]) visible[e.target] = true;
        if (matched[e.target] && base[e.source]) visible[e.source] = true;
      });
    }
    return { visible: visible, matched: matched, hasQuery: !!q };
  }

  function focusSet() {
    var focus = state.selected || state.hovered;
    if (!focus) return null;
    var set = {};
    set[focus] = true;
    state.data.edges.forEach(function (e) {
      if (e.source === focus) set[e.target] = true;
      if (e.target === focus) set[e.source] = true;
    });
    return set;
  }

  function drawArrow(p1, p2, color) {
    var dx = p2.x - p1.x, dy = p2.y - p1.y;
    var len = Math.sqrt(dx * dx + dy * dy);
    if (len < 24) return;
    var ux = dx / len, uy = dy / len;
    var tx = p2.x - ux * 8, ty = p2.y - uy * 8;
    ctx.beginPath();
    ctx.moveTo(tx, ty);
    ctx.lineTo(tx - ux * 6 - uy * 3, ty - uy * 6 + ux * 3);
    ctx.lineTo(tx - ux * 6 + uy * 3, ty - uy * 6 - ux * 3);
    ctx.closePath();
    ctx.fillStyle = color;
    ctx.fill();
  }

  function draw() {
    raf = 0;
    if (!dirty) return;
    dirty = false;
    ctx.clearRect(0, 0, size.w, size.h);
    var nodes = state.data.nodes;
    var byId = mapNodes();
    var cidx = communityIndex();
    var filters = filterState();
    var focus = focusSet();
    var visibleIds = Object.keys(filters.visible);
    $('empty').classList.toggle('show', nodes.length > 0 && visibleIds.length === 0);

    var visibleEdges = [];
    state.data.edges.forEach(function (e) {
      if (!filters.visible[e.source] || !filters.visible[e.target]) return;
      visibleEdges.push(e);
    });

    var pal = getPalette();
    var edgeColor = getVar('--edge');
    var edgeActive = getVar('--edge-active');
    var textColor = getVar('--ink');
    visibleEdges.forEach(function (e) {
      var a = byId[e.source], b = byId[e.target];
      if (!a || !b) return;
      var p1 = screen(a), p2 = screen(b);
      var active = state.selected && (e.source === state.selected || e.target === state.selected);
      var soft = focus && !(focus[e.source] && focus[e.target]);
      ctx.beginPath();
      ctx.moveTo(p1.x, p1.y);
      ctx.lineTo(p2.x, p2.y);
      ctx.strokeStyle = active ? edgeActive : edgeColor;
      ctx.globalAlpha = soft ? 0.22 : 1;
      ctx.lineWidth = active ? 1.8 : 1;
      ctx.stroke();
      if (active) drawArrow(p1, p2, edgeActive);
    });
    ctx.globalAlpha = 1;

    var labelBudget = Math.max(6, Math.min(28, Math.floor(11000 / Math.max(1, visibleIds.length))));
    var matchedCount = 0;
    Object.keys(filters.matched).forEach(function (id) { if (filters.visible[id]) matchedCount++; });
    var allowMatchedLabels = view.scale >= 0.55 || matchedCount <= 25;
    var topLabels = {};
    nodes.slice().sort(function (a, b) { return b.degree - a.degree; }).slice(0, labelBudget).forEach(function (n) { topLabels[n.id] = true; });
    var labelThreshold = view.scale > 1.55;

    nodes.forEach(function (n) {
      if (!filters.visible[n.id]) return;
      var p = screen(n);
      if (p.x < -30 || p.y < -30 || p.x > size.w + 30 || p.y > size.h + 30) return;
      var isSelected = state.selected === n.id;
      var isHovered = state.hovered === n.id;
      var isMatched = filters.hasQuery && filters.matched[n.id];
      var dim = focus && !focus[n.id] && !isSelected && !isHovered;
      var r = Math.max(3.4, n.r * Math.min(1.45, Math.max(0.7, view.scale)));
      ctx.globalAlpha = dim ? 0.2 : 1;
      ctx.beginPath();
      ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
      ctx.fillStyle = colorFor(n, cidx, pal);
      ctx.fill();
      if (isSelected || isHovered || isMatched) {
        ctx.lineWidth = isSelected ? 2.2 : 1.4;
        ctx.strokeStyle = textColor;
        ctx.stroke();
      }
      ctx.globalAlpha = 1;
      if (state.showLabels && (isSelected || isHovered || (isMatched && allowMatchedLabels) || ((labelThreshold || view.scale >= 0.55) && topLabels[n.id]))) {
        ctx.font = (isSelected || isHovered ? '600 ' : '') + '11px ' + bodyFont();
        ctx.fillStyle = textColor;
        var label = String(n.label || n.id);
        if (label.length > 34) label = label.slice(0, 32) + '…';
        ctx.fillText(label, p.x + r + 5, p.y + 3.5);
      }
    });
    $('zoomLabel').textContent = Math.round(view.scale * 100) + '%';
  }

  function schedule() {
    dirty = true;
    if (!raf) raf = requestAnimationFrame(draw);
  }

  function pick(evt) {
    var rect = canvas.getBoundingClientRect();
    var mx = evt.clientX - rect.left, my = evt.clientY - rect.top;
    for (var i = state.data.nodes.length - 1; i >= 0; i--) {
      var n = state.data.nodes[i];
      var p = screen(n);
      var r = Math.max(8, n.r * Math.min(1.45, Math.max(0.7, view.scale))) + 4;
      if ((mx - p.x) * (mx - p.x) + (my - p.y) * (my - p.y) <= r * r) return n;
    }
    return null;
  }

  function select(id) {
    state.selected = id || null;
    renderInspector();
    schedule();
  }

  function renderStats() {
    var s = state.data.stats || {};
    $('statFiles').textContent = s.files != null ? s.files : '0';
    $('statNodes').textContent = s.nodes != null ? s.nodes : state.data.nodes.length;
    $('statEdges').textContent = s.edges != null ? s.edges : state.data.edges.length;
    $('statCommunities').textContent = s.communities != null ? s.communities : state.data.communities.length;
    var root = state.data.root || '';
    $('projectName').textContent = root || 'local knowledge graph';
    $('projectName').title = root;
    var updated = state.data.generated_at ? 'Updated ' + state.data.generated_at : 'Local graph';
    $('meta').textContent = updated + (state.data.version ? ' · schema ' + state.data.version : '');
  }

  function renderCommunities() {
    var host = $('communities');
    host.textContent = '';
    var cidx = communityIndex();
    var pal = getPalette();
    var list = state.data.communities.slice().sort(function (a, b) { return (b.size || 0) - (a.size || 0); });
    if (!list.length) {
      var none = document.createElement('div');
      none.className = 'detail-empty';
      none.textContent = 'No communities computed.';
      host.appendChild(none);
      return;
    }
    list.forEach(function (c) {
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'community-btn' + (state.community === c.id ? ' active' : '');
      var dot = document.createElement('span');
      dot.className = 'community-dot';
      dot.style.background = pal[(cidx[c.id] || 0) % pal.length];
      var name = document.createElement('span');
      name.className = 'community-name';
      name.textContent = c.label || c.id;
      name.title = c.label || c.id;
      var count = document.createElement('span');
      count.className = 'count';
      count.textContent = c.size || 0;
      b.appendChild(dot); b.appendChild(name); b.appendChild(count);
      b.addEventListener('click', function () {
        state.community = state.community === c.id ? null : c.id;
        renderCommunities();
        schedule();
      });
      host.appendChild(b);
    });
  }

  function renderKinds() {
    var host = $('kinds');
    host.textContent = '';
    var counts = {};
    state.data.nodes.forEach(function (n) { var k = n.kind || 'other'; counts[k] = (counts[k] || 0) + 1; });
    var keys = Object.keys(counts).sort(function (a, b) { return counts[b] - counts[a] || (a < b ? -1 : 1); });
    if (!keys.length) return;
    var pal = getPalette();
    keys.forEach(function (k, i) {
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'kind-btn' + (state.kind === k ? ' active' : '');
      var dot = document.createElement('span');
      dot.className = 'kind-dot';
      dot.style.background = pal[i % pal.length];
      var name = document.createElement('span');
      name.className = 'kind-name';
      name.textContent = k;
      var count = document.createElement('span');
      count.className = 'count';
      count.textContent = counts[k];
      b.appendChild(dot); b.appendChild(name); b.appendChild(count);
      b.addEventListener('click', function () {
        state.kind = state.kind === k ? null : k;
        renderKinds();
        schedule();
      });
      host.appendChild(b);
    });
  }

  function renderInspector() {
    var host = $('details');
    host.textContent = '';
    $('inspector').classList.toggle('open', !!state.selected);
    $('closeInspector').style.display = state.selected ? '' : 'none';
    if (!state.selected) {
      host.className = 'detail-empty';
      host.textContent = 'Select a node to see its details and connections.';
      return;
    }
    var byId = mapNodes();
    var n = byId[state.selected];
    if (!n) {
      state.selected = null;
      host.className = 'detail-empty';
      host.textContent = 'Select a node to see its details and connections.';
      return;
    }
    host.className = '';
    var title = document.createElement('h3');
    title.className = 'detail-title';
    title.textContent = n.label || n.id;
    host.appendChild(title);
    var badges = document.createElement('div');
    badges.className = 'badges';
    var kind = document.createElement('span');
    kind.className = 'badge';
    kind.textContent = n.kind || 'node';
    badges.appendChild(kind);
    if (n.community) {
      var comm = document.createElement('span');
      comm.className = 'badge';
      comm.textContent = n.community;
      badges.appendChild(comm);
    }
    if (n.source) {
      var src = document.createElement('span');
      src.className = 'badge';
      src.textContent = n.source;
      badges.appendChild(src);
    }
    host.appendChild(badges);
    if (n.summary) {
      var summary = document.createElement('div');
      summary.className = 'detail-summary';
      summary.textContent = n.summary;
      host.appendChild(summary);
    }
    if (n.file) {
      var loc = document.createElement('div');
      loc.className = 'detail-row';
      var ll = document.createElement('span'); ll.className = 'detail-label'; ll.textContent = 'Location';
      var lv = document.createElement('code'); lv.className = 'detail-value'; lv.textContent = n.file + (n.line ? ':' + n.line : '');
      loc.appendChild(ll); loc.appendChild(lv); host.appendChild(loc);
    }
    var idRow = document.createElement('div');
    idRow.className = 'detail-row';
    var il = document.createElement('span'); il.className = 'detail-label'; il.textContent = 'Node ID';
    var iv = document.createElement('code'); iv.className = 'detail-value'; iv.textContent = n.id;
    idRow.appendChild(il); idRow.appendChild(iv); host.appendChild(idRow);

    var out = [], inc = [];
    state.data.edges.forEach(function (e) {
      if (e.source === n.id) out.push({ edge: e, other: e.target, dir: 'out' });
      if (e.target === n.id) inc.push({ edge: e, other: e.source, dir: 'in' });
    });
    function appendRelations(label, items) {
      var head = document.createElement('div');
      head.className = 'conn-head';
      head.textContent = label + ' (' + items.length + ')';
      host.appendChild(head);
      if (!items.length) {
        var none = document.createElement('div');
        none.className = 'detail-empty';
        none.textContent = 'None';
        host.appendChild(none);
        return;
      }
      var list = document.createElement('div');
      list.className = 'rel-list';
      items.slice(0, 80).forEach(function (it) {
        var other = byId[it.other];
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'rel-btn';
        var top = document.createElement('span');
        top.className = 'rel-top';
        var rel = document.createElement('span');
        rel.className = 'rel-name';
        rel.textContent = (it.dir === 'out' ? '→ ' : '← ') + it.edge.relation;
        top.appendChild(rel);
        if (it.edge.confidence) {
          var conf = document.createElement('span');
          conf.textContent = it.edge.confidence;
          top.appendChild(conf);
        }
        var lab = document.createElement('span');
        lab.className = 'rel-label';
        lab.textContent = other ? (other.label || other.id) : it.other;
        b.appendChild(top); b.appendChild(lab);
        b.addEventListener('click', function () { if (other) select(other.id); });
        list.appendChild(b);
      });
      host.appendChild(list);
    }
    appendRelations('Outgoing', out);
    appendRelations('Incoming', inc);
  }

  function applyGraph(raw, keepPositions) {
    var next = normalize(raw);
    state.data = next;
    layout(next, keepPositions);
    if (state.selected && !mapNodes()[state.selected]) state.selected = null;
    if (state.community) {
      var exists = next.communities.some(function (c) { return c.id === state.community; });
      if (!exists) state.community = null;
    }
    renderStats();
    renderCommunities();
    renderKinds();
    renderInspector();
    if (!keepPositions) fit();
    schedule();
  }

  function setLive(text, cls, title) {
    var el = $('live');
    el.classList.remove('is-live', 'is-error');
    if (cls) el.classList.add(cls);
    $('liveText').textContent = text;
    el.title = title || text;
  }

  function pollGraph() {
    var headers = {};
    if (state.etag) headers['If-None-Match'] = state.etag;
    fetch('/api/graph', { cache: 'no-store', headers: headers })
      .then(function (res) {
        if (res.status === 304) { setLive('Live', 'is-live', 'Connected to the local graph server'); return null; }
        if (!res.ok) throw new Error('graph request failed');
        state.etag = res.headers.get('ETag') || state.etag;
        return res.json();
      })
      .then(function (data) {
        if (!data) return;
        var changed = data.generated_at !== state.data.generated_at ||
          (data.nodes || []).length !== state.data.nodes.length ||
          (data.edges || []).length !== state.data.edges.length;
        if (changed) applyGraph(data, true);
        setLive('Live', 'is-live', 'Connected to the local graph server');
      })
      .catch(function () {
        setLive('Offline', 'is-error', 'Cannot reach the local graph server; showing the last loaded graph');
      });
  }

  function zoomAt(cx, cy, factor) {
    var worldX = (cx - size.w / 2) / view.scale - view.x;
    var worldY = (cy - size.h / 2) / view.scale - view.y;
    view.scale = Math.max(0.12, Math.min(6, view.scale * factor));
    view.x = (cx - size.w / 2) / view.scale - worldX;
    view.y = (cy - size.h / 2) / view.scale - worldY;
    schedule();
  }

  canvas.addEventListener('pointerdown', function (evt) {
    var n = pick(evt);
    canvas.setPointerCapture(evt.pointerId);
    if (n) {
      drag.mode = 'node'; drag.node = n;
      select(n.id);
    } else {
      drag.mode = 'pan';
      drag.lastX = evt.clientX; drag.lastY = evt.clientY;
    }
    canvas.classList.add('is-dragging');
  });
  canvas.addEventListener('pointermove', function (evt) {
    if (drag.mode === 'node' && drag.node) {
      drag.node.x += evt.movementX / view.scale;
      drag.node.y += evt.movementY / view.scale;
      state.positions[drag.node.id] = { x: drag.node.x, y: drag.node.y };
      schedule();
      return;
    }
    if (drag.mode === 'pan') {
      view.x += (evt.clientX - drag.lastX) / view.scale;
      view.y += (evt.clientY - drag.lastY) / view.scale;
      drag.lastX = evt.clientX; drag.lastY = evt.clientY;
      schedule();
      return;
    }
    var hit = pick(evt);
    var id = hit ? hit.id : null;
    if (id !== state.hovered) {
      state.hovered = id;
      canvas.style.cursor = hit ? 'pointer' : 'grab';
      schedule();
    }
  });
  function endDrag(evt) {
    if (drag.mode) {
      try { canvas.releasePointerCapture(evt.pointerId); } catch (e) {}
    }
    drag.mode = null; drag.node = null;
    canvas.classList.remove('is-dragging');
  }
  canvas.addEventListener('pointerup', endDrag);
  canvas.addEventListener('pointercancel', endDrag);
  canvas.addEventListener('wheel', function (evt) {
    evt.preventDefault();
    var rect = canvas.getBoundingClientRect();
    zoomAt(evt.clientX - rect.left, evt.clientY - rect.top, evt.deltaY < 0 ? 1.12 : 0.89);
  }, { passive: false });

  // Theme controller. Priority: VS Code host theme, live iframe message/query,
  // then the saved choice (auto / light / dark). Auto follows the system.
  var root = document.documentElement;
  var savedMode = 'auto';
  try {
    var stored = localStorage.getItem('icm-graph-theme');
    if (stored === 'light' || stored === 'dark' || stored === 'auto') savedMode = stored;
  } catch (e) {}
  var hostTheme = null;
  var snapshotMode = false;
  try {
    var params = new URLSearchParams(location.search);
    snapshotMode = params.get('snapshot') === '1';
    if (params.get('host') === 'vscode') {
      var qt = params.get('theme');
      if (qt === 'light' || qt === 'dark') hostTheme = qt;
    }
  } catch (e) {}
  var media = window.matchMedia ? window.matchMedia('(prefers-color-scheme: dark)') : null;
  var appliedKey = '';
  var appliedTheme = '';

  function detectBodyTheme() {
    var cl = document.body.classList;
    if (cl.contains('vscode-light') || cl.contains('vscode-high-contrast-light')) return 'light';
    if (cl.contains('vscode-dark') || cl.contains('vscode-high-contrast')) return 'dark';
    return null;
  }

  function isVsCodeHost() {
    return !!(hostTheme || detectBodyTheme());
  }

  function currentTheme() {
    var host = hostTheme || detectBodyTheme();
    if (host) return host;
    if (savedMode === 'light' || savedMode === 'dark') return savedMode;
    return media && media.matches ? 'dark' : 'light';
  }

  function modeLabel() {
    if (isVsCodeHost()) return currentTheme() === 'dark' ? 'Dark (follows editor)' : 'Light (follows editor)';
    if (savedMode === 'auto') return 'Auto (system)';
    return savedMode === 'dark' ? 'Dark' : 'Light';
  }

  function applyTheme(force) {
    var theme = currentTheme();
    var host = isVsCodeHost();
    var mode = host ? currentTheme() : savedMode;
    var key = theme + '|' + (host ? 'vscode' : 'local') + '|' + mode;
    if (!force && key === appliedKey) return;
    appliedKey = key;
    root.setAttribute('data-theme', theme);
    if (host) root.setAttribute('data-host', 'vscode');
    else root.removeAttribute('data-host');
    root.setAttribute('data-theme-mode', mode);
    var btn = $('theme');
    if (btn) {
      var label = modeLabel();
      btn.title = 'Theme: ' + label;
      btn.setAttribute('aria-label', 'Theme: ' + label + '. Click to change.');
    }
    if (theme !== appliedTheme) {
      appliedTheme = theme;
      cachedPalette = null;
      cachedFont = null;
      renderCommunities();
      renderKinds();
      schedule();
    }
  }

  window.addEventListener('message', function (evt) {
    var data = evt && evt.data;
    if (data && data.type === 'icm-theme' && (data.theme === 'light' || data.theme === 'dark')) {
      hostTheme = data.theme;
      applyTheme();
    }
  });
  if (window.MutationObserver) {
    new MutationObserver(function () {
      if (!hostTheme) applyTheme();
    }).observe(document.body, { attributes: true, attributeFilter: ['class'] });
  }
  if (media) {
    var onScheme = function () {
      if (savedMode === 'auto' && !isVsCodeHost()) applyTheme();
    };
    if (media.addEventListener) media.addEventListener('change', onScheme);
    else if (media.addListener) media.addListener(onScheme);
  }

  $('search').addEventListener('input', function (evt) { state.query = evt.target.value; schedule(); });
  $('allCommunities').addEventListener('click', function () { state.community = null; renderCommunities(); schedule(); });
  $('allKinds').addEventListener('click', function () { state.kind = null; renderKinds(); schedule(); });
  $('fit').addEventListener('click', function () { fit(); schedule(); });
  $('relayout').addEventListener('click', function () { layout(state.data, false); fit(); renderInspector(); schedule(); });
  $('toggleLabels').addEventListener('click', function (evt) {
    state.showLabels = !state.showLabels;
    evt.currentTarget.classList.toggle('active', state.showLabels);
    evt.currentTarget.setAttribute('aria-pressed', state.showLabels ? 'true' : 'false');
    schedule();
  });
  $('zoomIn').addEventListener('click', function () { zoomAt(size.w / 2, size.h / 2, 1.18); });
  $('zoomOut').addEventListener('click', function () { zoomAt(size.w / 2, size.h / 2, 0.85); });
  $('closeInspector').addEventListener('click', function () { select(null); });
  $('theme').addEventListener('click', function () {
    // In VS Code the graph follows the editor theme; the button is hidden.
    if (isVsCodeHost()) return;
    savedMode = savedMode === 'auto' ? 'light' : savedMode === 'light' ? 'dark' : 'auto';
    try { localStorage.setItem('icm-graph-theme', savedMode); } catch (e) {}
    applyTheme();
  });
  window.addEventListener('keydown', function (evt) {
    var tag = (evt.target && evt.target.tagName) || '';
    var typing = tag === 'INPUT' || tag === 'TEXTAREA';
    if (evt.key === '/' && !typing) {
      evt.preventDefault();
      $('search').focus();
    } else if (evt.key === 'Escape') {
      if (typing) { $('search').blur(); }
      state.query = ''; $('search').value = '';
      select(null); schedule();
    } else if ((evt.key === 'f' || evt.key === 'F') && !typing) {
      fit(); schedule();
    }
  });
  window.addEventListener('resize', function () { resize(); schedule(); });
  if (window.ResizeObserver) {
    new ResizeObserver(function () { resize(); schedule(); }).observe(canvas);
  }

  resize();
  applyGraph(payload, false);
  applyTheme();
  if (!snapshotMode && (location.protocol === 'http:' || location.protocol === 'https:')) {
    setLive('Live', 'is-live', 'Connected to the local graph server');
    setInterval(pollGraph, 2000);
  } else {
    setLive('Snapshot', '', 'Static graph snapshot');
  }
})();
