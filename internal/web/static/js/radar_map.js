// hf-pulse Interactive Radar Map Canvas Engine (Zero-npm, Air-gapped)
// Renders simplified world landmasses, real-time solar greyline terminator,
// antimeridian-safe great-circle arcs, LOD grid density, SDR nodes, and
// delegates detail drawers to server-rendered HTMX partials.
(function () {
  'use strict';

  const canvas = document.getElementById('radarCanvas');
  if (!canvas) return;
  const ctx = canvas.getContext('2d');

  // Simplified world landmass polygons [lon, lat] for offline zero-CDN rendering.
  const LANDMASSES = [
    // North America
    [[-168,66],[-162,70],[-140,70],[-125,70],[-95,72],[-82,66],[-64,60],[-53,47],[-67,44],[-76,35],[-81,25],[-83,30],[-97,26],[-97,19],[-87,21],[-83,10],[-78,8],[-85,10],[-92,15],[-105,20],[-112,28],[-117,32],[-124,40],[-125,49],[-136,57],[-152,60],[-165,61],[-168,66]],
    // Greenland
    [[-52,60],[-42,60],[-20,70],[-18,81],[-45,83],[-70,77],[-58,68],[-52,60]],
    // South America
    [[-80,9],[-70,12],[-60,8],[-50,0],[-35,-6],[-38,-14],[-42,-23],[-53,-34],[-65,-42],[-68,-55],[-74,-52],[-73,-38],[-71,-18],[-81,-5],[-80,9]],
    // Europe
    [[-10,36],[-9,43],[-2,43],[-4,48],[2,51],[8,54],[10,58],[5,61],[15,69],[28,71],[42,67],[55,68],[60,60],[50,50],[40,47],[30,46],[26,41],[22,37],[16,38],[12,44],[5,43],[-5,36],[-10,36]],
    // UK & Ireland
    [[-6,50],[2,51],[0,55],[-3,59],[-6,57],[-6,50]],
    // Africa
    [[-17,15],[-12,28],[-5,36],[10,37],[25,32],[33,31],[43,12],[51,11],[41,-2],[40,-15],[33,-26],[20,-35],[15,-26],[12,-6],[9,4],[-8,5],[-17,15]],
    // Asia
    [[27,41],[40,42],[50,40],[55,25],[60,22],[68,24],[77,8],[82,16],[89,22],[98,16],[104,2],[109,12],[109,21],[121,25],[122,31],[120,38],[129,35],[130,42],[141,46],[142,54],[156,51],[163,60],[178,66],[160,70],[125,73],[100,77],[72,72],[60,68],[60,55],[48,46],[38,45],[27,41]],
    // Japan
    [[130,31],[133,34],[137,35],[140,36],[141,41],[145,44],[141,45],[139,39],[135,36],[131,34],[130,31]],
    // Indonesia / Philippines
    [[96,5],[105,-6],[115,-8],[127,-8],[126,2],[118,5],[108,2],[96,5]],
    [[120,18],[126,10],[124,6],[120,14],[120,18]],
    // Australia
    [[114,-22],[122,-17],[131,-12],[136,-12],[142,-11],[146,-19],[153,-28],[150,-37],[140,-38],[131,-32],[115,-34],[114,-22]],
    // New Zealand
    [[173,-35],[178,-38],[172,-44],[167,-46],[170,-41],[173,-35]]
  ];

  const state = {
    window: '15m',
    zoom: 3,
    band: '',
    mode: '',
    paths: [],
    density: [],
    nodes: [],
    meta: { degraded: false, source_ages: {} },
    offsetX: 0,
    offsetY: 0,
    scale: 1,
    dragging: false,
    dragMoved: false,
    lastX: 0,
    lastY: 0
  };

  function clampViewport() {
    const w = canvas.width * state.scale;
    const h = canvas.height * state.scale;
    const minX = canvas.width - w;
    const minY = canvas.height - h;
    state.offsetX = Math.min(0, Math.max(minX, state.offsetX));
    state.offsetY = Math.min(0, Math.max(minY, state.offsetY));
  }

  function resize() {
    canvas.width = window.innerWidth;
    canvas.height = window.innerHeight;
    clampViewport();
    render();
  }
  window.addEventListener('resize', resize);

  function project(lat, lon) {
    const w = canvas.width * state.scale;
    const h = canvas.height * state.scale;
    const x = ((lon + 180) / 360) * w + state.offsetX;
    const y = ((90 - lat) / 180) * h + state.offsetY;
    return [x, y];
  }

  function unproject(x, y) {
    const w = canvas.width * state.scale;
    const h = canvas.height * state.scale;
    const lon = ((x - state.offsetX) / w) * 360 - 180;
    const lat = 90 - ((y - state.offsetY) / h) * 180;
    return [Math.max(-89.9, Math.min(89.9, lat)), Math.max(-180, Math.min(180, lon))];
  }

  function currentBBox() {
    const [maxLat, minLon] = unproject(0, 0);
    const [minLat, maxLon] = unproject(canvas.width, canvas.height);
    return `${minLon.toFixed(2)},${minLat.toFixed(2)},${maxLon.toFixed(2)},${maxLat.toFixed(2)}`;
  }

  function snrColor(snr, alpha) {
    if (snr >= 0) return `rgba(52, 211, 153, ${alpha})`;
    if (snr >= -12) return `rgba(56, 189, 248, ${alpha})`;
    return `rgba(245, 158, 11, ${alpha})`;
  }

  function drawLandmasses() {
    ctx.fillStyle = '#12243b';
    ctx.strokeStyle = 'rgba(96, 165, 250, 0.32)';
    ctx.lineWidth = 1;
    for (const poly of LANDMASSES) {
      ctx.beginPath();
      poly.forEach(([lon, lat], idx) => {
        const [x, y] = project(lat, lon);
        if (idx === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
      });
      ctx.closePath();
      ctx.fill();
      ctx.stroke();
    }
  }

  function drawSolarTerminator() {
    const now = new Date();
    const start = new Date(Date.UTC(now.getUTCFullYear(), 0, 0));
    const dayOfYear = Math.floor((now - start) / 86400000);
    const declRad = (23.44 * Math.PI / 180) * Math.sin(2 * Math.PI * (dayOfYear - 81) / 365);
    const utcHours = now.getUTCHours() + now.getUTCMinutes() / 60;
    const subSolarLon = (12 - utcHours) * 15;

    ctx.save();
    ctx.fillStyle = 'rgba(2, 6, 15, 0.36)';
    ctx.beginPath();
    let started = false;
    for (let lon = -180; lon <= 180; lon += 4) {
      const ha = (lon - subSolarLon) * Math.PI / 180;
      const latRad = Math.atan(-Math.cos(ha) / Math.tan(declRad || 0.001));
      const lat = latRad * 180 / Math.PI;
      const [x, y] = project(lat, lon);
      if (!started) { ctx.moveTo(x, y); started = true; } else { ctx.lineTo(x, y); }
    }
    const nightPoleLat = declRad >= 0 ? -90 : 90;
    const [rx, ry] = project(nightPoleLat, 180);
    const [lx, ly] = project(nightPoleLat, -180);
    ctx.lineTo(rx, ry);
    ctx.lineTo(lx, ly);
    ctx.closePath();
    ctx.fill();
    ctx.restore();
  }

  function isChecked(id) {
    const el = document.getElementById(id);
    return el ? el.checked : true;
  }

  function render() {
    ctx.fillStyle = '#071324';
    ctx.fillRect(0, 0, canvas.width, canvas.height);

    drawLandmasses();

    // Graticule
    ctx.strokeStyle = 'rgba(82, 160, 235, 0.10)';
    ctx.lineWidth = 1;
    for (let lon = -180; lon <= 180; lon += 30) {
      const [x1, y1] = project(85, lon);
      const [x2, y2] = project(-85, lon);
      ctx.beginPath(); ctx.moveTo(x1, y1); ctx.lineTo(x2, y2); ctx.stroke();
    }
    for (let lat = -60; lat <= 60; lat += 30) {
      const [x1, y1] = project(lat, -180);
      const [x2, y2] = project(lat, 180);
      ctx.beginPath(); ctx.moveTo(x1, y1); ctx.lineTo(x2, y2); ctx.stroke();
    }

    if (isChecked('layerTerminator')) {
      drawSolarTerminator();
    }

    // Spots / Density
    if (isChecked('layerDensity')) {
      for (const cell of state.density) {
        const [x, y] = project(cell.lat, cell.lon);
        const r = Math.min(28, 6 + Math.sqrt(cell.count) * 3.5);
        ctx.fillStyle = 'rgba(56, 189, 248, 0.22)';
        ctx.beginPath(); ctx.arc(x, y, r, 0, Math.PI * 2); ctx.fill();
      }
    }

    // Great-circle Paths (already split across +/-180 by server)
    const showPaths = isChecked('layerPaths');
    const showLocal = isChecked('layerLocal');
    for (const p of state.paths) {
      if (p.local_presence && !showLocal) continue;
      if (!p.local_presence && !showPaths) continue;

      const alpha = Math.max(0.22, p.freshness_alpha || 0.85);
      ctx.strokeStyle = p.local_presence ? `rgba(167, 139, 250, ${alpha})` : snrColor(p.max_snr, alpha);
      ctx.lineWidth = Math.min(4.5, 1.2 + Math.log2(1 + p.count));
      ctx.setLineDash(p.local_presence ? [6, 5] : []);

      for (const seg of (p.arc_points || [])) {
        if (seg.length < 2) continue;
        ctx.beginPath();
        seg.forEach((pt, idx) => {
          const [x, y] = project(pt.lat, pt.lon);
          if (idx === 0) ctx.moveTo(x, y); else ctx.lineTo(x, y);
        });
        ctx.stroke();
      }
      ctx.setLineDash([]);
    }

    // SDR Nodes
    if (isChecked('layerNodes')) {
      for (const n of state.nodes) {
        const [x, y] = project(n.lat, n.lon);
        ctx.fillStyle = n.online ? '#a78bfa' : '#f87171';
        ctx.strokeStyle = '#050c17';
        ctx.lineWidth = 1.5;
        ctx.beginPath();
        ctx.moveTo(x, y - 7); ctx.lineTo(x + 7, y); ctx.lineTo(x, y + 7); ctx.lineTo(x - 7, y);
        ctx.closePath();
        ctx.fill();
        ctx.stroke();
      }
    }
  }

  async function refreshMapData() {
    const params = new URLSearchParams({
      window: state.window,
      zoom: String(state.zoom),
      band: state.band,
      mode: state.mode
    });
    if (state.scale > 1.05) {
      params.set('bbox', currentBBox());
    }
    try {
      const [pathsRes, nodesRes] = await Promise.all([
        fetch('/v1/map/paths?' + params.toString()),
        fetch('/v1/map/nodes')
      ]);
      const pathsData = await pathsRes.json();
      const nodesData = await nodesRes.json();

      state.paths = pathsData.paths || [];
      state.density = pathsData.density || [];
      state.nodes = nodesData.nodes || [];
      state.meta = { degraded: pathsData.degraded, source_ages: pathsData.source_ages || {} };

      const countEl = document.getElementById('pathCountBadge');
      if (countEl) {
        countEl.textContent = `${state.paths.length} paths · z${state.zoom}`;
      }
      render();
    } catch (_err) {
      // UI stays interactive even when upstream API is unreachable (UI-MAP-05).
      const banner = document.getElementById('degradedBanner');
      if (banner) banner.classList.remove('hidden');
    }
  }

  function openDrawerWithHTMX(url) {
    const drawer = document.getElementById('detailDrawer');
    if (drawer) drawer.classList.add('open');
    if (window.htmx) {
      window.htmx.ajax('GET', url, { target: '#drawerContent', swap: 'innerHTML' });
    }
  }

  // Pan & Wheel Zoom
  canvas.addEventListener('mousedown', (e) => {
    state.dragging = true;
    state.dragMoved = false;
    state.lastX = e.clientX;
    state.lastY = e.clientY;
  });

  window.addEventListener('mousemove', (e) => {
    if (!state.dragging) return;
    const dx = e.clientX - state.lastX;
    const dy = e.clientY - state.lastY;
    if (Math.abs(dx) > 3 || Math.abs(dy) > 3) state.dragMoved = true;
    state.offsetX += dx;
    state.offsetY += dy;
    state.lastX = e.clientX;
    state.lastY = e.clientY;
    clampViewport();
    render();
  });

  window.addEventListener('mouseup', () => {
    if (state.dragging && state.dragMoved) {
      refreshMapData();
    }
    state.dragging = false;
  });

  canvas.addEventListener('wheel', (e) => {
    e.preventDefault();
    const factor = e.deltaY < 0 ? 1.2 : 0.85;
    const nextScale = Math.max(1, Math.min(6, state.scale * factor));
    if (nextScale === state.scale) return;
    const ratio = nextScale / state.scale;
    state.offsetX = e.clientX - (e.clientX - state.offsetX) * ratio;
    state.offsetY = e.clientY - (e.clientY - state.offsetY) * ratio;
    state.scale = nextScale;
    state.zoom = Math.max(1, Math.min(10, Math.round(state.scale * 2)));
    clampViewport();
    render();
    refreshMapData();
  }, { passive: false });

  // Click hit-testing -> HTMX server-rendered drawer
  canvas.addEventListener('click', (ev) => {
    if (state.dragMoved) return;
    const rect = canvas.getBoundingClientRect();
    const mx = ev.clientX - rect.left;
    const my = ev.clientY - rect.top;

    for (const n of state.nodes) {
      const [nx, ny] = project(n.lat, n.lon);
      if (Math.hypot(mx - nx, my - ny) < 12) {
        openDrawerWithHTMX(`/ui/components/node-drawer?node_id=${encodeURIComponent(n.node_id)}`);
        return;
      }
    }

    for (const p of state.paths) {
      const seg = (p.arc_points && p.arc_points[0]) || [];
      if (!seg.length) continue;
      const mid = seg[Math.floor(seg.length / 2)];
      const [px, py] = project(mid.lat, mid.lon);
      if (Math.hypot(mx - px, my - py) < 20) {
        const qs = new URLSearchParams({
          tx_grid: p.tx_grid4,
          rx_grid: p.rx_grid4,
          band: p.band,
          window: state.window
        });
        openDrawerWithHTMX(`/ui/components/path-drawer?${qs.toString()}`);
        return;
      }
    }
  });

  // Wire controls
  document.querySelectorAll('#windowBar button[data-window]').forEach((btn) => {
    btn.addEventListener('click', () => {
      document.querySelectorAll('#windowBar button[data-window]').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      state.window = btn.dataset.window;
      const hiddenWin = document.getElementById('searchWindowInput');
      if (hiddenWin) hiddenWin.value = state.window;
      refreshMapData();
    });
  });

  const bandSel = document.getElementById('bandSelect');
  if (bandSel) bandSel.addEventListener('change', (e) => { state.band = e.target.value; refreshMapData(); });

  const modeSel = document.getElementById('modeSelect');
  if (modeSel) modeSel.addEventListener('change', (e) => { state.mode = e.target.value; refreshMapData(); });

  const zoomIn = document.getElementById('zoomInBtn');
  if (zoomIn) zoomIn.addEventListener('click', () => {
    state.scale = Math.min(6, state.scale * 1.3);
    state.zoom = Math.min(10, state.zoom + 1);
    clampViewport();
    refreshMapData();
  });

  const zoomOut = document.getElementById('zoomOutBtn');
  if (zoomOut) zoomOut.addEventListener('click', () => {
    state.scale = Math.max(1, state.scale / 1.3);
    state.zoom = Math.max(1, state.zoom - 1);
    clampViewport();
    refreshMapData();
  });

  const resetBtn = document.getElementById('resetViewBtn');
  if (resetBtn) resetBtn.addEventListener('click', () => {
    state.scale = 1;
    state.zoom = 3;
    state.offsetX = 0;
    state.offsetY = 0;
    refreshMapData();
  });

  ['layerPaths', 'layerDensity', 'layerTerminator', 'layerNodes', 'layerLocal'].forEach((id) => {
    const el = document.getElementById(id);
    if (el) el.addEventListener('change', render);
  });

  // Open drawer automatically when HTMX swaps content into #drawerContent
  document.body.addEventListener('htmx:afterSwap', (ev) => {
    if (ev.detail && ev.detail.target && ev.detail.target.id === 'drawerContent') {
      const drawer = document.getElementById('detailDrawer');
      if (drawer) drawer.classList.add('open');
    }
  });

  const isSnapshot = new URLSearchParams(window.location.search).get('snapshot') === '1';

  // SSE live updates (skipped in headless snapshot mode so browser reaches network idle)
  if (!isSnapshot && window.EventSource) {
    const es = new EventSource('/v1/events');
    es.addEventListener('update', () => refreshMapData());
  }

  resize();
  refreshMapData();
  if (!isSnapshot) {
    setInterval(refreshMapData, 30000);
  }
})();
