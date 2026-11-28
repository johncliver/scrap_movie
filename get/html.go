package main

const indexHTML = `<!DOCTYPE html>
<html lang="es">
<head>
<meta charset="UTF-8">
<title>Auto-Scraper · embed69</title>
<style>
  *{box-sizing:border-box;margin:0;padding:0}
  body{font-family:system-ui,-apple-system,"Segoe UI",Roboto,sans-serif;background:#0f0f10;color:#e5e5e5;height:100vh;display:flex;overflow:hidden}
  #sidebar{width:340px;flex-shrink:0;background:#161618;border-right:1px solid #26262a;overflow-y:auto;display:flex;flex-direction:column}
  #sidebar h1{padding:14px 16px;font-size:15px;font-weight:600;border-bottom:1px solid #26262a;color:#fff}
  #worker-status{padding:10px 16px;background:#1a1a1d;border-bottom:1px solid #26262a;font-size:12px;color:#8a8a92;display:flex;align-items:center;gap:8px}
  #worker-status .dot{width:8px;height:8px;border-radius:50%;background:#4ade80;flex-shrink:0}
  #worker-status.busy .dot{background:#fbbf24;animation:pulse 1s infinite}
  @keyframes pulse{0%,100%{opacity:1}50%{opacity:0.3}}
  .section{padding:8px 0}
  .section h2{font-size:11px;text-transform:uppercase;letter-spacing:1px;color:#8a8a92;padding:8px 16px 4px;font-weight:600}
  .series h3{font-size:12px;font-weight:600;color:#b0b0b8;padding:8px 16px 4px}
  .item{padding:8px 16px 8px 24px;font-size:13px;cursor:pointer;color:#c0c0c8;border-left:2px solid transparent;display:flex;justify-content:space-between;gap:8px;align-items:center}
  .item:hover{background:#1e1e22;color:#fff}
  .item.selected{background:#1e1e22;color:#fff;border-left-color:#38bdf8}
  .item .meta{font-size:10px;color:#666;flex-shrink:0;text-align:right}
  .item.done .meta{color:#4ade80}
  .item.expiring .meta{color:#fbbf24}
  #main{flex:1;display:flex;flex-direction:column;min-width:0}
  #player-wrap{flex:1;background:#000;position:relative}
  #player{width:100%;height:100%;border:none;display:block}
  #player-placeholder{position:absolute;inset:0;display:flex;align-items:center;justify-content:center;color:#555;font-size:14px}
  #info{background:#161618;border-top:1px solid #26262a;padding:10px 16px;font-size:13px;color:#a0a0a8;min-height:44px}
  #results{background:#161618;border-top:1px solid #26262a;padding:12px 16px;max-height:200px;overflow-y:auto;font-family:monospace;font-size:12px;display:none}
  #results.show{display:block}
  #results .url{color:#38bdf8;word-break:break-all;padding:4px 0;display:block}
  #results .url:hover{color:#7dd3fc}
  #results .expiry{color:#fbbf24;font-size:11px;margin-top:2px;display:block}
</style>
</head>
<body>
  <aside id="sidebar">
    <h1>🔄 Auto-Scraper</h1>
    <div id="worker-status"><span class="dot"></span><span id="worker-text">Iniciando…</span></div>
    <div id="items"><div style="padding:16px;color:#666;font-size:13px">Cargando…</div></div>
  </aside>
  <main id="main">
    <div id="player-wrap">
      <iframe id="player" allow="autoplay; fullscreen; picture-in-picture; encrypted-media" referrerpolicy="origin"></iframe>
      <div id="player-placeholder">← Selecciona un embed</div>
    </div>
    <div id="info">Sin selección</div>
    <div id="results"></div>
  </main>
<script>
let current = null;
let lastItems = [];

function fmtUnix(ts) {
  if (!ts) return '';
  const d = new Date(ts * 1000);
  return d.toLocaleTimeString('es-ES', {hour:'2-digit', minute:'2-digit'});
}

function relTime(ts) {
  if (!ts) return '';
  const diff = ts * 1000 - Date.now();
  const mins = Math.round(diff / 60000);
  if (mins < 0) return 'expirado';
  if (mins < 60) return 'en ' + mins + 'm';
  const h = Math.floor(mins / 60);
  return 'en ' + h + 'h ' + (mins % 60) + 'm';
}

async function refreshStatus() {
  try {
    const r = await fetch('/api/status');
    if (!r.ok) return;
    const s = await r.json();
    const el = document.getElementById('worker-status');
    const txt = document.getElementById('worker-text');
    if (s.current_job) {
      el.classList.add('busy');
      txt.textContent = 'Procesando ' + s.current_job + (s.queue_size ? ' (+' + s.queue_size + ' en cola)' : '');
    } else if (s.queue_size > 0) {
      el.classList.add('busy');
      txt.textContent = s.queue_size + ' en cola';
    } else {
      el.classList.remove('busy');
      txt.textContent = 'Idle · vigilando expiraciones';
    }
  } catch(e) {}
}

async function loadItems() {
  try {
    const r = await fetch('/api/items');
    if (!r.ok) throw new Error(r.status);
    const data = await r.json();
    lastItems = data.items;
    renderSidebar(data.items);
  } catch(e) {
    document.getElementById('items').innerHTML = '<div style="padding:16px;color:#f87171">Error: ' + e.message + '</div>';
  }
}

function renderSidebar(items) {
  const root = document.getElementById('items');
  root.innerHTML = '';
  const movies = items.filter(i => i.type === 'movie');
  const episodes = items.filter(i => i.type === 'episode');

  if (movies.length) {
    const s = document.createElement('div');
    s.className = 'section';
    s.innerHTML = '<h2>🎬 Películas</h2>';
    movies.forEach(m => s.appendChild(buildItem(m)));
    root.appendChild(s);
  }

  if (episodes.length) {
    const s = document.createElement('div');
    s.className = 'section';
    s.innerHTML = '<h2>📺 Series</h2>';
    const bySeries = {};
    episodes.forEach(e => {
      const k = e.series_title || e.title;
      (bySeries[k] = bySeries[k] || []).push(e);
    });
    for (const [title, eps] of Object.entries(bySeries)) {
      const wrap = document.createElement('div');
      wrap.className = 'series';
      wrap.innerHTML = '<h3>' + esc(title) + '</h3>';
      eps.forEach(ep => wrap.appendChild(buildItem(ep)));
      s.appendChild(wrap);
    }
    root.appendChild(s);
  }
}

function buildItem(item) {
  const el = document.createElement('div');
  el.className = 'item';
  if (current && current.id === item.id) el.classList.add('selected');
  if (item.m3u8 && item.m3u8.length) el.classList.add('done');

  const now = Math.floor(Date.now() / 1000);
  const expSoon = item.expires_at && item.expires_at - now < 15 * 60;
  if (expSoon) el.classList.add('expiring');

  const label = item.type === 'movie' ? item.title : item.subtitle;
  let meta = '';
  if (!item.m3u8 || !item.m3u8.length) {
    meta = 'pendiente';
  } else if (item.expires_at) {
    meta = relTime(item.expires_at);
  } else {
    meta = item.m3u8.length + ' url';
  }
  el.innerHTML = '<span>' + esc(label) + '</span><span class="meta">' + esc(meta) + '</span>';
  el.onclick = () => selectItem(item);
  return el;
}

function selectItem(item) {
  current = item;
  document.querySelectorAll('.item').forEach(x => x.classList.toggle('selected', x.dataset.id === item.id));
  const iframe = document.getElementById('player');
  iframe.src = item.embed_url;
  document.getElementById('player-placeholder').style.display = 'none';

  const info = document.getElementById('info');
  let txt = (item.type === 'movie' ? item.title : item.title + ' — ' + item.subtitle);
  if (item.m3u8 && item.m3u8.length) {
    txt += ' · ' + item.m3u8.length + ' URL(s)';
    if (item.expires_at) txt += ' · expira ' + fmtUnix(item.expires_at) + ' (' + relTime(item.expires_at) + ')';
    if (item.next_refresh) txt += ' · refresco auto ' + fmtUnix(item.next_refresh);
  } else {
    txt += ' · sin scrapear (el worker lo tomará en <1min)';
  }
  info.textContent = txt;

  renderResults(item);
}

function renderResults(item) {
  const box = document.getElementById('results');
  if (!item.m3u8 || !item.m3u8.length) {
    box.classList.remove('show'); box.innerHTML = ''; return;
  }
  box.classList.add('show');
  let html = '';
  for (const u of item.m3u8) {
    html += '<a class="url" href="' + esc(u) + '" target="_blank" rel="noopener">' + esc(u) + '</a>';
    if (item.expires_at) html += '<span class="expiry">↳ expira ' + fmtUnix(item.expires_at) + ' (' + relTime(item.expires_at) + ')</span>';
  }
  box.innerHTML = html;
}

function esc(s) {
  return String(s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

loadItems();
refreshStatus();
setInterval(loadItems, 15000);
setInterval(refreshStatus, 3000);
</script>
</body>
</html>`

const playerHTML = `<!DOCTYPE html>
<html lang="es">
<head><meta charset="UTF-8"><title>player</title>
<style>html,body{margin:0;padding:0;height:100%%;background:#000;overflow:hidden}iframe{border:none;width:100%%;height:100%%;display:block}</style>
</head>
<body>
  <iframe src="%s" allow="autoplay; fullscreen; picture-in-picture; encrypted-media" referrerpolicy="origin"></iframe>
</body>
</html>`
