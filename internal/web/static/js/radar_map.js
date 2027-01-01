// hf-pulse Interactive VOACAP + WebSDR Map Engine (Leaflet, Zero-npm)
// Renders real world map tiles, draggable QTH/DX pins, solar greyline terminator,
// Maidenhead Grid overlay, bidirectional HF propagation links (antimeridian-safe),
// non-directional local RF presence rings, and SDR/WebSDR receiver nodes.
(function () {
  'use strict';

  const mapEl = document.getElementById('radarMap');
  if (!mapEl || typeof L === 'undefined') return;

  const isSnapshot = new URLSearchParams(window.location.search).get('snapshot') === '1';
  const lang = (mapEl.dataset.lang || 'en').toLowerCase().startsWith('ja') ? 'ja' : 'en';
  const staticPrefix = mapEl.dataset.staticPrefix || '/static';
  const customTileURL = (mapEl.dataset.tileUrl || '').trim();
  const customTileAttr = (mapEl.dataset.tileAttribution || '').trim();

  const I18N = {
    en: {
      onAir: 'ON AIR',
      offAir: 'OFF AIR',
      setTX: 'Set as TX (QTH)',
      setDX: 'Set as DX Target',
      websdr: 'WebSDR ↗',
      freqMHz: 'Freq (MHz)',
      minimize: 'Minimize',
      expand: 'Expand',
      openMobileSim: 'Open in Simulator',
      mobileSaved: 'Saved mobile station to map:',
      rxSaved: 'Saved partner (RX) station:',
      showCoverage: 'Show',
      pinCovOn: '👁 Overlay ON',
      pinCovOff: '👁 Overlay',
      fwdTxTag: 'Fwd TX',
      revTxTag: 'Rev TX',
      autoMovePlay: '▶ Auto-Move',
      autoMovePause: '⏸ Pause',
      multi1toNTitle: 'Receivers Inside Transmitter Footprint',
      multiNto1Title: 'Incoming Coverage from Other Transmitters',
      multiAllCovered: 'All Covered',
      multiPartialCovered: 'Partial',
      multiUncoveredLbl: 'Out:',
      multiBestBandLbl: 'Best Band',
      multiMapOverlayOn: 'Map ON',
      multiMapOverlayOff: 'Show on Map',
      multiDetailsLbl: 'Show per-station reachability details',
      multiOkBadge: 'IN',
      multiWeakBadge: 'OUT',
      overlayCountLbl: 'Overlays',
      overlayClearAll: 'Clear All',
      overlayMaxAlert: 'Up to 8 stations can be overlaid simultaneously.',
      noMatchingPeers: 'No stations match the filter.',
      deleteBtn: 'Del',
      noMobiles: 'No mobile stations saved yet. Right-click the map to place one.',
      ctxPlaceMobile: '📡 Place Station Here (Coverage)',
      ctxAddFixed: '➕ Add Fixed Station (0 km/h)',
      ctxAddMobile: '🚗 Add Mobile Station (60 km/h)',
      ctxSetDX: '🎯 Set as 24h Target (DX)',
      ctxClearQTH: '❌ Clear QTH Pin',
      ctxClearDX: '❌ Clear DX Pin',
      ctxClearBoth: '❌ Clear QTH & DX Pins',
      setAsQTH: 'From',
      setAsDX: 'To',
      clearQTHBtn: 'From ✓',
      clearDXBtn: 'To ✓',
      noPartnerOpt: 'Partner: None (Coverage Only)',
      lockBtn: '🔓 Lock',
      unlockBtn: '🔒 Locked',
      lockedTag: '🔒 Locked',
      fixedLabel: 'Fixed',
      mobileLabel: 'Mobile',
      tierStrong: 'Strong',
      tierGood: 'Good',
      tierMarginal: 'Marginal',
      tierWeak: 'Weak',
      tierClosed: 'Closed',
      zoneGround: 'Ground Wave',
      zoneSkip: 'Skip (Dead) Zone',
      zone1Hop: '1-Hop Skywave',
      zone2Hop: '2-Hop Skywave',
      zoneOut: 'Out of Coverage',
      importedPrefix: 'Imported ',
      importedSuffix: ' JP HF broadcast station(s) into map.'
    },
    ja: {
      onAir: '放送中',
      offAir: '休止中',
      setTX: '送信元(QTH)に設定',
      setDX: 'DX目標に設定',
      websdr: 'WebSDRで聴く ↗',
      freqMHz: '周波数 (MHz)',
      minimize: '最小化',
      expand: '展開',
      openMobileSim: 'シミュレーターで開く',
      mobileSaved: '移動局を地図に保存しました:',
      rxSaved: '相手局 (RX) を保存しました:',
      showCoverage: '覆域表示',
      pinCovOn: '👁 重ね表示中',
      pinCovOff: '👁 重ね表示',
      fwdTxTag: '往路TX',
      revTxTag: '復路TX',
      autoMovePlay: '▶ 自動移動',
      autoMovePause: '⏸ 一時停止',
      multi1toNTitle: '送信局の覆域内にいる受信局一覧',
      multiNto1Title: '他局の送信覆域から自局への到達状況',
      multiAllCovered: '全覆域内',
      multiPartialCovered: '一部圏外',
      multiUncoveredLbl: '圏外:',
      multiBestBandLbl: '最適バンド',
      multiMapOverlayOn: '地図表示中',
      multiMapOverlayOff: '地図に表示',
      multiDetailsLbl: '各局ごとの到達品質・覆域判定の詳細を見る',
      multiOkBadge: '覆域内',
      multiWeakBadge: '圏外',
      overlayCountLbl: '重ね表示',
      overlayClearAll: '全解除',
      overlayMaxAlert: '覆域の重ね表示は最大 8 局までです。',
      noMatchingPeers: '条件に一致する通信局がありません。',
      deleteBtn: '削除',
      noMobiles: '登録された移動局がありません。地図上で右クリックして配置してください。',
      ctxPlaceMobile: '📡 ここへ局を配置（覆域表示）',
      ctxAddFixed: '➕ 固定局として追加 (0 km/h)',
      ctxAddMobile: '🚗 移動局として追加 (60 km/h)',
      ctxSetDX: '🎯 24h伝播の相手局に設定',
      ctxClearQTH: '❌ QTH (自局) を解除',
      ctxClearDX: '❌ DX (相手局) を解除',
      ctxClearBoth: '❌ QTH / DX を両方解除',
      setAsQTH: '送信局',
      setAsDX: '相手局',
      clearQTHBtn: '送信局 ✓',
      clearDXBtn: '相手局 ✓',
      noPartnerOpt: '相手局: なし (覆域のみ)',
      lockBtn: '🔓 固定する',
      unlockBtn: '🔒 固定中',
      lockedTag: '🔒 位置固定',
      fixedLabel: '固定',
      mobileLabel: '移動',
      tierStrong: '強',
      tierGood: '良',
      tierMarginal: 'やや弱',
      tierWeak: '弱',
      tierClosed: '不可',
      zoneGround: '地表波',
      zoneSkip: 'スキップ不感帯',
      zone1Hop: '1ホップ電離層',
      zone2Hop: '2ホップ電離層',
      zoneOut: '覆域外',
      importedPrefix: '日本のHF放送局を ',
      importedSuffix: ' 件取り込み地図に反映しました。'
    }
  };
  const msg = I18N[lang] || I18N.en;

  const TIER_COLORS = {
    strong: '#16a34a',
    good: '#65a30d',
    marginal: '#d97706',
    weak: '#9a3412',
    closed: '#475569'
  };

  function tierLabel(tier) {
    return tier === 'strong' ? msg.tierStrong
      : tier === 'good' ? msg.tierGood
      : tier === 'marginal' ? msg.tierMarginal
      : tier === 'weak' ? msg.tierWeak
      : msg.tierClosed;
  }

  function stepDownTier(tier) {
    if (tier === 'strong') return 'good';
    if (tier === 'good') return 'marginal';
    if (tier === 'marginal') return 'weak';
    return 'closed';
  }

  function classifySNRToTier(snrDB) {
    if (snrDB >= 4) return 'strong';
    if (snrDB >= -4) return 'good';
    if (snrDB >= -12) return 'marginal';
    if (snrDB >= -20) return 'weak';
    return 'closed';
  }

  function formatSMeterJS(rxDBm) {
    if (rxDBm >= -73) {
      const over = Math.min(60, Math.round((rxDBm + 73) / 10) * 10);
      return over <= 0 ? 'S9' : `S9+${over}`;
    }
    const unit = Math.max(0, 9 - Math.round((-73 - rxDBm) / 6));
    return `S${unit}`;
  }

  function haversineKmAndBearing(lat1, lon1, lat2, lon2) {
    const R = 6371.0;
    const toRad = Math.PI / 180;
    const p1 = lat1 * toRad;
    const p2 = lat2 * toRad;
    const dp = (lat2 - lat1) * toRad;
    const dl = (lon2 - lon1) * toRad;
    const a = Math.sin(dp / 2) * Math.sin(dp / 2) + Math.cos(p1) * Math.cos(p2) * Math.sin(dl / 2) * Math.sin(dl / 2);
    const dist = 2 * R * Math.atan2(Math.sqrt(a), Math.sqrt(Math.max(0, 1 - a)));
    const y = Math.sin(dl) * Math.cos(p2);
    const x = Math.cos(p1) * Math.sin(p2) - Math.sin(p1) * Math.cos(p2) * Math.cos(dl);
    const az = ((Math.atan2(y, x) * 180 / Math.PI) + 360) % 360;
    return { dist, az };
  }

  function hideCursorQualityHud() {
    const hud = document.getElementById('cursorQualityHud');
    if (hud) hud.style.display = 'none';
  }

  const MAX_PINNED_COVERAGES = 8;
  const PINNED_PALETTE = ['#38bdf8', '#f472b6', '#facc15', '#a78bfa', '#fb923c', '#2dd4bf', '#f87171', '#a3e635'];

  const state = {
    window: '15m',
    band: '',
    mode: '',
    theme: 'dark',
    txGrid: 'PM95',
    rxGrid: 'PM52',
    txLat: 35.45,
    txLon: 139.35,
    rxLat: 32.75,
    rxLon: 129.87,
    txCallsign: 'JA1MOB/M',
    rxCallsign: 'JA6MAR/MM',
    txPowerW: 50,
    txAntenna: 'whip',
    txMode: 'HFIP12',
    txHeightM: 2.5,
    txAttenDB: 3.0,
    showQTH: false,
    showDX: false,
    showQTHDX: false,
    paths: [],
    density: [],
    nodes: [],
    mobiles: [],
    refStations: [],
    activeCoverage: null,
    activeRxCoverage: null,
    coverageViewMode: 'both',
    reachMapOverlay: 'outbound', // '' | 'outbound' | 'inbound'
    pinnedCoverageIds: new Set(),
    pinnedRefCalls: new Set(),
    pinnedCoverages: [],
    autoMoveRunning: false,
    autoMoveScale: 60,
    autoMoveElapsedSec: 0,
    autoMoveTicks: 0,
    autoMoveTimer: null,
    worldGeoJSON: null
  };

  // Initialize Leaflet map centered over the Pacific/Global HF view
  const map = L.map('radarMap', {
    center: [28, 165],
    zoom: 2,
    minZoom: 2,
    maxZoom: 8,
    worldCopyJump: true,
    zoomControl: true,
    attributionControl: true
  });
  map.attributionControl.setPrefix('Natural Earth (Public Domain) | Leaflet');

  // Layer groups (rendered from bottom to top)
  const vectorBaseLayer = L.layerGroup().addTo(map);
  const customTileLayer = customTileURL
    ? L.tileLayer(customTileURL, {
        attribution: customTileAttr,
        maxZoom: 18,
        // Transparent 1x1 PNG on 404 so missing local tiles seamlessly reveal Natural Earth vector below.
        errorTileUrl: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII='
      })
    : null;
  if (customTileLayer) {
    customTileLayer.addTo(map);
  }
  const terminatorLayer = L.layerGroup().addTo(map);
  const gridLayer = L.layerGroup().addTo(map);
  const zoneLayer = L.layerGroup().addTo(map);
  const beaconLayer = L.layerGroup().addTo(map);
  const haloLayer = L.layerGroup().addTo(map);
  const linkLayer = L.layerGroup().addTo(map);
  const localLayer = L.layerGroup().addTo(map);
  const nodeLayer = L.layerGroup().addTo(map);
  const mobileLayer = L.layerGroup().addTo(map);
  const mobileCoverageLayer = L.layerGroup().addTo(map);
  const qthDxLayer = L.layerGroup().addTo(map);

  function shiftGeoJSONCoords(coords, lonShift) {
    if (!Array.isArray(coords)) return coords;
    if (coords.length >= 2 && typeof coords[0] === 'number' && typeof coords[1] === 'number') {
      return [coords[0] + lonShift, coords[1]];
    }
    return coords.map((c) => shiftGeoJSONCoords(c, lonShift));
  }

  function shiftFeatureCollection(fc, lonShift) {
    if (lonShift === 0) return fc;
    return {
      type: 'FeatureCollection',
      features: fc.features.map((f) => ({
        type: 'Feature',
        properties: f.properties,
        geometry: {
          type: f.geometry.type,
          coordinates: shiftGeoJSONCoords(f.geometry.coordinates, lonShift)
        }
      }))
    };
  }

  function renderVectorBasemap() {
    vectorBaseLayer.clearLayers();
    if (!state.worldGeoJSON) return;

    const isLight = state.theme === 'light';
    mapEl.style.background = isLight ? '#c8dff0' : '#07111e';
    const style = isLight
      ? { color: '#7b95ad', weight: 0.7, fillColor: '#eef2f6', fillOpacity: 1 }
      : { color: '#334e6f', weight: 0.8, fillColor: '#162336', fillOpacity: 1 };

    for (const shift of [-360, 0, 360]) {
      L.geoJSON(shiftFeatureCollection(state.worldGeoJSON, shift), {
        style: () => style,
        interactive: false
      }).addTo(vectorBaseLayer);
    }
  }

  async function loadWorldBasemap() {
    try {
      const res = await fetch(`${staticPrefix}/data/world_110m.geojson`);
      if (!res.ok) return;
      state.worldGeoJSON = await res.json();
      renderVectorBasemap();
    } catch (_err) {
      // Fallback gracefully to ocean background if asset load fails.
    }
  }

  // Maidenhead helpers (client-side for draggable QTH/DX pins)
  function gridToLatLon(grid) {
    const g = (grid || '').trim();
    if (g.length < 4) return null;
    const f0 = g.toUpperCase().charCodeAt(0) - 65;
    const f1 = g.toUpperCase().charCodeAt(1) - 65;
    const s0 = g.charCodeAt(2) - 48;
    const s1 = g.charCodeAt(3) - 48;
    if (f0 < 0 || f0 > 17 || f1 < 0 || f1 > 17 || s0 < 0 || s0 > 9 || s1 < 0 || s1 > 9) return null;
    let lon = f0 * 20 - 180 + s0 * 2 + 1;
    let lat = f1 * 10 - 90 + s1 * 1 + 0.5;
    return [lat, lon];
  }

  function latLonToGrid4(lat, lon) {
    let clampedLat = Math.max(-89.9, Math.min(89.9, lat));
    let normLon = ((((lon + 180) % 360) + 360) % 360) - 180;
    const adjLon = normLon + 180;
    const adjLat = clampedLat + 90;
    const flon = Math.min(17, Math.max(0, Math.floor(adjLon / 20)));
    const flat = Math.min(17, Math.max(0, Math.floor(adjLat / 10)));
    const slon = Math.min(9, Math.max(0, Math.floor((adjLon % 20) / 2)));
    const slat = Math.min(9, Math.max(0, Math.floor(adjLat % 10)));
    return String.fromCharCode(65 + flon) + String.fromCharCode(65 + flat) + String(slon) + String(slat);
  }

  function snrColor(snr) {
    if (snr >= 0) return '#22c55e';
    if (snr >= -12) return '#38bdf8';
    return '#f59e0b';
  }

  // Solar Greyline Terminator (real curved day/night boundary)
  function renderTerminator() {
    terminatorLayer.clearLayers();
    if (!isChecked('layerTerminator')) return;

    const now = new Date();
    const start = new Date(Date.UTC(now.getUTCFullYear(), 0, 0));
    const dayOfYear = Math.floor((now - start) / 86400000);
    const declRad = (23.44 * Math.PI / 180) * Math.sin(2 * Math.PI * (dayOfYear - 81) / 365);
    const utcHours = now.getUTCHours() + now.getUTCMinutes() / 60;
    const subSolarLon = (12 - utcHours) * 15;

    const pts = [];
    for (let lon = -180; lon <= 360; lon += 4) {
      const ha = (lon - subSolarLon) * Math.PI / 180;
      const lat = Math.atan(-Math.cos(ha) / Math.tan(declRad || 0.001)) * 180 / Math.PI;
      pts.push([lat, lon]);
    }
    const nightPole = declRad >= 0 ? -89.5 : 89.5;
    pts.push([nightPole, 360], [nightPole, -180]);

    L.polygon(pts, {
      color: 'rgba(250, 204, 21, 0.35)',
      weight: 1.2,
      fillColor: '#020612',
      fillOpacity: 0.38,
      interactive: false
    }).addTo(terminatorLayer);
  }

  // Maidenhead 20x10 field grid overlay
  function renderMaidenheadGrid() {
    gridLayer.clearLayers();
    if (!isChecked('layerGrid')) return;

    for (let lon = -180; lon <= 360; lon += 20) {
      L.polyline([[-80, lon], [80, lon]], {
        color: 'rgba(148, 163, 184, 0.14)',
        weight: 1,
        interactive: false
      }).addTo(gridLayer);
    }
    for (let lat = -80; lat <= 80; lat += 10) {
      L.polyline([[lat, -180], [lat, 360]], {
        color: 'rgba(148, 163, 184, 0.14)',
        weight: 1,
        interactive: false
      }).addTo(gridLayer);
    }
  }

  // Draggable QTH (Home) and DX (Target) markers (VOACAP-style)
  let qthMarker = null;
  let dxMarker = null;

  function makePinIcon(label, cls) {
    return L.divIcon({
      className: '',
      html: `<div class="${cls}">${label}</div>`,
      iconSize: [56, 22],
      iconAnchor: [28, 11]
    });
  }

  async function triggerVOACAPRefresh() {
    const tzSel = document.querySelector('#dockVoacapBody select[name="tz"]');
    const metricSel = document.querySelector('#dockVoacapBody select[name="metric"]');
    const modeSel = document.querySelector('#dockVoacapBody select[name="mode"]');
    const qs = new URLSearchParams({
      tx_grid: state.txGrid,
      rx_grid: state.rxGrid,
      power_w: String(Math.round(state.txPowerW || 50)),
      antenna: state.txAntenna || 'whip',
      tz: tzSel ? tzSel.value : 'jst',
      metric: metricSel ? metricSel.value : 'rel',
      mode: modeSel ? modeSel.value : (state.txMode || 'HFIP12')
    });
    if (state.txCallsign) qs.set('tx_label', state.txCallsign);
    if (state.rxCallsign) qs.set('rx_label', state.rxCallsign);
    if (state.txHeightM > 0) qs.set('antenna_height_m', String(state.txHeightM));
    if (state.txAttenDB > 0) qs.set('attenuation_db', String(state.txAttenDB));

    const body = document.getElementById('dockVoacapBody');
    if (!body) return;
    try {
      const res = await fetch(`/ui/components/voacap-matrix?${qs.toString()}`);
      if (!res.ok) return;
      body.innerHTML = await res.text();
      if (window.htmx) window.htmx.process(body);
      populateVoacapStationSelects();
    } catch (_err) {
      // Ignore transient errors
    }
  }

  function buildSimQSFromStations(fromM, toM) {
    const qs = new URLSearchParams({
      callsign: fromM.callsign || 'JA1MOB/M',
      lat: String(fromM.lat || 35.45),
      lon: String(fromM.lon || 139.35),
      freq_khz: String(fromM.freq_khz || 7074),
      power_w: String(fromM.power_w || 50),
      antenna: fromM.antenna || 'whip',
      antenna_height_m: String(fromM.antenna_height_m || 2.5),
      attenuation_db: String(fromM.attenuation_db || 0),
      heading_deg: String(fromM.heading_deg || 0),
      speed_kmh: String(fromM.speed_kmh || 0),
      mode: fromM.mode || 'HFIP12'
    });
    if (toM) {
      qs.set('rx_callsign', toM.callsign || '');
      qs.set('rx_lat', String(toM.lat));
      qs.set('rx_lon', String(toM.lon));
      qs.set('rx_power_w', String(toM.power_w || 100));
      qs.set('rx_antenna', toM.antenna || 'dipole');
      qs.set('rx_height_m', String(toM.antenna_height_m || 10));
      qs.set('rx_atten_db', String(toM.attenuation_db || 1));
    }
    return qs.toString();
  }

  function populateSimStationSelects() {
    const fromSel = document.getElementById('simFromStationSel');
    const toSel = document.getElementById('simToStationSel');
    const mobiles = state.mobiles || [];
    const meta = document.getElementById('mobileCoverageMeta');
    const curFrom = meta ? (meta.dataset.callsign || '').toUpperCase() : state.txCallsign.toUpperCase();
    const curTo = meta ? (meta.dataset.rxCallsign || '').toUpperCase() : state.rxCallsign.toUpperCase();

    if (fromSel) {
      let opts = '';
      for (const m of mobiles) {
        const sel = (m.callsign || '').toUpperCase() === curFrom ? ' selected' : '';
        opts += `<option value="${m.id}"${sel}>TX: ${m.callsign} (${m.grid})</option>`;
      }
      fromSel.innerHTML = opts || `<option value="">TX: ${curFrom || 'Station'}</option>`;
    }
    if (toSel) {
      let opts = `<option value="">${msg.noPartnerOpt}</option>`;
      for (const m of mobiles) {
        const sel = curTo && (m.callsign || '').toUpperCase() === curTo ? ' selected' : '';
        opts += `<option value="${m.id}"${sel}>RX: ${m.callsign} (${m.grid})</option>`;
      }
      toSel.innerHTML = opts;
    }
  }

  window.hfPulseSelectSimStation = function (role, id) {
    const mobiles = state.mobiles || [];
    const meta = document.getElementById('mobileCoverageMeta');
    const curFromCall = meta ? (meta.dataset.callsign || '').toUpperCase() : state.txCallsign.toUpperCase();
    const curToCall = meta ? (meta.dataset.rxCallsign || '').toUpperCase() : state.rxCallsign.toUpperCase();
    let fromM = mobiles.find((x) => (x.callsign || '').toUpperCase() === curFromCall) || mobiles[0];
    let toM = mobiles.find((x) => (x.callsign || '').toUpperCase() === curToCall) || null;

    if (role === 'from') {
      const picked = mobiles.find((x) => x.id === id);
      if (!picked) return;
      fromM = picked;
      if (toM && toM.id === fromM.id) toM = null;
    } else {
      toM = id ? (mobiles.find((x) => x.id === id) || null) : null;
      if (toM && fromM && toM.id === fromM.id) toM = null;
    }
    if (!fromM) return;

    state.txCallsign = fromM.callsign;
    state.txGrid = fromM.grid;
    state.txLat = fromM.lat;
    state.txLon = fromM.lon;
    state.txPowerW = fromM.power_w || 50;
    state.txAntenna = fromM.antenna || 'whip';
    state.txHeightM = fromM.antenna_height_m || 2.5;
    state.txAttenDB = fromM.attenuation_db || 0;
    state.txMode = fromM.mode || 'HFIP12';

    if (toM) {
      state.rxCallsign = toM.callsign;
      state.rxGrid = toM.grid;
      state.rxLat = toM.lat;
      state.rxLon = toM.lon;
    } else {
      state.rxCallsign = '';
    }

    const qs = buildSimQSFromStations(fromM, toM);
    if (window.htmx) {
      window.htmx.ajax('GET', `/ui/components/mobile-sim?${qs}`, {
        target: '#dockMobileBody',
        swap: 'innerHTML'
      });
    }
    triggerVOACAPRefresh();
    renderMobileStationList();
  };

  window.hfPulseSwapSimStations = function () {
    const mobiles = state.mobiles || [];
    const meta = document.getElementById('mobileCoverageMeta');
    const curFromCall = (meta ? meta.dataset.callsign : state.txCallsign || '').toUpperCase();
    const curToCall = (meta ? meta.dataset.rxCallsign : state.rxCallsign || '').toUpperCase();
    const fromM = mobiles.find((x) => (x.callsign || '').toUpperCase() === curFromCall);
    const toM = mobiles.find((x) => (x.callsign || '').toUpperCase() === curToCall);
    if (!fromM || !toM) return;

    state.txCallsign = toM.callsign;
    state.txGrid = toM.grid;
    state.txLat = toM.lat;
    state.txLon = toM.lon;
    state.txPowerW = toM.power_w || 50;
    state.txAntenna = toM.antenna || 'whip';
    state.txHeightM = toM.antenna_height_m || 2.5;
    state.txAttenDB = toM.attenuation_db || 0;
    state.txMode = toM.mode || 'HFIP12';

    state.rxCallsign = fromM.callsign;
    state.rxGrid = fromM.grid;
    state.rxLat = fromM.lat;
    state.rxLon = fromM.lon;

    const qs = buildSimQSFromStations(toM, fromM);
    if (window.htmx) {
      window.htmx.ajax('GET', `/ui/components/mobile-sim?${qs}`, {
        target: '#dockMobileBody',
        swap: 'innerHTML'
      });
    }
    triggerVOACAPRefresh();
    renderMobileStationList();
  };

  window.hfPulseApplySimPower = function (powerW) {
    const el = document.getElementById('mobPowerInput');
    const form = document.getElementById('mobileSimForm');
    if (el && form) {
      el.value = String(powerW);
      state.txPowerW = Number(powerW);
      form.requestSubmit();
      triggerVOACAPRefresh();
    }
  };

  window.hfPulseApplySimAntenna = function (ant) {
    const el = document.getElementById('mobAntSelect');
    const form = document.getElementById('mobileSimForm');
    if (el && form) {
      el.value = ant;
      state.txAntenna = ant;
      form.requestSubmit();
      triggerVOACAPRefresh();
    }
  };

  function populateVoacapStationSelects() {
    const txSel = document.getElementById('voacapTxStationSel');
    const rxSel = document.getElementById('voacapRxStationSel');
    const mobiles = state.mobiles || [];
    if (txSel) {
      let opts = `<option value="">TX: ${state.txCallsign || state.txGrid}</option>`;
      for (const m of mobiles) {
        const selected = state.txCallsign && state.txCallsign === m.callsign ? ' selected' : '';
        opts += `<option value="${m.id}"${selected}>TX: ${m.callsign} (${m.grid})</option>`;
      }
      txSel.innerHTML = opts;
    }
    if (rxSel) {
      let opts = `<option value="">RX: ${state.rxCallsign || state.rxGrid}</option>`;
      for (const m of mobiles) {
        const selected = state.rxCallsign && state.rxCallsign === m.callsign ? ' selected' : '';
        opts += `<option value="${m.id}"${selected}>RX: ${m.callsign} (${m.grid})</option>`;
      }
      rxSel.innerHTML = opts;
    }
  }

  window.hfPulseSelect24hEndpoint = function (role, id) {
    if (!id) return;
    const m = (state.mobiles || []).find((x) => x.id === id);
    if (!m) return;
    // Always set (do not toggle off) when chosen from dropdown
    if (role === 'qth') {
      state.txCallsign = '';
    } else {
      state.rxCallsign = '';
    }
    window.hfPulseAssignStationTo24h(
      role,
      m.callsign,
      m.grid,
      Number(m.power_w) || 50,
      m.antenna || 'whip',
      Number(m.antenna_height_m) || 2.5,
      Number(m.attenuation_db) || 0,
      m.mode || 'HFIP12',
      Number(m.lat),
      Number(m.lon)
    );
  };

  // Concentric HF Propagation Zones (Ground wave -> Skip/Dead zone -> 1-hop -> 2-hop Skywave)
  async function refreshConcentricZones() {
    zoneLayer.clearLayers();
    if (!state.showQTH || !isChecked('layerZones')) {
      const dockMobile = document.getElementById('dockMobile');
      if (!dockMobile || !dockMobile.classList.contains('active')) {
        state.activeCoverage = null;
        hideCursorQualityHud();
      }
      return;
    }
    const band = state.band || '20m';
    const pw = document.getElementById('powerInput');
    const qs = new URLSearchParams({
      tx_grid: state.txGrid,
      band: band,
      power_w: pw ? pw.value : '100'
    });
    try {
      const res = await fetch('/v1/predict/zones?' + qs.toString());
      if (!res.ok) return;
      const data = await res.json();
      const z = data.zones;
      if (!z) return;

      const oneHopTier = z.coverage_tier || classifySNRToTier((z.est_one_hop_cn_db || 0) - 4);
      const twoHopTier = stepDownTier(oneHopTier);
      const oneHopColor = TIER_COLORS[oneHopTier] || TIER_COLORS.good;
      const twoHopColor = TIER_COLORS[twoHopTier] || TIER_COLORS.marginal;

      state.activeCoverage = {
        label: state.txCallsign ? `QTH ${state.txCallsign}` : `QTH ${z.tx_grid}`,
        lat: z.tx_lat,
        lon: z.tx_lon,
        band: z.band,
        freqMHz: z.freq_mhz,
        groundKM: z.ground_wave_km,
        skipKM: z.skip_zone_outer_km,
        oneHopKM: z.one_hop_outer_km,
        twoHopKM: z.two_hop_outer_km,
        nvis: z.nvis_active,
        snr1: (z.est_one_hop_snr_db !== undefined ? z.est_one_hop_snr_db : (z.est_one_hop_cn_db - 4)),
        cn1: z.est_one_hop_cn_db,
        field1: z.est_one_hop_field_dbuvm,
        kbps1: z.est_one_hop_kbps || 0,
        tier1: oneHopTier
      };

      for (const lonShift of [0, 360]) {
        const center = [z.tx_lat, z.tx_lon + lonShift];
        // 2-Hop Skywave outer reach (synced with 24h chart palette)
        L.circle(center, {
          radius: z.two_hop_outer_km * 1000,
          color: twoHopColor,
          weight: 1.3,
          dashArray: '5 6',
          fillColor: twoHopColor,
          fillOpacity: 0.08,
          interactive: false
        }).addTo(zoneLayer);

        // 1-Hop Skywave coverage zone (synced with 24h chart palette)
        L.circle(center, {
          radius: z.one_hop_outer_km * 1000,
          color: oneHopColor,
          weight: 1.8,
          fillColor: oneHopColor,
          fillOpacity: 0.14,
          interactive: false
        }).addTo(zoneLayer);

        // Skip (Dead) Zone boundary when frequency > foF2
        if (!z.nvis_active && z.skip_zone_outer_km > z.ground_wave_km) {
          L.circle(center, {
            radius: z.skip_zone_outer_km * 1000,
            color: TIER_COLORS.closed,
            weight: 1.5,
            dashArray: '6 5',
            fillColor: '#162032',
            fillOpacity: 0.34,
            interactive: false
          }).addTo(zoneLayer);
        }

        // Ground Wave omnidirectional circle (Strong)
        L.circle(center, {
          radius: z.ground_wave_km * 1000,
          color: TIER_COLORS.strong,
          weight: 1.6,
          fillColor: TIER_COLORS.strong,
          fillOpacity: 0.24,
          interactive: false
        }).addTo(zoneLayer);
      }
    } catch (_err) {
      // Ignore transient errors
    }
  }

  // Global HF Reference Transmitting Hubs (NCDXF/IARU Beacons, Time Stations, JP HF Broadcasts)
  async function loadReferenceStations() {
    beaconLayer.clearLayers();
    if (!isChecked('layerBeacons')) return;
    try {
      const res = await fetch('/v1/stations');
      if (!res.ok) return;
      const data = await res.json();
      const stations = data.stations || [];
      state.refStations = stations;

      for (const st of stations) {
        const isBroadcast = st.category === 'hf_broadcast';
        const isTime = st.category === 'time_signal';
        const color = isBroadcast ? '#f472b6' : (isTime ? '#38bdf8' : '#fbbf24');
        const radius = isBroadcast ? 6.5 : (isTime ? 5.5 : 4.5);
        const freqsMHz = (st.freqs_khz || []).map((f) => (f / 1000).toFixed(3)).join(', ');
        const powerLabel = st.power_w >= 1000 ? `${(st.power_w / 1000).toFixed(0)}kW` : `${st.power_w}W`;
        const onAirBadge = isBroadcast
          ? (st.on_air
              ? `<span style="background:#10b981;color:#04101d;padding:1px 5px;border-radius:3px;font-weight:700;font-size:10px;margin-left:4px;">${msg.onAir}</span>`
              : `<span style="background:#64748b;color:#fff;padding:1px 5px;border-radius:3px;font-weight:700;font-size:10px;margin-left:4px;">${msg.offAir}</span>`)
          : '';
        const extraMeta = isBroadcast
          ? `<span style="color:#94a3b8;">${st.site ? st.site + ' · ' : ''}UTC ${st.schedule_utc || '0000-2400'}${st.target_area ? ' · ' + st.target_area : ''}</span><br/>`
          : '';
        const safeRefCall = String(st.callsign || '').replace(/'/g, '');
        const isRefPinned = state.pinnedRefCalls.has(st.callsign);

        const popupHTML = `
          <div style="font-size:12px;line-height:1.45;min-width:210px;">
            <strong>${st.callsign}</strong> — ${st.name}${onAirBadge}<br/>
            <span>${st.country} · Grid <code>${st.grid}</code> · ${powerLabel} ${st.mode}</span><br/>
            ${extraMeta}
            <span style="color:#64748b;">${msg.freqMHz}: ${freqsMHz}</span><br/>
            <div style="margin-top:6px;display:flex;gap:6px;flex-wrap:wrap;">
              <button type="button" onclick="window.hfPulseToggleRefPinCoverage('${safeRefCall}')" style="background:${isRefPinned ? '#c084fc' : '#475569'};color:${isRefPinned ? '#04101d' : '#f8fafc'};border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${isRefPinned ? msg.pinCovOn : msg.pinCovOff}</button>
              ${isBroadcast ? `<button type="button" onclick="window.hfPulseSetTX('${st.grid}', ${Math.min(1500, st.power_w)})" style="background:#f472b6;color:#04101d;border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${msg.setTX}</button>` : ''}
              <button type="button" onclick="window.hfPulseSetDX('${st.grid}')" style="background:#0ea5e9;color:#04101d;border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${msg.setDX}</button>
              ${st.websdr_url ? `<a href="${st.websdr_url}" target="_blank" rel="noopener noreferrer" style="padding:3px 4px;">${msg.websdr}</a>` : ''}
            </div>
          </div>`;

        for (const lonShift of [0, 360]) {
          L.circleMarker([st.lat, st.lon + lonShift], {
            radius: radius,
            color: isBroadcast && st.on_air ? '#ffffff' : '#050c17',
            weight: isBroadcast ? 1.6 : 1.2,
            fillColor: color,
            fillOpacity: 0.94
          })
            .bindTooltip(`${st.callsign} — ${st.name} (${st.grid} · ${powerLabel}${isBroadcast && st.on_air ? ' · ON AIR' : ''})`)
            .bindPopup(popupHTML)
            .addTo(beaconLayer);
        }
      }
    } catch (_err) {
      // Ignore transient errors
    }
  }

  window.hfPulseClearQTH = function () {
    state.showQTH = false;
    state.txCallsign = '';
    state.txLat = null;
    state.txLon = null;
    state.txHeightM = 0;
    state.txAttenDB = 0;
    state.showQTHDX = state.showDX;
    map.closePopup();
    renderQTHDXPins();
    refreshConcentricZones();
    renderMobileStationList();
  };

  window.hfPulseClearDX = function () {
    state.showDX = false;
    state.rxCallsign = '';
    state.rxLat = null;
    state.rxLon = null;
    state.showQTHDX = state.showQTH;
    map.closePopup();
    renderQTHDXPins();
    renderMobileStationList();
  };

  window.hfPulseClearQTHDX = function () {
    state.showQTH = false;
    state.showDX = false;
    state.showQTHDX = false;
    state.txCallsign = '';
    state.rxCallsign = '';
    state.txLat = null;
    state.txLon = null;
    state.rxLat = null;
    state.rxLon = null;
    state.txHeightM = 0;
    state.txAttenDB = 0;
    map.closePopup();
    renderQTHDXPins();
    refreshConcentricZones();
    renderMobileStationList();
  };

  window.hfPulseAssignFormTo24h = function (role, form) {
    if (!form) return;
    const fd = new FormData(form);
    const lat = Number(fd.get('lat')) || 35.65;
    const lon = Number(fd.get('lon')) || 139.75;
    const grid = latLonToGrid4(lat, lon);
    window.hfPulseAssignStationTo24h(
      role,
      String(fd.get('callsign') || '').trim(),
      grid,
      Number(fd.get('power_w')) || 50,
      String(fd.get('antenna') || 'whip'),
      Number(fd.get('antenna_height_m')) || 2.5,
      Number(fd.get('attenuation_db')) || 0,
      String(fd.get('mode') || 'HFIP12'),
      lat,
      lon
    );
  };

  window.hfPulseAssignStationTo24h = function (role, callsign, grid, powerW, antenna, heightM, attenDB, mode, lat, lon) {
    map.closePopup();
    const hasLatLon = typeof lat === 'number' && typeof lon === 'number' && !Number.isNaN(lat) && !Number.isNaN(lon);
    const normGrid = (grid && grid.length >= 4)
      ? grid.toUpperCase().slice(0, 6)
      : (hasLatLon ? latLonToGrid4(lat, lon) : 'PM95');
    if (role === 'qth') {
      if (state.showQTH && state.txCallsign && state.txCallsign === callsign) {
        window.hfPulseClearQTH();
        return;
      }
      state.txGrid = normGrid;
      state.txCallsign = callsign || '';
      state.txLat = hasLatLon ? lat : null;
      state.txLon = hasLatLon ? lon : null;
      state.txPowerW = Number(powerW) || 50;
      state.txAntenna = antenna || 'whip';
      state.txMode = mode || 'HFIP12';
      state.txHeightM = Number(heightM) || 0;
      state.txAttenDB = Number(attenDB) || 0;
      state.showQTH = false;
      state.showQTHDX = false;
      const txInput = document.getElementById('txGridInput');
      if (txInput) txInput.value = state.txGrid;
      const pwrInput = document.getElementById('powerInput');
      if (pwrInput && powerW > 0) pwrInput.value = String(Math.round(powerW));
      const antInput = document.getElementById('antennaInput');
      if (antInput && antenna) {
        for (const opt of antInput.options) {
          if (opt.value === antenna) { antInput.value = antenna; break; }
        }
      }
      const modeSel = document.querySelector('#dockVoacapBody select[name="mode"]');
      if (modeSel && mode) modeSel.value = mode;
    } else {
      if (state.showDX && state.rxCallsign && state.rxCallsign === callsign) {
        window.hfPulseClearDX();
        return;
      }
      state.rxGrid = normGrid;
      state.rxCallsign = callsign || '';
      state.rxLat = hasLatLon ? lat : null;
      state.rxLon = hasLatLon ? lon : null;
      state.showDX = true;
      state.showQTHDX = true;
      const rxInput = document.getElementById('rxGridInput');
      if (rxInput) rxInput.value = state.rxGrid;
    }
    const voacapTab = document.querySelector('.dock-tab[data-tab="voacap"]');
    if (voacapTab && !voacapTab.classList.contains('active')) {
      voacapTab.click();
    }
    renderQTHDXPins();
    triggerVOACAPRefresh();
    refreshConcentricZones();
    loadMobileStations();
  };

  window.hfPulseSetTX = function (grid, powerW) {
    if (!grid || grid.length < 4) return;
    state.txGrid = grid.toUpperCase().slice(0, 6);
    state.txCallsign = '';
    state.showQTH = true;
    state.showQTHDX = true;
    const pwrInput = document.querySelector('#voacapQuickForm input[name="power_w"]');
    if (pwrInput && powerW > 0) pwrInput.value = String(Math.round(powerW));
    renderQTHDXPins();
    triggerVOACAPRefresh();
    refreshConcentricZones();
    map.closePopup();
  };

  window.hfPulseSetDX = function (grid) {
    if (!grid || grid.length < 4) return;
    state.rxGrid = grid.toUpperCase().slice(0, 6);
    state.rxCallsign = '';
    state.showDX = true;
    state.showQTHDX = true;
    renderQTHDXPins();
    triggerVOACAPRefresh();
    map.closePopup();
  };

  window.hfPulseSaveMobile = async function (form) {
    if (!form) return;
    const fd = new FormData(form);
    const payload = {
      callsign: String(fd.get('callsign') || '').trim(),
      lat: Number(fd.get('lat')) || 35.65,
      lon: Number(fd.get('lon')) || 139.75,
      freq_khz: Number(fd.get('freq_khz')) || 7074,
      power_w: Number(fd.get('power_w')) || 50,
      antenna: String(fd.get('antenna') || 'whip'),
      antenna_height_m: Number(fd.get('antenna_height_m')) || 2.5,
      attenuation_db: Number(fd.get('attenuation_db')) || 0,
      heading_deg: Number(fd.get('heading_deg')) || 0,
      speed_kmh: Math.max(0, Number(fd.get('speed_kmh')) || 0),
      mode: String(fd.get('mode') || 'HFIP12')
    };
    const statusEl = document.getElementById('mobileSaveStatus');
    try {
      const res = await fetch('/v1/mobiles', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      const data = await res.json();
      if (!res.ok) {
        if (statusEl) statusEl.textContent = 'Error: ' + (data.error || res.status);
        return;
      }
      if (statusEl) statusEl.textContent = `${msg.mobileSaved} ${data.callsign} (${data.grid})`;
      loadMobileStations();
    } catch (err) {
      if (statusEl) statusEl.textContent = 'Save failed: ' + err.message;
    }
  };

  window.hfPulseSaveRxStation = async function (form) {
    if (!form) return;
    const fd = new FormData(form);
    const rxCall = String(fd.get('rx_callsign') || '').trim();
    if (!rxCall) return;
    const existing = (state.mobiles || []).find((m) => (m.callsign || '').toUpperCase() === rxCall.toUpperCase());
    const payload = {
      id: existing ? existing.id : undefined,
      callsign: rxCall,
      name: existing ? existing.name : '',
      vehicle_type: existing ? existing.vehicle_type : 'vehicle',
      lat: Number(fd.get('rx_lat')) || (existing ? existing.lat : 32.75),
      lon: Number(fd.get('rx_lon')) || (existing ? existing.lon : 129.87),
      freq_khz: Number(fd.get('freq_khz')) || (existing ? existing.freq_khz : 7074),
      power_w: Number(fd.get('rx_power_w')) || 50,
      antenna: String(fd.get('rx_antenna') || 'dipole'),
      antenna_height_m: Number(fd.get('rx_height_m')) || 10.0,
      attenuation_db: Number(fd.get('rx_atten_db')) || 1.0,
      heading_deg: existing ? (existing.heading_deg || 0) : 0,
      speed_kmh: existing ? (existing.speed_kmh || 0) : 0,
      locked: existing ? Boolean(existing.locked) : false,
      mode: String(fd.get('mode') || (existing ? existing.mode : 'HFIP12'))
    };
    const statusEl = document.getElementById('mobileSaveStatus');
    try {
      const res = await fetch('/v1/mobiles', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      const data = await res.json();
      if (!res.ok) {
        if (statusEl) statusEl.textContent = 'Error: ' + (data.error || res.status);
        return;
      }
      if (statusEl) statusEl.textContent = `${msg.rxSaved} ${data.callsign} (${data.grid})`;
      await loadMobileStations();
      form.requestSubmit();
    } catch (err) {
      if (statusEl) statusEl.textContent = 'Save RX failed: ' + err.message;
    }
  };

  function advanceLatLon(lat, lon, headingDeg, distKm) {
    const R = 6371.0;
    const toRad = Math.PI / 180;
    const toDeg = 180 / Math.PI;
    const ang = distKm / R;
    const brng = headingDeg * toRad;
    const p1 = lat * toRad;
    const l1 = lon * toRad;
    const sinP2 = Math.sin(p1) * Math.cos(ang) + Math.cos(p1) * Math.sin(ang) * Math.cos(brng);
    const p2 = Math.asin(Math.max(-1, Math.min(1, sinP2)));
    const l2 = l1 + Math.atan2(
      Math.sin(brng) * Math.sin(ang) * Math.cos(p1),
      Math.cos(ang) - Math.sin(p1) * Math.sin(p2)
    );
    const nextLat = Math.max(-85, Math.min(85, p2 * toDeg));
    const nextLon = (((l2 * toDeg) + 180) % 360 + 360) % 360 - 180;
    return { lat: nextLat, lon: nextLon };
  }

  function formatSimElapsed(sec) {
    if (!sec || sec <= 0) return '';
    const mins = Math.floor(sec / 60);
    const hrs = Math.floor(mins / 60);
    const remM = mins % 60;
    if (hrs > 0) return `+${hrs}h${String(remM).padStart(2, '0')}m`;
    if (mins > 0) return `+${mins}m`;
    return `+${Math.floor(sec)}s`;
  }

  function syncAutoMoveControls() {
    const btn = document.getElementById('mobileAutoMoveBtn');
    if (btn) {
      btn.textContent = state.autoMoveRunning ? msg.autoMovePause : msg.autoMovePlay;
      btn.style.background = state.autoMoveRunning ? '#f59e0b' : '#16a34a';
      btn.style.color = '#04101d';
    }
    const sel = document.getElementById('mobileAutoMoveScale');
    if (sel) {
      sel.value = String(state.autoMoveScale);
    }
    const clk = document.getElementById('mobileAutoMoveClock');
    if (clk) {
      clk.textContent = formatSimElapsed(state.autoMoveElapsedSec);
    }
  }

  async function persistMovedStations() {
    const mobiles = state.mobiles || [];
    for (const m of mobiles) {
      if ((Number(m.speed_kmh) || 0) <= 0 || m.locked) continue;
      try {
        await fetch('/v1/mobiles', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(m)
        });
      } catch (_err) {
        // Ignore transient network errors
      }
    }
  }

  async function stepAutoMove() {
    if (!state.autoMoveRunning) return;
    const dtSimSec = 1.0 * state.autoMoveScale;
    state.autoMoveElapsedSec += dtSimSec;
    state.autoMoveTicks += 1;

    const meta = document.getElementById('mobileCoverageMeta');
    const activeTxCall = meta ? (meta.dataset.callsign || '').toUpperCase() : '';
    const activeRxCall = meta ? (meta.dataset.rxCallsign || '').toUpperCase() : '';
    let txUpdatedFromList = false;
    let rxUpdatedFromList = false;
    let anyMoved = false;

    for (const m of (state.mobiles || [])) {
      const spd = Number(m.speed_kmh) || 0;
      if (spd <= 0 || m.locked) continue;
      const distKm = spd * (dtSimSec / 3600.0);
      const next = advanceLatLon(Number(m.lat), Number(m.lon), Number(m.heading_deg) || 0, distKm);
      m.lat = next.lat;
      m.lon = next.lon;
      m.grid = latLonToGrid4(next.lat, next.lon);
      anyMoved = true;

      const cUp = (m.callsign || '').toUpperCase();
      if (cUp && cUp === activeTxCall) {
        txUpdatedFromList = true;
        if (meta) {
          meta.dataset.lat = next.lat.toFixed(4);
          meta.dataset.lon = next.lon.toFixed(4);
          meta.dataset.grid = m.grid;
        }
        const latEl = document.getElementById('mobLatInput');
        const lonEl = document.getElementById('mobLonInput');
        if (latEl && document.activeElement !== latEl) latEl.value = next.lat.toFixed(4);
        if (lonEl && document.activeElement !== lonEl) lonEl.value = next.lon.toFixed(4);
        state.txLat = next.lat;
        state.txLon = next.lon;
        state.txGrid = m.grid;
      }
      if (cUp && cUp === activeRxCall) {
        rxUpdatedFromList = true;
        if (meta) {
          meta.dataset.rxLat = next.lat.toFixed(4);
          meta.dataset.rxLon = next.lon.toFixed(4);
        }
        const rLatEl = document.getElementById('mobRxLatInput');
        const rLonEl = document.getElementById('mobRxLonInput');
        if (rLatEl) rLatEl.value = next.lat.toFixed(4);
        if (rLonEl) rLonEl.value = next.lon.toFixed(4);
        state.rxLat = next.lat;
        state.rxLon = next.lon;
        state.rxGrid = m.grid;
      }
    }

    // Also advance unsaved form station when its speed_kmh > 0
    if (!txUpdatedFromList && meta) {
      const formSpd = Number(meta.dataset.speedKmh) || 0;
      if (formSpd > 0) {
        const curLat = Number(meta.dataset.lat) || 35.65;
        const curLon = Number(meta.dataset.lon) || 139.75;
        const curHdg = Number(meta.dataset.headingDeg) || 0;
        const next = advanceLatLon(curLat, curLon, curHdg, formSpd * (dtSimSec / 3600.0));
        meta.dataset.lat = next.lat.toFixed(4);
        meta.dataset.lon = next.lon.toFixed(4);
        meta.dataset.grid = latLonToGrid4(next.lat, next.lon);
        const latEl = document.getElementById('mobLatInput');
        const lonEl = document.getElementById('mobLonInput');
        if (latEl && document.activeElement !== latEl) latEl.value = next.lat.toFixed(4);
        if (lonEl && document.activeElement !== lonEl) lonEl.value = next.lon.toFixed(4);
        anyMoved = true;
      }
    }

    syncAutoMoveControls();
    if (!anyMoved) return;

    renderMobileMarkersFromState();
    renderMobileStationList();
    renderMobileCoverageFromMeta();
    refreshReachAndInboundTabs(false);

    // Every 4 ticks, persist moved coordinates and refresh bidirectional advisor if user isn't typing
    if (state.autoMoveTicks % 4 === 0) {
      await persistMovedStations();
      const form = document.getElementById('mobileSimForm');
      const activeEl = document.activeElement;
      const isEditing = form && activeEl && form.contains(activeEl) && (activeEl.tagName === 'INPUT' || activeEl.tagName === 'SELECT');
      if (form && !isEditing && (txUpdatedFromList || rxUpdatedFromList)) {
        form.requestSubmit();
      }
    }
  }

  window.hfPulseToggleAutoMove = async function () {
    if (state.autoMoveRunning) {
      state.autoMoveRunning = false;
      if (state.autoMoveTimer) {
        clearInterval(state.autoMoveTimer);
        state.autoMoveTimer = null;
      }
      syncAutoMoveControls();
      await persistMovedStations();
      const form = document.getElementById('mobileSimForm');
      if (form) form.requestSubmit();
      return;
    }
    state.autoMoveRunning = true;
    syncAutoMoveControls();
    if (state.autoMoveTimer) clearInterval(state.autoMoveTimer);
    state.autoMoveTimer = setInterval(stepAutoMove, 1000);
  };

  window.hfPulseSetAutoMoveScale = function (scale) {
    const v = Number(scale);
    if (!Number.isNaN(v) && v > 0) {
      state.autoMoveScale = v;
    }
    syncAutoMoveControls();
  };

  function syncCoverageViewModeButtons() {
    document.querySelectorAll('#covViewModeBar .cov-mode-btn').forEach((btn) => {
      const active = btn.dataset.covMode === state.coverageViewMode;
      btn.style.background = active ? '#0ea5e9' : '#0f2038';
      btn.style.color = active ? '#04101d' : '#cbd5e1';
      btn.style.fontWeight = active ? '700' : '500';
      btn.style.border = active ? '1px solid #38bdf8' : '1px solid rgba(82,160,235,0.3)';
    });
  }

  function totalPinnedCount() {
    return state.pinnedCoverageIds.size + state.pinnedRefCalls.size;
  }

  function renderPinnedOverlayStatus() {
    const el = document.getElementById('pinnedOverlayStatus');
    if (!el) return;
    const cnt = totalPinnedCount();
    const clearBtn = cnt > 0
      ? ` <button type="button" onclick="window.hfPulseClearPinnedCoverages && window.hfPulseClearPinnedCoverages()" style="cursor:pointer;background:rgba(244,63,94,0.2);color:#fda4af;border:1px solid rgba(244,63,94,0.4);border-radius:4px;padding:1px 5px;font-size:10px;">${msg.overlayClearAll}</button>`
      : '';
    el.innerHTML = `${msg.overlayCountLbl}: <strong>${cnt} / ${MAX_PINNED_COVERAGES}</strong>${clearBtn}`;
  }

  function collectPinnedOverlaySpecs(defaultFreqKHz, defaultMode) {
    const specs = [];
    for (const m of (state.mobiles || [])) {
      if (!state.pinnedCoverageIds.has(m.id)) continue;
      specs.push({
        key: m.id,
        callsign: m.callsign || 'STA',
        lat: Number(m.lat),
        lon: Number(m.lon),
        freq_khz: Number(m.freq_khz) || defaultFreqKHz || 7074,
        power_w: Number(m.power_w) || 50,
        antenna: m.antenna || (Number(m.speed_kmh) <= 0 ? 'dipole' : 'whip'),
        antenna_height_m: Number(m.antenna_height_m) || (Number(m.speed_kmh) <= 0 ? 10.0 : 2.5),
        attenuation_db: Number(m.attenuation_db) || 0,
        mode: m.mode || defaultMode || 'HFIP12'
      });
      if (specs.length >= MAX_PINNED_COVERAGES) return specs;
    }
    for (const st of (state.refStations || [])) {
      if (!state.pinnedRefCalls.has(st.callsign)) continue;
      const fKHz = (st.freqs_khz && st.freqs_khz.length > 0) ? Number(st.freqs_khz[0]) : (defaultFreqKHz || 7074);
      specs.push({
        key: 'ref:' + st.callsign,
        callsign: st.callsign,
        lat: Number(st.lat),
        lon: Number(st.lon),
        freq_khz: fKHz,
        power_w: Math.min(1500, Number(st.power_w) || 100),
        antenna: 'yagi',
        antenna_height_m: 20.0,
        attenuation_db: 0.5,
        mode: st.mode || 'AM'
      });
      if (specs.length >= MAX_PINNED_COVERAGES) return specs;
    }
    return specs;
  }

  window.hfPulseClearPinnedCoverages = function () {
    state.pinnedCoverageIds.clear();
    state.pinnedRefCalls.clear();
    renderPinnedOverlayStatus();
    renderMobileStationList();
    loadReferenceStations();
    renderMobileCoverageFromMeta();
  };

  window.hfPulseToggleRefPinCoverage = function (callsign) {
    if (!callsign) return;
    if (state.pinnedRefCalls.has(callsign)) {
      state.pinnedRefCalls.delete(callsign);
    } else {
      if (totalPinnedCount() >= MAX_PINNED_COVERAGES) {
        const stEl = document.getElementById('mobileSaveStatus');
        if (stEl) stEl.textContent = msg.overlayMaxAlert;
        return;
      }
      state.pinnedRefCalls.add(callsign);
    }
    map.closePopup();
    renderPinnedOverlayStatus();
    loadReferenceStations();
    renderMobileCoverageFromMeta();
  };

  function syncSimulatorMetaToStateMobiles() {
    const meta = document.getElementById('mobileCoverageMeta');
    if (!meta || !state.mobiles || state.mobiles.length === 0) return;

    const txCall = (meta.dataset.callsign || '').toUpperCase();
    if (txCall) {
      const m = state.mobiles.find((x) => (x.callsign || '').toUpperCase() === txCall);
      if (m) {
        const lat = Number(meta.dataset.lat);
        const lon = Number(meta.dataset.lon);
        if (!Number.isNaN(lat) && !Number.isNaN(lon)) {
          m.lat = lat;
          m.lon = lon;
          m.grid = meta.dataset.grid || latLonToGrid4(lat, lon);
        }
        const fKHz = Number(meta.dataset.freqKhz);
        if (!Number.isNaN(fKHz) && fKHz > 0) m.freq_khz = fKHz;
        const pW = Number(meta.dataset.powerW);
        if (!Number.isNaN(pW) && pW > 0) m.power_w = pW;
        if (meta.dataset.antenna) m.antenna = meta.dataset.antenna;
        const hM = Number(meta.dataset.heightM);
        if (!Number.isNaN(hM) && hM > 0) m.antenna_height_m = hM;
        const att = Number(meta.dataset.attenDb);
        if (!Number.isNaN(att) && att >= 0) m.attenuation_db = att;
        const hdg = Number(meta.dataset.headingDeg);
        if (!Number.isNaN(hdg)) m.heading_deg = hdg;
        const spd = Number(meta.dataset.speedKmh);
        if (!Number.isNaN(spd) && spd >= 0) m.speed_kmh = spd;
        if (meta.dataset.mode) m.mode = meta.dataset.mode;
      }
    }

    if (meta.dataset.hasRx === '1' && meta.dataset.rxCallsign) {
      const rxCall = meta.dataset.rxCallsign.toUpperCase();
      const rm = state.mobiles.find((x) => (x.callsign || '').toUpperCase() === rxCall);
      if (rm) {
        const rLat = Number(meta.dataset.rxLat);
        const rLon = Number(meta.dataset.rxLon);
        if (!Number.isNaN(rLat) && !Number.isNaN(rLon)) {
          rm.lat = rLat;
          rm.lon = rLon;
          rm.grid = latLonToGrid4(rLat, rLon);
        }
        const rpW = Number(meta.dataset.rxPowerW);
        if (!Number.isNaN(rpW) && rpW > 0) rm.power_w = rpW;
        if (meta.dataset.rxAntenna) rm.antenna = meta.dataset.rxAntenna;
        const rhM = Number(meta.dataset.rxHeightM);
        if (!Number.isNaN(rhM) && rhM > 0) rm.antenna_height_m = rhM;
        const ratt = Number(meta.dataset.rxAttenDb);
        if (!Number.isNaN(ratt) && ratt >= 0) rm.attenuation_db = ratt;
      }
    }
  }

  function refreshReachAndInboundTabs(forceAll) {
    const dockReach = document.getElementById('dockReach');
    const dockInbound = document.getElementById('dockInbound');
    if (forceAll || (dockReach && dockReach.classList.contains('active'))) {
      window.hfPulseRefreshReachTab();
    }
    if (forceAll || (dockInbound && dockInbound.classList.contains('active'))) {
      window.hfPulseRefreshInboundTab();
    }
  }

  function populateReachAnchorSelect() {
    const mobiles = state.mobiles || [];
    let opts = '';
    let defaultId = '';
    for (const m of mobiles) {
      const spd = Number(m.speed_kmh) || 0;
      const icon = spd <= 0 ? '📡' : '🚗';
      if (!defaultId && spd <= 0) defaultId = m.id;
      opts += `<option value="${m.id}">${icon} ${m.callsign} (${m.grid} · ${Number(m.power_w).toFixed(0)}W ${m.antenna})</option>`;
    }
    if (!defaultId && mobiles.length > 0) defaultId = mobiles[0].id;

    for (const selId of ['reachAnchorSel', 'inboundAnchorSel']) {
      const sel = document.getElementById(selId);
      if (!sel) continue;
      const prev = sel.value;
      sel.innerHTML = opts;
      if (prev && mobiles.some((m) => m.id === prev)) {
        sel.value = prev;
      } else if (defaultId) {
        sel.value = defaultId;
      }
    }
  }

  window.hfPulseOnReachAnchorChange = function () {
    const sel = document.getElementById('reachAnchorSel');
    const mobiles = state.mobiles || [];
    const anchorM = sel ? mobiles.find((m) => m.id === sel.value) : null;
    if (anchorM) {
      const antEl = document.getElementById('reachAntennaSel');
      const pwrEl = document.getElementById('reachPowerInput');
      const modeEl = document.getElementById('reachModeSel');
      if (antEl && anchorM.antenna) antEl.value = anchorM.antenna;
      if (pwrEl && anchorM.power_w > 0) pwrEl.value = String(Math.round(anchorM.power_w));
      if (modeEl && anchorM.mode) modeEl.value = anchorM.mode;
    }
    window.hfPulseRefreshReachTab();
  };

  window.hfPulseSetReachFreq = function (freqKHz) {
    const el = document.getElementById('reachFreqInput');
    if (el) el.value = Number(freqKHz).toFixed(1);
    window.hfPulseRefreshReachTab();
  };

  window.hfPulseSetInboundFreq = function (freqKHz) {
    const el = document.getElementById('inboundFreqInput');
    if (el) el.value = Number(freqKHz).toFixed(1);
    window.hfPulseRefreshInboundTab();
  };

  function buildReachTablePanel(ev, title, isOut, onlyIn, freqSetterName) {
    const allOk = ev.all_covered;
    const badgeCol = allOk ? 'good' : 'warn';
    const statusTxt = allOk
      ? `✅ ${msg.multiAllCovered} (${ev.covered_count}/${ev.total_count})`
      : `⚠ ${msg.multiPartialCovered} (${ev.covered_count}/${ev.total_count})`;
    const uncovTxt = (ev.uncovered_calls && ev.uncovered_calls.length)
      ? ` <span style="color:#fda4af;font-size:11px;">(${msg.multiUncoveredLbl} ${ev.uncovered_calls.join(', ')})</span>`
      : '';

    const bandBtns = (ev.band_summaries || []).map((bs) => {
      const bAll = bs.reachable_count === bs.total_count;
      const borderCol = bs.recommended ? '#16a34a' : (bAll ? '#65a30d' : (bs.reachable_count > 0 ? '#d97706' : '#475569'));
      const bgCol = bs.recommended ? 'rgba(22,163,74,0.28)' : '#0a192e';
      return `<button type="button" onclick="window.${freqSetterName} && window.${freqSetterName}(${(bs.freq_mhz * 1000).toFixed(1)})"
        style="cursor:pointer;padding:2px 7px;border-radius:4px;font-size:11px;border:1px solid ${borderCol};background:${bgCol};color:#e6f1ff;">
        <strong>${bs.band}</strong>${bs.recommended ? ' ★' : ''} ${bs.reachable_count}/${bs.total_count} (${bs.min_snr.toFixed(0)}dB)
      </button>`;
    }).join('');

    const filteredPeers = (ev.peers || []).filter((p) => !onlyIn || (p.in_footprint && p.reachable));
    const rows = filteredPeers.length === 0
      ? `<tr><td colspan="9" class="muted-note">${msg.noMatchingPeers}</td></tr>`
      : filteredPeers.map((p) => {
          const ok = p.in_footprint && p.reachable;
          const badge = ok
            ? `<span class="badge good">${msg.multiOkBadge}</span>`
            : `<span class="badge bad">${msg.multiWeakBadge}</span>`;
          const pwrInfo = isOut ? p.peer_grid : `${Number(p.peer_power_w).toFixed(0)}W ${p.peer_antenna}`;
          return `<tr>
            <td><strong>${p.peer_callsign}</strong> <span class="muted-note">(${pwrInfo})</span></td>
            <td>${Math.round(p.distance_km)}km</td>
            <td><code>${p.target_zone}</code></td>
            <td>${p.reliability_pct}%</td>
            <td>${p.snr.toFixed(1)}dB</td>
            <td>${p.s_meter}</td>
            <td>${p.est_throughput_kbps > 0 ? p.est_throughput_kbps.toFixed(1) : '-'}</td>
            <td><strong>${p.best_band}</strong></td>
            <td>${badge}</td>
          </tr>`;
        }).join('');

    return `<div style="background:#081528;border:1px solid ${allOk ? 'rgba(22,163,74,0.45)' : 'rgba(245,158,11,0.45)'};border-radius:8px;padding:8px 10px;">
      <div style="display:flex;justify-content:space-between;align-items:center;gap:6px;flex-wrap:wrap;margin-bottom:6px;">
        <strong style="color:${isOut ? '#4ade80' : '#d8b4fe'};">${isOut ? '📤' : '📥'} ${title}</strong>
        <span><span class="badge ${badgeCol}">${statusTxt}</span>${uncovTxt}</span>
      </div>
      <div style="display:flex;gap:4px;flex-wrap:wrap;margin-bottom:6px;">${bandBtns}</div>
      <table class="band-table" style="font-size:11px;">
        <thead><tr><th>Station</th><th>Dist</th><th>Zone</th><th>REL</th><th>S/N</th><th>S</th><th>kbps</th><th>Best</th><th></th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;
  }

  window.hfPulseRefreshReachTab = async function () {
    const container = document.getElementById('reachTabContent');
    const sel = document.getElementById('reachAnchorSel');
    const mobiles = state.mobiles || [];
    if (!container || !sel || mobiles.length === 0) return;

    const anchorM = mobiles.find((m) => m.id === sel.value) || mobiles[0];
    if (!anchorM) return;

    const freqEl = document.getElementById('reachFreqInput');
    const modeEl = document.getElementById('reachModeSel');
    const antEl = document.getElementById('reachAntennaSel');
    const pwrEl = document.getElementById('reachPowerInput');
    const onlyInEl = document.getElementById('reachOnlyInFootprint');

    const freqKHz = freqEl ? (Number(freqEl.value) || anchorM.freq_khz || 7074) : (anchorM.freq_khz || 7074);
    const mode = modeEl ? (modeEl.value || 'HFIP12') : 'HFIP12';
    const antenna = antEl ? (antEl.value || anchorM.antenna || 'dipole') : (anchorM.antenna || 'dipole');
    const powerW = pwrEl ? (Number(pwrEl.value) || anchorM.power_w || 100) : (anchorM.power_w || 100);
    const onlyIn = onlyInEl ? Boolean(onlyInEl.checked) : false;

    const anchor = Object.assign({}, anchorM, { freq_khz: freqKHz, mode, antenna, power_w: powerW });
    const anchorCallUp = (anchor.callsign || '').toUpperCase();
    const peers = mobiles.filter((m) => (m.callsign || '').toUpperCase() !== anchorCallUp);

    try {
      const res = await fetch('/v1/predict/station-reach', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ station: anchor, peers })
      });
      if (!res.ok) return;
      const data = await res.json();
      const rc = data.reachability;
      if (!rc || !rc.outbound) return;

      container.innerHTML = buildReachTablePanel(rc.outbound, msg.multi1toNTitle, true, onlyIn, 'hfPulseSetReachFreq');

      const dockReach = document.getElementById('dockReach');
      if (dockReach && dockReach.classList.contains('active')) {
        mobileCoverageLayer.clearLayers();
        state.activeCoverage = null;
        state.activeRxCoverage = null;
        state.pinnedCoverages = [];

        const covRes = await fetch('/v1/predict/coverage?' + new URLSearchParams({
          lat: String(anchor.lat),
          lon: String(anchor.lon),
          freq_khz: String(anchor.freq_khz),
          power_w: String(anchor.power_w || 50),
          antenna: anchor.antenna || 'dipole',
          antenna_height_m: String(anchor.antenna_height_m || 10.0),
          attenuation_db: String(anchor.attenuation_db || 0),
          mode: anchor.mode
        }).toString());
        if (covRes.ok) {
          const cd = await covRes.json();
          if (cd && cd.coverage && cd.coverage.zones) {
            state.activeCoverage = buildCoverageEntry(`${msg.fwdTxTag} (${anchor.callsign})`, 'tx', cd.coverage, anchor.callsign);
            drawCoverageRings(cd.coverage, 'tx');
          }
        }
        for (const p of (rc.outbound.peers || [])) {
          const tier = classifySNRToTier(p.snr);
          const col = TIER_COLORS[tier] || TIER_COLORS.closed;
          const tip = `<strong>${rc.outbound.anchor_callsign} → ${p.peer_callsign}</strong> (${rc.outbound.current_band}) · ${Math.round(p.distance_km)} km · Zone: <code>${p.target_zone}</code> · S/N ${p.snr.toFixed(1)} dB · ${p.s_meter} · REL ${p.reliability_pct}%`;
          for (const lonShift of [0, 360]) {
            L.polyline([[anchor.lat, anchor.lon + lonShift], [p.peer_lat, p.peer_lon + lonShift]], {
              color: col,
              weight: p.in_footprint && p.reachable ? 3.2 : 1.8,
              dashArray: '8 4',
              opacity: p.in_footprint && p.reachable ? 0.95 : 0.6
            })
              .bindTooltip(tip)
              .addTo(mobileCoverageLayer);
          }
        }
      }
    } catch (_err) {
      // Ignore transient errors
    }
  };

  window.hfPulseRefreshInboundTab = async function () {
    const container = document.getElementById('inboundTabContent');
    const sel = document.getElementById('inboundAnchorSel');
    const mobiles = state.mobiles || [];
    if (!container || !sel || mobiles.length === 0) return;

    const anchorM = mobiles.find((m) => m.id === sel.value) || mobiles[0];
    if (!anchorM) return;

    const freqEl = document.getElementById('inboundFreqInput');
    const modeEl = document.getElementById('inboundModeSel');
    const onlyInEl = document.getElementById('inboundOnlyInFootprint');
    const freqKHz = freqEl ? (Number(freqEl.value) || anchorM.freq_khz || 7074) : (anchorM.freq_khz || 7074);
    const mode = modeEl ? (modeEl.value || 'HFIP12') : 'HFIP12';
    const onlyIn = onlyInEl ? Boolean(onlyInEl.checked) : false;

    const anchor = Object.assign({}, anchorM, { freq_khz: freqKHz, mode });
    const anchorCallUp = (anchor.callsign || '').toUpperCase();
    const peers = mobiles.filter((m) => (m.callsign || '').toUpperCase() !== anchorCallUp);

    try {
      const res = await fetch('/v1/predict/station-reach', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ station: anchor, peers })
      });
      if (!res.ok) return;
      const data = await res.json();
      const rc = data.reachability;
      if (!rc || !rc.inbound) return;

      container.innerHTML = buildReachTablePanel(rc.inbound, msg.multiNto1Title, false, onlyIn, 'hfPulseSetInboundFreq');

      const dockInbound = document.getElementById('dockInbound');
      if (dockInbound && dockInbound.classList.contains('active')) {
        mobileCoverageLayer.clearLayers();
        state.activeCoverage = null;
        state.activeRxCoverage = null;
        state.pinnedCoverages = [];

        const fetchCov = async (qs) => {
          const r = await fetch('/v1/predict/coverage?' + qs.toString());
          if (!r.ok) return null;
          const d = await r.json();
          return d && d.coverage && d.coverage.zones ? d.coverage : null;
        };

        for (const p of (rc.inbound.peers || [])) {
          const tier = classifySNRToTier(p.snr);
          const col = TIER_COLORS[tier] || TIER_COLORS.closed;
          const tip = `<strong>${p.peer_callsign} → ${rc.inbound.anchor_callsign}</strong> (${rc.inbound.current_band}) · ${Math.round(p.distance_km)} km · Zone: <code>${p.target_zone}</code> · S/N ${p.snr.toFixed(1)} dB · ${p.s_meter} · REL ${p.reliability_pct}%`;
          for (const lonShift of [0, 360]) {
            L.polyline([[anchor.lat, anchor.lon + lonShift], [p.peer_lat, p.peer_lon + lonShift]], {
              color: col,
              weight: p.in_footprint && p.reachable ? 3.2 : 1.8,
              dashArray: '4 5',
              opacity: p.in_footprint && p.reachable ? 0.95 : 0.6
            })
              .bindTooltip(tip)
              .addTo(mobileCoverageLayer);
          }
        }
        const peerCovs = await Promise.all(peers.slice(0, MAX_PINNED_COVERAGES).map((m) => fetchCov(new URLSearchParams({
          lat: String(m.lat),
          lon: String(m.lon),
          freq_khz: String(anchor.freq_khz),
          power_w: String(m.power_w || 50),
          antenna: m.antenna || 'whip',
          antenna_height_m: String(m.antenna_height_m || 2.5),
          attenuation_db: String(m.attenuation_db || 0),
          mode: anchor.mode
        }))));
        for (let i = 0; i < peerCovs.length; i++) {
          const pc = peerCovs[i];
          if (!pc) continue;
          const accent = PINNED_PALETTE[i % PINNED_PALETTE.length];
          state.pinnedCoverages.push(buildCoverageEntry(`📡 TX (${peers[i].callsign})`, 'pinned', pc, peers[i].callsign));
          drawCoverageRings(pc, 'pinned', accent, `${peers[i].callsign} (${pc.zones.band})`);
        }
      }
    } catch (_err) {
      // Ignore transient errors
    }
  };

  window.hfPulseSetCoverageViewMode = function (mode) {
    if (mode !== 'tx' && mode !== 'rx' && mode !== 'both') return;
    state.coverageViewMode = mode;
    syncCoverageViewModeButtons();
    renderMobileCoverageFromMeta();
  };

  window.hfPulseTogglePinCoverage = function (id) {
    if (!id) return;
    if (state.pinnedCoverageIds.has(id)) {
      state.pinnedCoverageIds.delete(id);
    } else {
      if (totalPinnedCount() >= MAX_PINNED_COVERAGES) {
        const stEl = document.getElementById('mobileSaveStatus');
        if (stEl) stEl.textContent = msg.overlayMaxAlert;
        return;
      }
      state.pinnedCoverageIds.add(id);
    }
    map.closePopup();
    renderPinnedOverlayStatus();
    renderMobileStationList();
    loadMobileStations();
    renderMobileCoverageFromMeta();
  };

  function buildCoverageEntry(label, role, cov, callsign) {
    const z = cov.zones;
    const tier1 = z.coverage_tier || classifySNRToTier(z.est_one_hop_snr_db);
    return {
      label: label,
      callsign: (callsign || '').toUpperCase(),
      role: role,
      lat: cov.lat,
      lon: cov.lon,
      band: z.band,
      freqMHz: z.freq_mhz,
      groundKM: z.ground_wave_km,
      skipKM: z.skip_zone_outer_km,
      oneHopKM: z.one_hop_outer_km,
      twoHopKM: z.two_hop_outer_km,
      nvis: z.nvis_active,
      snr1: z.est_one_hop_snr_db,
      cn1: z.est_one_hop_cn_db,
      field1: z.est_one_hop_field_dbuvm,
      kbps1: z.est_one_hop_kbps || 0,
      tier1: tier1
    };
  }

  function drawCoverageRings(cov, role, accentColor, labelText) {
    const z = cov.zones;
    const tier1 = z.coverage_tier || classifySNRToTier(z.est_one_hop_snr_db);
    const tier2 = stepDownTier(tier1);
    const tierColor = TIER_COLORS[tier1] || TIER_COLORS.good;
    const twoHopColor = TIER_COLORS[tier2] || TIER_COLORS.marginal;
    const isRx = role === 'rx';
    const isPinned = role === 'pinned';
    const ringAccent = accentColor || (isRx ? '#d8b4fe' : '#38bdf8');
    const oneHopDash = isRx ? '9 5' : (isPinned ? '6 4' : null);
    const twoHopDash = isRx ? '6 6' : '5 6';
    const fillScale = isRx ? 0.65 : (isPinned ? 0.45 : 1.0);

    for (const lonShift of [0, 360]) {
      const center = [cov.lat, cov.lon + lonShift];
      if (z.two_hop_outer_km > 0) {
        L.circle(center, {
          radius: z.two_hop_outer_km * 1000,
          color: isPinned || isRx ? ringAccent : twoHopColor,
          weight: isPinned || isRx ? 1.5 : 1.3,
          dashArray: twoHopDash,
          fillColor: twoHopColor,
          fillOpacity: 0.08 * fillScale,
          interactive: false
        }).addTo(mobileCoverageLayer);
      }
      if (z.one_hop_outer_km > 0) {
        L.circle(center, {
          radius: z.one_hop_outer_km * 1000,
          color: isPinned || isRx ? ringAccent : tierColor,
          weight: isPinned || isRx ? 2.2 : 2.0,
          dashArray: oneHopDash,
          fillColor: tierColor,
          fillOpacity: 0.16 * fillScale,
          interactive: false
        }).addTo(mobileCoverageLayer);
      }
      if (!z.nvis_active && z.skip_zone_outer_km > z.ground_wave_km) {
        L.circle(center, {
          radius: z.skip_zone_outer_km * 1000,
          color: TIER_COLORS.closed,
          weight: 1.4,
          dashArray: '6 5',
          fillColor: '#162032',
          fillOpacity: 0.30 * fillScale,
          interactive: false
        }).addTo(mobileCoverageLayer);
      }
      L.circle(center, {
        radius: z.ground_wave_km * 1000,
        color: isPinned || isRx ? ringAccent : TIER_COLORS.strong,
        weight: 2.0,
        dashArray: isPinned || isRx ? '5 4' : null,
        fillColor: TIER_COLORS.strong,
        fillOpacity: 0.24 * fillScale,
        interactive: false
      }).addTo(mobileCoverageLayer);

      if (isPinned && labelText && lonShift === 0) {
        const badgeIcon = L.divIcon({
          className: '',
          html: `<div style="background:#081528;color:${ringAccent};border:1px solid ${ringAccent};border-radius:4px;padding:1px 5px;font-size:10px;font-weight:700;white-space:nowrap;box-shadow:0 1px 4px rgba(0,0,0,0.6);">👁 ${labelText}</div>`,
          iconSize: [0, 0],
          iconAnchor: [-8, 12]
        });
        L.marker(center, { icon: badgeIcon, interactive: false }).addTo(mobileCoverageLayer);
      }
    }
  }

  window.hfPulseSelectMobileFreq = function (freqKHz) {
    const inp = document.getElementById('mobFreqInput');
    const form = document.getElementById('mobileSimForm');
    if (inp && form) {
      inp.value = String(freqKHz);
      form.requestSubmit();
    }
  };

  async function renderMobileCoverageFromMeta() {
    mobileCoverageLayer.clearLayers();
    state.activeCoverage = null;
    state.activeRxCoverage = null;
    state.pinnedCoverages = [];
    syncCoverageViewModeButtons();

    const meta = document.getElementById('mobileCoverageMeta');
    const dockMobile = document.getElementById('dockMobile');
    if (!meta || !dockMobile || !dockMobile.classList.contains('active')) return;

    const hasRx = meta.dataset.hasRx === '1' && Boolean(meta.dataset.rxLat) && Boolean(meta.dataset.rxLon);
    const showTx = state.coverageViewMode === 'tx' || state.coverageViewMode === 'both' || !hasRx;
    const showRx = hasRx && (state.coverageViewMode === 'rx' || state.coverageViewMode === 'both');

    const txParams = new URLSearchParams({
      lat: meta.dataset.lat || '35.65',
      lon: meta.dataset.lon || '139.75',
      freq_khz: meta.dataset.freqKhz || '7074',
      power_w: meta.dataset.powerW || '50',
      antenna: meta.dataset.antenna || 'whip',
      antenna_height_m: meta.dataset.heightM || '2.5',
      attenuation_db: meta.dataset.attenDb || '3.0',
      mode: meta.dataset.mode || 'HFIP12'
    });

    const rxParams = hasRx ? new URLSearchParams({
      lat: meta.dataset.rxLat,
      lon: meta.dataset.rxLon,
      freq_khz: meta.dataset.freqKhz || '7074',
      power_w: meta.dataset.rxPowerW || '100',
      antenna: meta.dataset.rxAntenna || 'dipole',
      antenna_height_m: meta.dataset.rxHeightM || '10.0',
      attenuation_db: meta.dataset.rxAttenDb || '1.0',
      mode: meta.dataset.mode || 'HFIP12'
    }) : null;

    const activeTxCallUp = (meta.dataset.callsign || '').toUpperCase();
    const activeRxCallUp = (meta.dataset.rxCallsign || '').toUpperCase();
    const pinnedSpecs = collectPinnedOverlaySpecs(Number(meta.dataset.freqKhz) || 7074, meta.dataset.mode || 'HFIP12');
    renderPinnedOverlayStatus();

    try {
      const fetchCov = async (qs) => {
        const res = await fetch('/v1/predict/coverage?' + qs.toString());
        if (!res.ok) return null;
        const d = await res.json();
        return d && d.coverage && d.coverage.zones ? d.coverage : null;
      };

      const [txCov, rxCov, ...pinnedCovs] = await Promise.all([
        fetchCov(txParams),
        showRx && rxParams ? fetchCov(rxParams) : Promise.resolve(null),
        ...pinnedSpecs.map((sp) => fetchCov(new URLSearchParams({
          lat: String(sp.lat),
          lon: String(sp.lon),
          freq_khz: String(sp.freq_khz),
          power_w: String(sp.power_w),
          antenna: sp.antenna,
          antenna_height_m: String(sp.antenna_height_m),
          attenuation_db: String(sp.attenuation_db),
          mode: sp.mode
        })))
      ]);

      if (!txCov) return;
      const z = txCov.zones;
      const tier1 = z.coverage_tier || classifySNRToTier(z.est_one_hop_snr_db);

      if (showTx) {
        state.activeCoverage = buildCoverageEntry(`${msg.fwdTxTag} (${meta.dataset.callsign || 'Station'})`, 'tx', txCov, meta.dataset.callsign || '');
        drawCoverageRings(txCov, 'tx');
      }
      if (showRx && rxCov) {
        state.activeRxCoverage = buildCoverageEntry(`${msg.revTxTag} (${meta.dataset.rxCallsign || 'Partner'})`, 'rx', rxCov, meta.dataset.rxCallsign || '');
        drawCoverageRings(rxCov, 'rx');
      }
      for (let i = 0; i < pinnedSpecs.length; i++) {
        const pc = pinnedCovs[i];
        if (!pc) continue;
        const sp = pinnedSpecs[i];
        const accent = PINNED_PALETTE[i % PINNED_PALETTE.length];
        const hopInfo = pc.zones.one_hop_outer_km > 0 ? `~${Math.round(pc.zones.one_hop_outer_km)}km` : `${Math.round(pc.zones.ground_wave_km)}km`;
        state.pinnedCoverages.push(buildCoverageEntry(`👁 ${sp.callsign}`, 'pinned', pc, sp.callsign));
        drawCoverageRings(pc, 'pinned', accent, `${sp.callsign} ${pc.zones.band} (${hopInfo})`);
      }

      // Draw From -> To great-circle link simultaneously over coverage rings when partner station is selected
      if (hasRx) {
        const rxLat = Number(meta.dataset.rxLat);
        const rxLon = Number(meta.dataset.rxLon);
        if (!Number.isNaN(rxLat) && !Number.isNaN(rxLon)) {
          const linkSNR = Number(meta.dataset.rxSnr);
          const linkTier = Number.isNaN(linkSNR) ? tier1 : classifySNRToTier(linkSNR);
          const linkCol = TIER_COLORS[linkTier] || TIER_COLORS.good;
          const linkTip = `<strong>${meta.dataset.callsign || 'TX'} ↔ ${meta.dataset.rxCallsign || 'RX'}</strong> · ${meta.dataset.rxDist || '?'} km · Zone: <code>${meta.dataset.rxZone || '-'}</code> · S/N ${meta.dataset.rxSnr || '-'} dB · REL ${meta.dataset.rxRel || '-'}%`;
          for (const lonShift of [0, 360]) {
            L.polyline([[txCov.lat, txCov.lon + lonShift], [rxLat, rxLon + lonShift]], {
              color: linkCol,
              weight: 3.0,
              dashArray: '8 5',
              opacity: 0.95
            })
              .bindTooltip(linkTip)
              .addTo(mobileCoverageLayer);
          }

          // Draggable RX Partner Pin
          const matchedRx = (state.mobiles || []).find((x) => (x.callsign || '').toUpperCase() === activeRxCallUp);
          const isRxLocked = matchedRx ? Boolean(matchedRx.locked) : false;
          const rxSpd = matchedRx ? (Number(matchedRx.speed_kmh) || 0) : 0;
          const rxEmoji = rxSpd <= 0 ? '📡' : '🚗';
          const rxPinTip = `
            <div style="font-size:11px;line-height:1.4;">
              <strong>${rxEmoji} ${msg.revTxTag}: ${meta.dataset.rxCallsign}</strong> (${rxLat.toFixed(2)}, ${rxLon.toFixed(2)})<br/>
              ${meta.dataset.rxPowerW || '100'}W · ${meta.dataset.rxAntenna || 'dipole'} (${meta.dataset.rxHeightM || '10'}m) · Atten ${meta.dataset.rxAttenDb || '1'} dB
              ${rxCov ? `<br/>Ground: 0–${rxCov.zones.ground_wave_km} km · 1-Hop: ${rxCov.zones.one_hop_outer_km > 0 ? '~' + rxCov.zones.one_hop_outer_km + ' km' : 'Closed'} (${rxCov.zones.est_one_hop_s_meter})` : ''}
            </div>`;
          const rxPin = L.marker([rxLat, rxLon], {
            draggable: !isRxLocked,
            icon: makePinIcon(`${rxEmoji}${isRxLocked ? '🔒' : ''} ${meta.dataset.rxCallsign}`, 'dx-pin')
          })
            .bindTooltip(rxPinTip, { direction: 'top', offset: [0, -10] })
            .addTo(mobileCoverageLayer);

          rxPin.on('dragend', async () => {
            const pos = rxPin.getLatLng();
            const clampedLat = Math.max(-85, Math.min(85, pos.lat));
            const normLon = ((pos.lng + 180) % 360 + 360) % 360 - 180;
            const rLatEl = document.getElementById('mobRxLatInput');
            const rLonEl = document.getElementById('mobRxLonInput');
            const form = document.getElementById('mobileSimForm');
            if (rLatEl && rLonEl && form) {
              rLatEl.value = clampedLat.toFixed(4);
              rLonEl.value = normLon.toFixed(4);
              if (matchedRx) {
                await window.hfPulseSaveRxStation(form);
                return;
              }
              form.requestSubmit();
            }
          });
        }
      }

      // Draggable TX Station Coverage Pin with heading vector & RF equipment hover tooltip
      const speedKmh = Number(meta.dataset.speedKmh) || 0;
      const headingDeg = Number(meta.dataset.headingDeg) || 0;
      const isFixed = speedKmh <= 0;
      const iconEmoji = isFixed ? '📡' : '🚗';
      const motionText = isFixed ? `${msg.fixedLabel} (0 km/h)` : `${msg.mobileLabel} ${speedKmh.toFixed(0)} km/h · ${headingDeg.toFixed(0)}°`;

      if (!isFixed) {
        const rad = (headingDeg * Math.PI) / 180;
        const vecLenDeg = Math.min(4.5, Math.max(1.2, speedKmh / 30.0));
        const dLat = Math.cos(rad) * vecLenDeg;
        const dLon = (Math.sin(rad) * vecLenDeg) / Math.max(0.25, Math.cos((txCov.lat * Math.PI) / 180));
        for (const lonShift of [0, 360]) {
          L.polyline([[txCov.lat, txCov.lon + lonShift], [txCov.lat + dLat, txCov.lon + lonShift + dLon]], {
            color: '#22c55e',
            weight: 2.6,
            dashArray: '4 4'
          }).addTo(mobileCoverageLayer);
        }
      }

      const pinTooltipHTML = `
        <div style="font-size:11px;line-height:1.4;">
          <strong>${iconEmoji} ${msg.fwdTxTag}: ${meta.dataset.callsign || 'STA'}</strong> (${txCov.grid}) · ${motionText}<br/>
          ${Number(txCov.freq_khz).toFixed(1)} kHz (${z.band}) · ${Number(txCov.power_w).toFixed(0)}W · ${meta.dataset.mode || 'HFIP12'}<br/>
          Ant: ${txCov.antenna || 'whip'} (${txCov.antenna_height_m}m) · Atten: ${txCov.attenuation_db} dB<br/>
          Ground: 0–${z.ground_wave_km} km · 1-Hop: ${z.one_hop_outer_km > 0 ? '~' + z.one_hop_outer_km + ' km' : 'Closed'} (${z.est_one_hop_s_meter})
        </div>`;
      const matchedMob = (state.mobiles || []).find((x) => (x.callsign || '').toUpperCase() === activeTxCallUp);
      const isPinLocked = matchedMob ? Boolean(matchedMob.locked) : false;

      const pin = L.marker([txCov.lat, txCov.lon], {
        draggable: !isPinLocked,
        icon: makePinIcon(`${iconEmoji}${isPinLocked ? '🔒' : ''} ${meta.dataset.callsign || 'STA'}`, 'qth-pin')
      })
        .bindTooltip(pinTooltipHTML, { direction: 'top', offset: [0, -10] })
        .addTo(mobileCoverageLayer);

      pin.on('contextmenu', (ev) => {
        if (ev.originalEvent) {
          ev.originalEvent.preventDefault();
          ev.originalEvent.stopPropagation();
        }
        const freqEl = document.getElementById('mobFreqInput');
        if (freqEl) {
          freqEl.focus();
          freqEl.select();
        }
      });

      pin.on('dragend', async () => {
        const pos = pin.getLatLng();
        const clampedLat = Math.max(-85, Math.min(85, pos.lat));
        const normLon = ((pos.lng + 180) % 360 + 360) % 360 - 180;
        const latEl = document.getElementById('mobLatInput');
        const lonEl = document.getElementById('mobLonInput');
        const form = document.getElementById('mobileSimForm');
        if (latEl && lonEl && form) {
          latEl.value = clampedLat.toFixed(4);
          lonEl.value = normLon.toFixed(4);
          const fd = new FormData(form);
          const call = String(fd.get('callsign') || '').trim().toUpperCase();
          if (call && (state.mobiles || []).some((m) => (m.callsign || '').toUpperCase() === call)) {
            await window.hfPulseSaveMobile(form);
          }
          if (state.showQTH && state.txCallsign && state.txCallsign.toUpperCase() === call) {
            state.txLat = clampedLat;
            state.txLon = normLon;
            state.txGrid = latLonToGrid4(clampedLat, normLon);
            triggerVOACAPRefresh();
          }
          if (state.showDX && state.rxCallsign && state.rxCallsign.toUpperCase() === call) {
            state.rxLat = clampedLat;
            state.rxLon = normLon;
            state.rxGrid = latLonToGrid4(clampedLat, normLon);
            triggerVOACAPRefresh();
          }
          form.requestSubmit();
        }
      });
    } catch (_err) {
      // Ignore transient errors
    }
  }

  window.hfPulseOpenMobileSim = function (qs, focusFreq) {
    const mobileTab = document.querySelector('.dock-tab[data-tab="mobile"]');
    if (mobileTab) mobileTab.click();
    if (focusFreq) {
      state.pendingFocusFreq = true;
    }
    if (window.htmx) {
      window.htmx.ajax('GET', `/ui/components/mobile-sim?${qs}`, {
        target: '#dockMobileBody',
        swap: 'innerHTML'
      });
    }
    map.closePopup();
  };

  window.hfPulseToggleLock = async function (id) {
    const m = (state.mobiles || []).find((x) => x.id === id);
    if (!m) return;
    const payload = Object.assign({}, m, { locked: !m.locked });
    try {
      const res = await fetch('/v1/mobiles', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      if (res.ok) {
        map.closePopup();
        await loadMobileStations();
        renderMobileCoverageFromMeta();
      }
    } catch (_err) {
      // Ignore transient errors
    }
  };

  window.hfPulseDeleteMobile = async function (id) {
    if (!id) return;
    try {
      const res = await fetch('/v1/mobiles/' + encodeURIComponent(id), { method: 'DELETE' });
      if (res.ok) {
        loadMobileStations();
      }
    } catch (_err) {
      // Ignore transient errors
    }
  };

  function renderMobileStationList() {
    const container = document.getElementById('mobileStationList');
    if (!container) return;
    const mobiles = state.mobiles || [];
    if (!mobiles.length) {
      container.innerHTML = `<p class="muted-note">${msg.noMobiles}</p>`;
      return;
    }
    const meta = document.getElementById('mobileCoverageMeta');
    const activeCall = meta ? (meta.dataset.callsign || '').toUpperCase() : '';

    let html = `<table class="band-table"><thead><tr>
      <th>Call</th><th>Motion</th><th>Grid / Pos</th><th>kHz</th><th>W</th><th>Ant (H/Att)</th><th>Mode</th><th></th>
    </tr></thead><tbody>`;
    for (const m of mobiles) {
      const spd = Number(m.speed_kmh) || 0;
      const hdg = Number(m.heading_deg) || 0;
      const isFixed = spd <= 0;
      const iconEmoji = isFixed ? '📡' : '🚗';
      const motionBadge = isFixed
        ? `<span class="badge">${msg.fixedLabel} 0km/h</span>`
        : `<span class="badge good">${msg.mobileLabel} ${spd.toFixed(0)}km/h · ${hdg.toFixed(0)}°</span>`;

      const qs = new URLSearchParams({
        callsign: m.callsign || '',
        lat: String(m.lat || 35.65),
        lon: String(m.lon || 139.75),
        freq_khz: String(m.freq_khz || 7074),
        power_w: String(m.power_w || 50),
        antenna: m.antenna || 'whip',
        antenna_height_m: String(m.antenna_height_m || 2.5),
        attenuation_db: String(m.attenuation_db || 0),
        heading_deg: String(hdg),
        speed_kmh: String(spd),
        mode: m.mode || 'HFIP12'
      }).toString();
      const isActive = (m.callsign || '').toUpperCase() === activeCall;
      const isPinnedCov = state.pinnedCoverageIds.has(m.id);
      const isQTH = state.showQTH && state.txCallsign && state.txCallsign === m.callsign;
      const isDX = state.showDX && state.rxCallsign && state.rxCallsign === m.callsign;
      const safeCall = String(m.callsign || '').replace(/'/g, '');
      const safeAnt = String(m.antenna || 'whip').replace(/'/g, '');
      const safeMode = String(m.mode || 'HFIP12').replace(/'/g, '');
      html += `<tr style="${isActive ? 'background:rgba(34,197,94,0.16);' : ''}">
        <td><strong>${iconEmoji} ${m.callsign}</strong></td>
        <td>${motionBadge}</td>
        <td><code>${m.grid}</code> (${Number(m.lat).toFixed(2)}, ${Number(m.lon).toFixed(2)})</td>
        <td>${Number(m.freq_khz).toFixed(1)}</td>
        <td>${Number(m.power_w).toFixed(0)}W</td>
        <td>${m.antenna} (${m.antenna_height_m}m / ${m.attenuation_db}dB)</td>
        <td><span class="badge">${m.mode}</span></td>
        <td style="white-space:nowrap;">
          <button type="button" onclick="window.hfPulseOpenMobileSim('${qs}')" style="background:#22c55e;color:#04101d;border:none;border-radius:4px;padding:2px 6px;font-size:11px;font-weight:700;cursor:pointer;">${msg.showCoverage}</button>
          <button type="button" onclick="window.hfPulseTogglePinCoverage('${m.id}')" style="background:${isPinnedCov ? 'rgba(192,132,252,0.32)' : 'rgba(148,163,184,0.18)'};color:${isPinnedCov ? '#f3e8ff' : '#cbd5e1'};border:1px solid ${isPinnedCov ? '#c084fc' : 'rgba(148,163,184,0.35)'};border-radius:4px;padding:2px 6px;font-size:11px;cursor:pointer;margin-left:3px;">${isPinnedCov ? msg.pinCovOn : msg.pinCovOff}</button>
          <button type="button" onclick="window.hfPulseToggleLock('${m.id}')" style="background:${m.locked ? 'rgba(250,204,21,0.22)' : 'rgba(148,163,184,0.18)'};color:${m.locked ? '#fde047' : '#cbd5e1'};border:1px solid ${m.locked ? 'rgba(250,204,21,0.45)' : 'rgba(148,163,184,0.35)'};border-radius:4px;padding:2px 6px;font-size:11px;cursor:pointer;margin-left:3px;">${m.locked ? msg.unlockBtn : msg.lockBtn}</button>
          <button type="button" onclick="window.hfPulseAssignStationTo24h('qth','${safeCall}','${m.grid}',${Number(m.power_w) || 50},'${safeAnt}',${Number(m.antenna_height_m) || 2.5},${Number(m.attenuation_db) || 0},'${safeMode}',${Number(m.lat)},${Number(m.lon)})" style="background:${isQTH ? '#f43f5e' : '#0ea5e9'};color:#04101d;border:none;border-radius:4px;padding:2px 6px;font-size:11px;font-weight:700;cursor:pointer;margin-left:3px;">${isQTH ? msg.clearQTHBtn : msg.setAsQTH}</button>
          <button type="button" onclick="window.hfPulseAssignStationTo24h('dx','${safeCall}','${m.grid}',0,'',0,0,'',${Number(m.lat)},${Number(m.lon)})" style="background:${isDX ? '#f43f5e' : '#f59e0b'};color:#04101d;border:none;border-radius:4px;padding:2px 6px;font-size:11px;font-weight:700;cursor:pointer;margin-left:3px;">${isDX ? msg.clearDXBtn : msg.setAsDX}</button>
          <button type="button" onclick="window.hfPulseDeleteMobile('${m.id}')" style="background:rgba(244,63,94,0.2);color:#fda4af;border:1px solid rgba(244,63,94,0.4);border-radius:4px;padding:2px 6px;font-size:11px;cursor:pointer;margin-left:3px;">${msg.deleteBtn}</button>
        </td>
      </tr>`;
    }
    html += '</tbody></table>';
    container.innerHTML = html;
  }

  function renderMobileMarkersFromState() {
    mobileLayer.clearLayers();
    if (!isChecked('layerMobiles')) return;
    const mobiles = state.mobiles || [];
    for (const m of mobiles) {
        const spd = Number(m.speed_kmh) || 0;
        const hdg = Number(m.heading_deg) || 0;
        const isFixed = spd <= 0;
        const iconEmoji = isFixed ? '📡' : '🚗';
        const markerColor = isFixed ? '#38bdf8' : '#22c55e';
        const motionText = isFixed ? `${msg.fixedLabel} (0 km/h)` : `${msg.mobileLabel} ${spd.toFixed(0)} km/h · ${hdg.toFixed(0)}°`;

        const qs = new URLSearchParams({
          callsign: m.callsign || '',
          lat: String(m.lat || 35.65),
          lon: String(m.lon || 139.75),
          freq_khz: String(m.freq_khz || 7074),
          power_w: String(m.power_w || 50),
          antenna: m.antenna || 'whip',
          antenna_height_m: String(m.antenna_height_m || 2.5),
          attenuation_db: String(m.attenuation_db || 0),
          heading_deg: String(hdg),
          speed_kmh: String(spd),
          mode: m.mode || 'HFIP12'
        }).toString();

        const safeCall = String(m.callsign || '').replace(/'/g, '');
        const safeAnt = String(m.antenna || 'whip').replace(/'/g, '');
        const safeMode = String(m.mode || 'HFIP12').replace(/'/g, '');
        const isQTH = state.showQTH && state.txCallsign && state.txCallsign === m.callsign;
        const isDX = state.showDX && state.rxCallsign && state.rxCallsign === m.callsign;
        const isLocked = Boolean(m.locked);
        const isPinnedCov = state.pinnedCoverageIds.has(m.id);
        const popupHTML = `
          <div style="font-size:12px;line-height:1.45;min-width:235px;">
            <strong>${iconEmoji} ${m.callsign}</strong> ${m.name ? '— ' + m.name : ''}${isLocked ? ` <span style="color:#fde047;font-size:10px;">${msg.lockedTag}</span>` : ''}<br/>
            <span>${motionText} · Grid <code>${m.grid}</code></span><br/>
            <span>${Number(m.freq_khz).toFixed(1)} kHz · ${m.power_w}W · ${m.antenna} (${m.antenna_height_m}m)</span><br/>
            <span style="color:#64748b;">${m.mode} · Atten ${m.attenuation_db} dB</span><br/>
            <div style="margin-top:6px;display:flex;gap:5px;flex-wrap:wrap;">
              <button type="button" onclick="window.hfPulseOpenMobileSim('${qs}')" style="background:${markerColor};color:#04101d;border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${msg.openMobileSim}</button>
              <button type="button" onclick="window.hfPulseTogglePinCoverage('${m.id}')" style="background:${isPinnedCov ? '#c084fc' : '#475569'};color:${isPinnedCov ? '#04101d' : '#f8fafc'};border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${isPinnedCov ? msg.pinCovOn : msg.pinCovOff}</button>
              <button type="button" onclick="window.hfPulseToggleLock('${m.id}')" style="background:${isLocked ? '#facc15' : '#475569'};color:${isLocked ? '#04101d' : '#f8fafc'};border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${isLocked ? msg.unlockBtn : msg.lockBtn}</button>
              <button type="button" onclick="window.hfPulseAssignStationTo24h('qth','${safeCall}','${m.grid}',${Number(m.power_w) || 50},'${safeAnt}',${Number(m.antenna_height_m) || 2.5},${Number(m.attenuation_db) || 0},'${safeMode}',${Number(m.lat)},${Number(m.lon)})" style="background:${isQTH ? '#f43f5e' : '#0ea5e9'};color:#04101d;border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${isQTH ? msg.clearQTHBtn : msg.setAsQTH}</button>
              <button type="button" onclick="window.hfPulseAssignStationTo24h('dx','${safeCall}','${m.grid}',0,'',0,0,'',${Number(m.lat)},${Number(m.lon)})" style="background:${isDX ? '#f43f5e' : '#f59e0b'};color:#04101d;border:none;border-radius:4px;padding:3px 7px;font-weight:700;cursor:pointer;">${isDX ? msg.clearDXBtn : msg.setAsDX}</button>
            </div>
          </div>`;

        const mobTooltipHTML = `
          <div style="font-size:11px;line-height:1.4;">
            <strong>${iconEmoji} ${m.callsign}</strong>${m.name ? ' — ' + m.name : ''} (${m.grid})${isLocked ? ' · ' + msg.lockedTag : ''}<br/>
            ${motionText} · ${Number(m.freq_khz).toFixed(1)} kHz · ${Number(m.power_w).toFixed(0)}W · ${m.mode}<br/>
            Ant: ${m.antenna} (${m.antenna_height_m}m) · Atten: ${m.attenuation_db} dB
          </div>`;

        const dotIcon = L.divIcon({
          className: '',
          html: `<div style="width:14px;height:14px;border-radius:50%;background:${markerColor};border:2px solid ${isLocked ? '#facc15' : '#ffffff'};box-shadow:0 0 6px ${markerColor};cursor:${isLocked ? 'pointer' : 'grab'};"></div>`,
          iconSize: [14, 14],
          iconAnchor: [7, 7]
        });

        for (const lonShift of [0, 360]) {
          if (!isFixed) {
            const rad = (hdg * Math.PI) / 180;
            const vecLenDeg = Math.min(3.0, Math.max(0.9, spd / 35.0));
            const dLat = Math.cos(rad) * vecLenDeg;
            const dLon = (Math.sin(rad) * vecLenDeg) / Math.max(0.25, Math.cos((m.lat * Math.PI) / 180));
            L.polyline([[m.lat, m.lon + lonShift], [m.lat + dLat, m.lon + lonShift + dLon]], {
              color: markerColor,
              weight: 2.0,
              opacity: 0.85
            }).addTo(mobileLayer);
          }
          const mk = L.marker([m.lat, m.lon + lonShift], {
            draggable: !isLocked,
            icon: dotIcon
          })
            .bindTooltip(mobTooltipHTML, { direction: 'top', offset: [0, -8] })
            .bindPopup(popupHTML)
            .addTo(mobileLayer);

          mk.on('contextmenu', (ev) => {
            if (ev.originalEvent) {
              ev.originalEvent.preventDefault();
              ev.originalEvent.stopPropagation();
            }
            window.hfPulseOpenMobileSim(qs, true);
          });

          mk.on('dragend', async () => {
            const pos = mk.getLatLng();
            const clampedLat = Math.max(-85, Math.min(85, pos.lat));
            const normLon = ((pos.lng + 180) % 360 + 360) % 360 - 180;
            const updatedPayload = {
              id: m.id,
              callsign: m.callsign,
              name: m.name || '',
              vehicle_type: m.vehicle_type || (isFixed ? 'fixed' : 'vehicle'),
              lat: clampedLat,
              lon: normLon,
              freq_khz: m.freq_khz || 7074,
              power_w: m.power_w || 50,
              antenna: m.antenna || 'whip',
              antenna_height_m: m.antenna_height_m || 2.5,
              attenuation_db: m.attenuation_db || 0,
              heading_deg: hdg,
              speed_kmh: spd,
              mode: m.mode || 'HFIP12'
            };
            try {
              const ures = await fetch('/v1/mobiles', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(updatedPayload)
              });
              if (ures.ok) {
                const saved = await ures.json();
                const callUp = (saved.callsign || '').toUpperCase();
                if (state.showQTH && state.txCallsign && state.txCallsign.toUpperCase() === callUp) {
                  state.txLat = saved.lat;
                  state.txLon = saved.lon;
                  state.txGrid = saved.grid;
                  renderQTHDXPins();
                  triggerVOACAPRefresh();
                  refreshConcentricZones();
                }
                if (state.showDX && state.rxCallsign && state.rxCallsign.toUpperCase() === callUp) {
                  state.rxLat = saved.lat;
                  state.rxLon = saved.lon;
                  state.rxGrid = saved.grid;
                  renderQTHDXPins();
                  triggerVOACAPRefresh();
                }
                const meta = document.getElementById('mobileCoverageMeta');
                if (meta && (meta.dataset.callsign || '').toUpperCase() === callUp) {
                  const latEl = document.getElementById('mobLatInput');
                  const lonEl = document.getElementById('mobLonInput');
                  const form = document.getElementById('mobileSimForm');
                  if (latEl && lonEl && form) {
                    latEl.value = saved.lat.toFixed(4);
                    lonEl.value = saved.lon.toFixed(4);
                    form.requestSubmit();
                  }
                }
                loadMobileStations();
              }
            } catch (_err) {
              // Ignore transient errors
            }
          });
        }
      }
  }

  async function loadMobileStations() {
    try {
      const res = await fetch('/v1/mobiles');
      if (!res.ok) return;
      const data = await res.json();
      state.mobiles = data.mobiles || [];
      renderMobileStationList();
      renderPinnedOverlayStatus();
      populateSimStationSelects();
      populateReachAnchorSelect();
      populateVoacapStationSelects();
      renderMobileMarkersFromState();
      refreshReachAndInboundTabs(true);
    } catch (_err) {
      // Ignore transient errors
    }
  }

  window.hfPulseImportStationsCSV = async function (input) {
    if (!input || !input.files || !input.files.length) return;
    const statusEl = document.getElementById('stationImportStatus');
    try {
      const text = await input.files[0].text();
      const res = await fetch('/v1/stations/import?japan_only=true', {
        method: 'POST',
        headers: { 'Content-Type': 'text/csv' },
        body: text
      });
      const data = await res.json();
      if (!res.ok) {
        if (statusEl) statusEl.textContent = 'Import error: ' + (data.error || res.status);
        return;
      }
      if (statusEl) statusEl.textContent = `${msg.importedPrefix}${data.imported}${msg.importedSuffix}`;
      loadReferenceStations();
    } catch (err) {
      if (statusEl) statusEl.textContent = 'Import failed: ' + err.message;
    }
  };

  function getQTHSettings() {
    const pwrEl = document.getElementById('powerInput');
    const antEl = document.getElementById('antennaInput');
    const bandEl = document.getElementById('bandSelect');
    const modeEl = document.getElementById('modeSelect');
    const voacapModeEl = document.querySelector('#dockVoacapBody select[name="mode"]');
    const bandCenters = {
      '80m': '3.6', '60m': '5.3', '40m': '7.1', '30m': '10.1',
      '20m': '14.2', '17m': '18.1', '15m': '21.2', '12m': '24.9', '10m': '28.4'
    };
    const band = (bandEl && bandEl.value) ? bandEl.value : '20m';
    const freqMHz = bandCenters[band] || '14.2';
    const powerW = pwrEl ? (Number(pwrEl.value) || 100) : 100;
    const antenna = antEl ? (antEl.options[antEl.selectedIndex]?.text || antEl.value) : 'Yagi';
    const mode = (voacapModeEl && voacapModeEl.value)
      ? voacapModeEl.options[voacapModeEl.selectedIndex]?.text || voacapModeEl.value
      : ((modeEl && modeEl.value) ? modeEl.value : 'SSB (2.4 kHz)');
    return { band, freqMHz, powerW, antenna, mode };
  }

  function buildQTHTooltipHTML(lat, lon) {
    const cfg = getQTHSettings();
    return `
      <div style="font-size:11px;line-height:1.4;">
        <strong>📍 QTH ${state.txGrid}</strong> (${lat.toFixed(2)}, ${lon.toFixed(2)})<br/>
        ${cfg.band} (${cfg.freqMHz} MHz) · ${cfg.powerW}W · ${cfg.mode}<br/>
        Ant: ${cfg.antenna}
      </div>`;
  }

  function updateQTHTooltip() {
    if (!qthMarker) return;
    const pos = qthMarker.getLatLng();
    qthMarker.setTooltipContent(buildQTHTooltipHTML(pos.lat, pos.lng));
  }

  function renderQTHDXPins() {
    qthDxLayer.clearLayers();
    qthMarker = null;
    dxMarker = null;
    if (!state.showQTH && !state.showDX) return;
    const txLL = (state.txLat !== null && state.txLon !== null) ? [state.txLat, state.txLon] : (gridToLatLon(state.txGrid) || [35.5, 139.0]);
    const rxLL = (state.rxLat !== null && state.rxLon !== null) ? [state.rxLat, state.rxLon] : (gridToLatLon(state.rxGrid) || [37.5, -123.0]);

    // Shift DX longitude to nearest wrap relative to QTH so great-circle preview looks natural on Pacific view
    let rxLonAdj = rxLL[1];
    if (txLL[1] > 60 && rxLonAdj < -30) rxLonAdj += 360;

    const btnStyle = 'display:block;width:100%;text-align:left;background:#0f2038;color:#e6f1ff;border:1px solid rgba(244,63,94,0.4);border-radius:5px;padding:4px 8px;margin-top:4px;font-size:12px;cursor:pointer;';

    if (state.showQTH) {
      const qthLabel = state.txCallsign ? `QTH ${state.txCallsign}` : `QTH ${state.txGrid}`;
      const qthPopup = `<div style="min-width:175px;font-size:12px;">
        <strong>📍 ${qthLabel}</strong> (<code>${state.txGrid}</code>)
        <button type="button" style="${btnStyle}" onclick="window.hfPulseClearQTH()">${msg.ctxClearQTH}</button>
        ${state.showDX ? `<button type="button" style="${btnStyle}" onclick="window.hfPulseClearQTHDX()">${msg.ctxClearBoth}</button>` : ''}
      </div>`;
      qthMarker = L.marker(txLL, {
        draggable: true,
        icon: makePinIcon(qthLabel, 'qth-pin')
      })
        .bindTooltip(buildQTHTooltipHTML(txLL[0], txLL[1]), { direction: 'top', offset: [0, -10] })
        .bindPopup(qthPopup)
        .addTo(qthDxLayer);

      qthMarker.on('contextmenu', (ev) => {
        if (ev.originalEvent) {
          ev.originalEvent.preventDefault();
          ev.originalEvent.stopPropagation();
        }
        qthMarker.openPopup();
      });

      qthMarker.on('dragend', () => {
        const pos = qthMarker.getLatLng();
        state.txGrid = latLonToGrid4(pos.lat, pos.lng);
        qthMarker.setIcon(makePinIcon(state.txCallsign ? `QTH ${state.txCallsign}` : `QTH ${state.txGrid}`, 'qth-pin'));
        updateQTHTooltip();
        triggerVOACAPRefresh();
        refreshConcentricZones();
      });
    }

    if (state.showDX) {
      const dxLabel = state.rxCallsign ? `DX ${state.rxCallsign}` : `DX ${state.rxGrid}`;
      const dxPopup = `<div style="min-width:175px;font-size:12px;">
        <strong>🎯 ${dxLabel}</strong> (<code>${state.rxGrid}</code>)
        <button type="button" style="${btnStyle}" onclick="window.hfPulseClearDX()">${msg.ctxClearDX}</button>
        ${state.showQTH ? `<button type="button" style="${btnStyle}" onclick="window.hfPulseClearQTHDX()">${msg.ctxClearBoth}</button>` : ''}
      </div>`;
      dxMarker = L.marker([rxLL[0], rxLonAdj], {
        draggable: true,
        icon: makePinIcon(dxLabel, 'dx-pin')
      })
        .bindTooltip(`<strong>🎯 ${dxLabel}</strong> (${rxLL[0].toFixed(2)}, ${rxLL[1].toFixed(2)})`, { direction: 'top', offset: [0, -10] })
        .bindPopup(dxPopup)
        .addTo(qthDxLayer);

      dxMarker.on('contextmenu', (ev) => {
        if (ev.originalEvent) {
          ev.originalEvent.preventDefault();
          ev.originalEvent.stopPropagation();
        }
        dxMarker.openPopup();
      });

      dxMarker.on('dragend', () => {
        const pos = dxMarker.getLatLng();
        state.rxGrid = latLonToGrid4(pos.lat, pos.lng);
        dxMarker.setIcon(makePinIcon(state.rxCallsign ? `DX ${state.rxCallsign}` : `DX ${state.rxGrid}`, 'dx-pin'));
        dxMarker.setTooltipContent(`<strong>🎯 ${state.rxCallsign ? `DX ${state.rxCallsign}` : `DX ${state.rxGrid}`}</strong> (${pos.lat.toFixed(2)}, ${pos.lng.toFixed(2)})`);
        triggerVOACAPRefresh();
      });
    }
  }

  function openDrawerWithHTMX(url) {
    const drawer = document.getElementById('detailDrawer');
    if (drawer) drawer.classList.add('open');
    if (window.htmx) {
      window.htmx.ajax('GET', url, { target: '#drawerContent', swap: 'innerHTML' });
    }
  }

  function isChecked(id) {
    const el = document.getElementById(id);
    return el ? el.checked : true;
  }

  function renderDataLayers() {
    haloLayer.clearLayers();
    linkLayer.clearLayers();
    localLayer.clearLayers();
    nodeLayer.clearLayers();

    // Non-directional Reception Density Halos
    if (isChecked('layerHalos')) {
      for (const cell of state.density) {
        const radius = Math.min(26, 6 + Math.sqrt(cell.count) * 4);
        for (const lonShift of [0, 360]) {
          L.circleMarker([cell.lat, cell.lon + lonShift], {
            radius: radius,
            color: '#38bdf8',
            weight: 1,
            fillColor: '#38bdf8',
            fillOpacity: 0.22,
            interactive: false
          }).addTo(haloLayer);
        }
      }
    }

    // Observed Bidirectional HF Links & Non-directional Local RF Presence Rings
    const showLinks = isChecked('layerLinks');
    const showLocal = isChecked('layerLocal');
    for (const p of state.paths) {
      if (p.local_presence) {
        if (!showLocal) continue;
        const ll = gridToLatLon(p.rx_grid4 || p.tx_grid4);
        if (!ll) continue;
        for (const lonShift of [0, 360]) {
          L.circle([ll[0], ll[1] + lonShift], {
            radius: 320000,
            color: '#a78bfa',
            weight: 2,
            dashArray: '6 5',
            fillColor: '#a78bfa',
            fillOpacity: 0.14
          })
            .bindTooltip(`Local RF Presence @ ${p.rx_grid4} (${p.band}, non-directional)`)
            .addTo(localLayer);
        }
        continue;
      }

      if (!showLinks) continue;
      const color = snrColor(p.max_snr);
      const opacity = Math.max(0.35, p.freshness_alpha || 0.85);
      const weight = Math.min(4.5, 1.8 + Math.log2(1 + p.count));

      for (const seg of (p.arc_points || [])) {
        if (seg.length < 2) continue;
        const latlngs = seg.map((pt) => [pt.lat, pt.lon]);
        for (const lonShift of [0, 360]) {
          const shifted = latlngs.map(([la, lo]) => [la, lo + lonShift]);
          const line = L.polyline(shifted, {
            color: color,
            weight: weight,
            opacity: opacity
          }).addTo(linkLayer);

          line.bindTooltip(`${p.tx_grid4} ↔ ${p.rx_grid4} · ${p.band} · max ${p.max_snr} dB (${p.count} obs)`);
          line.on('click', () => {
            const qs = new URLSearchParams({
              tx_grid: p.tx_grid4,
              rx_grid: p.rx_grid4,
              band: p.band,
              window: state.window
            });
            openDrawerWithHTMX(`/ui/components/path-drawer?${qs.toString()}`);
          });
        }
      }
    }

    // SDR / WebSDR Receiver Nodes
    if (isChecked('layerNodes')) {
      for (const n of state.nodes) {
        const icon = L.divIcon({
          className: '',
          html: `<div class="sdr-pin${n.online ? '' : ' offline'}"></div>`,
          iconSize: [14, 14],
          iconAnchor: [7, 7]
        });
        for (const lonShift of [0, 360]) {
          const m = L.marker([n.lat, n.lon + lonShift], { icon: icon }).addTo(nodeLayer);
          m.bindTooltip(`${n.node_id} (${n.grid}) · ${n.online ? 'ONLINE' : 'OFFLINE'} · ${n.noise_floor_dbm} dBm`);
          m.on('click', () => {
            openDrawerWithHTMX(`/ui/components/node-drawer?node_id=${encodeURIComponent(n.node_id)}`);
          });
        }
      }
    }
  }

  async function refreshMapData() {
    const params = new URLSearchParams({
      window: state.window,
      zoom: String(map.getZoom()),
      band: state.band,
      mode: state.mode
    });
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

      const countEl = document.getElementById('pathCountBadge');
      if (countEl) {
        countEl.textContent = `${state.paths.length} links · z${map.getZoom()}`;
      }
      renderDataLayers();
    } catch (_err) {
      const banner = document.getElementById('degradedBanner');
      if (banner) banner.classList.remove('hidden');
    }
  }

  // Expose band selector for WebSDR Band Activity cards
  window.hfPulseSelectBand = function (band) {
    const sel = document.getElementById('bandSelect');
    if (sel) {
      sel.value = sel.value === band ? '' : band;
      state.band = sel.value;
    } else {
      state.band = band;
    }
    refreshMapData();
  };

  // UI Event Wiring
  const langSel = document.getElementById('langSelect');
  if (langSel) {
    langSel.addEventListener('change', (e) => {
      const nextLang = e.target.value === 'ja' ? 'ja' : 'en';
      document.cookie = `hf_pulse_lang=${nextLang}; path=/; max-age=31536000; SameSite=Lax`;
      const url = new URL(window.location.href);
      url.searchParams.set('lang', nextLang);
      window.location.href = url.toString();
    });
  }

  const baseSel = document.getElementById('basemapSelect');
  if (baseSel) {
    baseSel.addEventListener('change', (e) => {
      const val = e.target.value;
      if (customTileLayer && map.hasLayer(customTileLayer)) {
        map.removeLayer(customTileLayer);
      }
      if (val === 'custom' && customTileLayer) {
        vectorBaseLayer.clearLayers();
        customTileLayer.addTo(map);
        return;
      }
      state.theme = val === 'light' ? 'light' : 'dark';
      renderVectorBasemap();
    });
  }

  const voacapForm = document.getElementById('voacapQuickForm');
  if (voacapForm) {
    voacapForm.addEventListener('submit', () => {
      const tx = document.getElementById('txGridInput');
      const rx = document.getElementById('rxGridInput');
      if (tx && tx.value.trim().length >= 4) state.txGrid = tx.value.trim().toUpperCase().slice(0, 6);
      if (rx && rx.value.trim().length >= 4) state.rxGrid = rx.value.trim().toUpperCase().slice(0, 6);
      state.showQTH = true;
      state.showDX = true;
      state.showQTHDX = true;
      renderQTHDXPins();
      refreshConcentricZones();
    });
  }

  document.querySelectorAll('#windowBar button[data-window]').forEach((btn) => {
    btn.addEventListener('click', () => {
      document.querySelectorAll('#windowBar button[data-window]').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      state.window = btn.dataset.window;
      const hiddenWin = document.getElementById('searchWindowInput');
      if (hiddenWin) hiddenWin.value = state.window;
      refreshMapData();
      if (window.htmx) {
        window.htmx.ajax('GET', `/ui/components/band-strip?window=${encodeURIComponent(state.window)}`, {
          target: '#dockWebsdrBody',
          swap: 'innerHTML'
        });
      }
    });
  });

  const bandSel = document.getElementById('bandSelect');
  if (bandSel) bandSel.addEventListener('change', (e) => { state.band = e.target.value; updateQTHTooltip(); refreshMapData(); refreshConcentricZones(); });

  const modeSel = document.getElementById('modeSelect');
  if (modeSel) modeSel.addEventListener('change', (e) => { state.mode = e.target.value; updateQTHTooltip(); refreshMapData(); });

  const pwrEl = document.getElementById('powerInput');
  if (pwrEl) pwrEl.addEventListener('change', () => { updateQTHTooltip(); refreshConcentricZones(); });
  const antEl = document.getElementById('antennaInput');
  if (antEl) antEl.addEventListener('change', () => { updateQTHTooltip(); });

  ['layerLinks', 'layerHalos', 'layerNodes', 'layerLocal'].forEach((id) => {
    const el = document.getElementById(id);
    if (el) el.addEventListener('change', renderDataLayers);
  });
  const zoneToggle = document.getElementById('layerZones');
  if (zoneToggle) zoneToggle.addEventListener('change', refreshConcentricZones);
  const beaconToggle = document.getElementById('layerBeacons');
  if (beaconToggle) beaconToggle.addEventListener('change', loadReferenceStations);
  const mobileToggle = document.getElementById('layerMobiles');
  if (mobileToggle) mobileToggle.addEventListener('change', loadMobileStations);
  const termToggle = document.getElementById('layerTerminator');
  if (termToggle) termToggle.addEventListener('change', renderTerminator);
  const gridToggle = document.getElementById('layerGrid');
  if (gridToggle) gridToggle.addEventListener('change', renderMaidenheadGrid);

  // Workbench Dock Tabs & Collapse
  document.querySelectorAll('.dock-tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      document.querySelectorAll('.dock-tab').forEach((t) => t.classList.remove('active'));
      document.querySelectorAll('.dock-panel').forEach((p) => p.classList.remove('active'));
      tab.classList.add('active');
      const tabMap = { voacap: 'dockVoacap', mobile: 'dockMobile', reach: 'dockReach', inbound: 'dockInbound', websdr: 'dockWebsdr', solar: 'dockSolar' };
      const targetId = tabMap[tab.dataset.tab] || 'dockVoacap';
      const panel = document.getElementById(targetId);
      if (panel) panel.classList.add('active');
      const dock = document.getElementById('workbenchDock');
      if (dock) dock.classList.remove('collapsed');
      if (tab.dataset.tab === 'mobile') {
        qthDxLayer.clearLayers();
        zoneLayer.clearLayers();
        renderMobileCoverageFromMeta();
      } else if (tab.dataset.tab === 'reach') {
        qthDxLayer.clearLayers();
        zoneLayer.clearLayers();
        populateReachAnchorSelect();
        window.hfPulseOnReachAnchorChange();
      } else if (tab.dataset.tab === 'inbound') {
        qthDxLayer.clearLayers();
        zoneLayer.clearLayers();
        populateReachAnchorSelect();
        window.hfPulseRefreshInboundTab();
      } else {
        mobileCoverageLayer.clearLayers();
        if (tab.dataset.tab === 'voacap') {
          renderQTHDXPins();
          refreshConcentricZones();
        } else {
          qthDxLayer.clearLayers();
          zoneLayer.clearLayers();
        }
      }
      setTimeout(() => map.invalidateSize(), 50);
    });
  });

  const toggleDockBtn = document.getElementById('toggleDockBtn');
  if (toggleDockBtn) {
    toggleDockBtn.addEventListener('click', () => {
      const dock = document.getElementById('workbenchDock');
      if (!dock) return;
      dock.classList.toggle('collapsed');
      toggleDockBtn.textContent = dock.classList.contains('collapsed') ? msg.expand : msg.minimize;
      setTimeout(() => map.invalidateSize(), 50);
    });
  }

  document.body.addEventListener('htmx:afterSwap', (ev) => {
    if (ev.detail && ev.detail.target && ev.detail.target.id === 'drawerContent') {
      const drawer = document.getElementById('detailDrawer');
      if (drawer) drawer.classList.add('open');
    }
    if (ev.detail && ev.detail.target && ev.detail.target.id === 'dockVoacapBody') {
      populateVoacapStationSelects();
      updateQTHTooltip();
    }
    if (ev.detail && ev.detail.target && ev.detail.target.id === 'dockMobileBody') {
      syncSimulatorMetaToStateMobiles();
      renderMobileStationList();
      populateSimStationSelects();
      populateReachAnchorSelect();
      syncAutoMoveControls();
      renderMobileMarkersFromState();
      renderMobileCoverageFromMeta();
      refreshReachAndInboundTabs(true);
      if (state.pendingFocusFreq) {
        state.pendingFocusFreq = false;
        const freqEl = document.getElementById('mobFreqInput');
        if (freqEl) {
          freqEl.focus();
          freqEl.select();
        }
      }
    }
  });

  window.hfPulsePlaceMobileAt = function (lat, lon) {
    map.closePopup();
    const latStr = Number(lat).toFixed(4);
    const lonStr = Number(lon).toFixed(4);
    const mobileTab = document.querySelector('.dock-tab[data-tab="mobile"]');
    if (mobileTab && !mobileTab.classList.contains('active')) {
      mobileTab.click();
    }
    const latEl = document.getElementById('mobLatInput');
    const lonEl = document.getElementById('mobLonInput');
    const form = document.getElementById('mobileSimForm');
    if (latEl && lonEl && form) {
      latEl.value = latStr;
      lonEl.value = lonStr;
      form.requestSubmit();
    } else if (window.htmx) {
      window.htmx.ajax('GET', `/ui/components/mobile-sim?lat=${latStr}&lon=${lonStr}`, {
        target: '#dockMobileBody',
        swap: 'innerHTML'
      });
    }
  };

  window.hfPulseAddMobileAt = async function (lat, lon, speedKmh) {
    map.closePopup();
    const spd = Number(speedKmh) || 0;
    const isFixed = spd <= 0;
    const grid = latLonToGrid4(lat, lon);
    const idx = (state.mobiles ? state.mobiles.length : 0) + 1;
    const callsign = isFixed ? `FIX-${grid}-${idx}` : `MOB-${grid}-${idx}`;
    const form = document.getElementById('mobileSimForm');
    const fd = form ? new FormData(form) : null;
    const payload = {
      callsign: callsign,
      name: isFixed ? `Fixed @ ${grid}` : `Mobile @ ${grid}`,
      vehicle_type: isFixed ? 'fixed' : 'vehicle',
      lat: Number(lat),
      lon: Number(lon),
      freq_khz: fd ? (Number(fd.get('freq_khz')) || 7074) : 7074,
      power_w: fd ? (Number(fd.get('power_w')) || 50) : 50,
      antenna: fd ? (String(fd.get('antenna') || (isFixed ? 'dipole' : 'whip'))) : (isFixed ? 'dipole' : 'whip'),
      antenna_height_m: fd ? (Number(fd.get('antenna_height_m')) || (isFixed ? 10.0 : 2.5)) : (isFixed ? 10.0 : 2.5),
      attenuation_db: fd ? (Number(fd.get('attenuation_db')) || (isFixed ? 1.0 : 3.0)) : (isFixed ? 1.0 : 3.0),
      heading_deg: isFixed ? 0 : (fd ? (Number(fd.get('heading_deg')) || 90) : 90),
      speed_kmh: spd,
      mode: fd ? (String(fd.get('mode') || 'HFIP12')) : 'HFIP12'
    };
    try {
      const res = await fetch('/v1/mobiles', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      if (res.ok) {
        const created = await res.json();
        await loadMobileStations();
        const qs = new URLSearchParams({
          callsign: created.callsign,
          lat: String(created.lat),
          lon: String(created.lon),
          freq_khz: String(created.freq_khz),
          power_w: String(created.power_w),
          antenna: created.antenna,
          antenna_height_m: String(created.antenna_height_m),
          attenuation_db: String(created.attenuation_db),
          heading_deg: String(created.heading_deg || 0),
          speed_kmh: String(created.speed_kmh || 0),
          mode: created.mode
        }).toString();
        window.hfPulseOpenMobileSim(qs);
      }
    } catch (_err) {
      // Ignore transient errors
    }
  };

  // Right-click anywhere on the map to open an action context menu (place station, add fixed/mobile, set 24h DX).
  map.on('contextmenu', (ev) => {
    if (ev.originalEvent) ev.originalEvent.preventDefault();
    const normLon = ((ev.latlng.lng + 180) % 360 + 360) % 360 - 180;
    const lat = Number(ev.latlng.lat.toFixed(4));
    const lon = Number(normLon.toFixed(4));
    const grid = latLonToGrid4(lat, lon);

    const btnStyle = 'display:block;width:100%;text-align:left;background:#0f2038;color:#e6f1ff;border:1px solid rgba(82,160,235,0.3);border-radius:5px;padding:5px 8px;margin-top:4px;font-size:12px;cursor:pointer;';
    const clearBtn = (state.showQTH || state.showDX)
      ? `<button type="button" style="${btnStyle}border-color:rgba(244,63,94,0.45);color:#fda4af;" onclick="window.hfPulseClearQTHDX()">${msg.ctxClearBoth}</button>`
      : '';
    const menuHTML = `
      <div style="min-width:220px;font-size:12px;">
        <div style="font-weight:700;margin-bottom:4px;color:#38bdf8;">📍 ${grid} (${lat.toFixed(2)}, ${lon.toFixed(2)})</div>
        <button type="button" style="${btnStyle}" onclick="window.hfPulsePlaceMobileAt(${lat}, ${lon})">${msg.ctxPlaceMobile}</button>
        <button type="button" style="${btnStyle}" onclick="window.hfPulseAddMobileAt(${lat}, ${lon}, 0)">${msg.ctxAddFixed}</button>
        <button type="button" style="${btnStyle}" onclick="window.hfPulseAddMobileAt(${lat}, ${lon}, 60)">${msg.ctxAddMobile}</button>
        <button type="button" style="${btnStyle}" onclick="window.hfPulseSetDX('${grid}')">${msg.ctxSetDX}</button>
        ${clearBtn}
      </div>`;

    L.popup({ closeButton: true, minWidth: 215 })
      .setLatLng(ev.latlng)
      .setContent(menuHTML)
      .openOn(map);
  });

  map.on('zoomend', refreshMapData);

  // Snap cursor to nearest managed/active/SDR station within maxDistPx on screen
  function findNearestStationAtPixel(latlng, maxDistPx) {
    const cursorPt = map.latLngToContainerPoint(latlng);
    const pool = [];
    const seen = new Set();
    const pushStation = (callsign, grid, lat, lon) => {
      const c = String(callsign || '').trim();
      if (!c || Number.isNaN(lat) || Number.isNaN(lon)) return;
      const key = c.toUpperCase();
      if (seen.has(key)) return;
      seen.add(key);
      pool.push({ callsign: c, grid: grid || latLonToGrid4(lat, lon), lat, lon });
    };

    const meta = document.getElementById('mobileCoverageMeta');
    if (meta && meta.dataset.callsign) {
      pushStation(meta.dataset.callsign, meta.dataset.grid, Number(meta.dataset.lat), Number(meta.dataset.lon));
    }
    if (meta && meta.dataset.hasRx === '1' && meta.dataset.rxCallsign) {
      pushStation(meta.dataset.rxCallsign, '', Number(meta.dataset.rxLat), Number(meta.dataset.rxLon));
    }
    for (const m of (state.mobiles || [])) {
      pushStation(m.callsign, m.grid, Number(m.lat), Number(m.lon));
    }
    for (const n of (state.nodes || [])) {
      pushStation(n.node_id, n.grid, Number(n.lat), Number(n.lon));
    }

    let best = null;
    let bestPx = maxDistPx;
    for (const st of pool) {
      for (const lonShift of [0, 360]) {
        const pt = map.latLngToContainerPoint([st.lat, st.lon + lonShift]);
        const dPx = Math.hypot(pt.x - cursorPt.x, pt.y - cursorPt.y);
        if (dPx <= bestPx) {
          bestPx = dPx;
          best = st;
        }
      }
    }
    return best;
  }

  // Evaluate reception quality at cursor position for a single coverage footprint
  function formatCoverageHudLine(cov, lat, normLon, targetHTML) {
    const { dist, az } = haversineKmAndBearing(cov.lat, cov.lon, lat, normLon);
    const maxR = Math.max(cov.twoHopKM || 0, cov.oneHopKM || 0, cov.groundKM || 0);
    if (maxR <= 0 || dist > maxR * 1.05) {
      return null;
    }

    let zoneName = msg.zoneOut;
    let tier = 'closed';
    let snr = -30.0;
    let cn = -28.0;
    let field = -10.0;
    let kbps = 0.0;

    if (dist <= cov.groundKM) {
      zoneName = msg.zoneGround;
      const frac = dist / Math.max(1, cov.groundKM);
      snr = Math.max(cov.snr1, 18.0 - frac * 16.0);
      cn = snr + 3.0;
      field = cov.field1 + (1.0 - frac) * 18.0;
      kbps = cov.kbps1 > 0 ? cov.kbps1 * (1.2 - 0.2 * frac) : 0;
      tier = classifySNRToTier(snr);
    } else if (!cov.nvis && dist <= cov.skipKM) {
      zoneName = msg.zoneSkip;
      tier = 'closed';
      snr = -28.0;
      cn = -25.0;
      field = cov.field1 - 24.0;
      kbps = 0;
    } else if (cov.oneHopKM > 0 && dist <= cov.oneHopKM) {
      zoneName = msg.zone1Hop;
      const inner = cov.nvis ? cov.groundKM : cov.skipKM;
      const span = Math.max(100, cov.oneHopKM - inner);
      const frac = Math.max(0, Math.min(1, (dist - inner) / span));
      const taper = 2.0 - Math.abs(frac - 0.45) * 6.0;
      snr = cov.snr1 + taper;
      cn = cov.cn1 + taper;
      field = cov.field1 + taper;
      kbps = cov.kbps1 > 0 ? Math.max(0, cov.kbps1 * (1.0 + taper * 0.04)) : 0;
      tier = classifySNRToTier(snr);
    } else if (cov.twoHopKM > 0 && dist <= cov.twoHopKM) {
      zoneName = msg.zone2Hop;
      const span = Math.max(100, cov.twoHopKM - cov.oneHopKM);
      const frac = Math.max(0, Math.min(1, (dist - cov.oneHopKM) / span));
      const drop = 7.0 + frac * 6.0;
      snr = cov.snr1 - drop;
      cn = cov.cn1 - drop;
      field = cov.field1 - drop;
      kbps = cov.kbps1 > 0 && snr >= -12 ? Math.max(0, cov.kbps1 * Math.max(0.2, 0.55 - frac * 0.35)) : 0;
      tier = classifySNRToTier(snr);
    }

    const rxDBm = field - 77.2 - 20 * Math.log10(Math.max(1.0, cov.freqMHz || 14.0));
    const smeter = formatSMeterJS(rxDBm);
    const col = TIER_COLORS[tier] || TIER_COLORS.closed;
    const tText = tierLabel(tier);
    const roleAccent = cov.role === 'rx' ? 'color:#d8b4fe;' : (cov.role === 'pinned' ? 'color:#38bdf8;' : '');

    return `<div><span style="display:inline-block;background:${col};color:${tier === 'weak' || tier === 'closed' ? '#f8fafc' : '#022c14'};padding:1px 7px;border-radius:4px;font-weight:700;margin-right:8px;">${tText}</span>`
      + `<strong style="${roleAccent}">${cov.label}</strong> (${cov.band}) → ${targetHTML} · <strong>${Math.round(dist)} km</strong> (Az ${Math.round(az)}°) · ${zoneName}`
      + ` · S/N <strong>${snr.toFixed(1)} dB</strong> · C/N <strong>${cn.toFixed(1)} dB</strong> · E <strong>${field.toFixed(1)} dBµV/m</strong> · <strong>${smeter}</strong>`
      + (kbps > 0 ? ` · HF-IP <strong>~${kbps.toFixed(1)} kbps</strong>` : '') + '</div>';
  }

  // Real-time bidirectional reception quality readout at cursor position (snaps to nearby stations)
  map.on('mousemove', (ev) => {
    const hud = document.getElementById('cursorQualityHud');
    const candidates = [];
    if (state.activeCoverage) candidates.push(state.activeCoverage);
    if (state.activeRxCoverage) candidates.push(state.activeRxCoverage);
    for (const pc of (state.pinnedCoverages || [])) candidates.push(pc);
    if (!hud || candidates.length === 0) {
      hideCursorQualityHud();
      return;
    }

    const snapped = findNearestStationAtPixel(ev.latlng, 24);
    const evalLat = snapped ? snapped.lat : ev.latlng.lat;
    const evalLon = snapped ? snapped.lon : (((ev.latlng.lng + 180) % 360 + 360) % 360 - 180);
    const gridAtCursor = snapped ? snapped.grid : latLonToGrid4(evalLat, evalLon);
    const targetHTML = snapped
      ? `<strong style="color:#fde047;">🎯 ${snapped.callsign}</strong> (<code>${gridAtCursor}</code>)`
      : `<code>${gridAtCursor}</code> (${evalLat.toFixed(2)}°, ${evalLon.toFixed(2)}°)`;

    const snappedCallUp = snapped ? snapped.callsign.toUpperCase() : '';
    const lines = [];
    for (const cov of candidates) {
      // Skip self-to-self (0 km) line when hovering directly over a station if other coverages exist
      if (snappedCallUp && cov.callsign && cov.callsign === snappedCallUp && candidates.length > 1) {
        continue;
      }
      const line = formatCoverageHudLine(cov, evalLat, evalLon, targetHTML);
      if (line) lines.push(line);
    }
    if (lines.length === 0 && snapped) {
      // Fallback: if all other coverages were out of range, show the snapped station's own info
      for (const cov of candidates) {
        const line = formatCoverageHudLine(cov, evalLat, evalLon, targetHTML);
        if (line) lines.push(line);
      }
    }
    if (lines.length === 0) {
      hideCursorQualityHud();
      return;
    }
    hud.innerHTML = lines.join('');
    hud.style.display = 'block';
  });

  map.on('mouseout', hideCursorQualityHud);

  if (!isSnapshot && window.EventSource) {
    const es = new EventSource('/v1/events');
    es.addEventListener('update', () => refreshMapData());
  }

  loadWorldBasemap();
  renderTerminator();
  renderMaidenheadGrid();
  loadReferenceStations();
  loadMobileStations();
  refreshMapData();
  if (!isSnapshot) {
    setInterval(refreshMapData, 30000);
    setInterval(renderTerminator, 300000);
  }
})();
