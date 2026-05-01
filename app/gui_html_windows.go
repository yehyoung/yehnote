//go:build windows

package main

const controlPanelHTML = `<!doctype html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8">
<title>Yehnote 控制台</title>
<style>
  :root {
    --primary: #2563eb;
    --primary-hover: #1d4ed8;
    --primary-soft: #dbeafe;
    --primary-bg: #eff6ff;
    --bg: #f8fafc;
    --text: #1e293b;
    --muted: #64748b;
    --border: #e2e8f0;
    --green: #16a34a;
    --green-bg: #dcfce7;
    --red: #dc2626;
    --red-bg: #fee2e2;
    --warn: #d97706;
    --warn-bg: #fef3c7;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    padding: 18px;
    font-family: "Segoe UI Variable", "Segoe UI", "Microsoft JhengHei", sans-serif;
    background: var(--bg);
    color: var(--text);
    user-select: none;
    font-size: 14px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 16px;
  }
  .brand svg { width: 32px; height: 32px; }
  .brand h1 { font-size: 1.3em; margin: 0; font-weight: 700; color: var(--primary); }
  .status {
    background: white;
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 16px;
    margin-bottom: 14px;
    box-shadow: 0 1px 2px rgba(0,0,0,0.04);
  }
  .status-row {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 1.05em;
    font-weight: 600;
  }
  .dot { width: 12px; height: 12px; border-radius: 50%; flex-shrink: 0; }
  .dot.run { background: var(--green); box-shadow: 0 0 0 4px var(--green-bg); }
  .dot.stop { background: var(--red); box-shadow: 0 0 0 4px var(--red-bg); }
  .dot.wait { background: var(--warn); box-shadow: 0 0 0 4px var(--warn-bg); }
  .urls { font-size: 0.85em; color: var(--muted); margin-top: 10px; line-height: 1.7; }
  .urls a { color: var(--primary); text-decoration: none; }
  .urls a:hover { text-decoration: underline; }
  .counts {
    display: flex;
    gap: 12px;
    margin-top: 12px;
    font-size: 0.85em;
    color: var(--muted);
  }
  .counts span strong { color: var(--text); margin-right: 2px; font-weight: 600; }
  .row { display: flex; gap: 8px; margin-bottom: 8px; }
  button {
    flex: 1;
    border: 1px solid var(--border);
    background: white;
    color: var(--text);
    padding: 10px 12px;
    border-radius: 8px;
    font: inherit;
    font-size: 0.95em;
    cursor: pointer;
    transition: all 0.1s;
  }
  button:hover { background: var(--primary-bg); border-color: var(--primary-soft); color: var(--primary); }
  button.primary { background: var(--primary); border-color: var(--primary); color: white; font-weight: 500; }
  button.primary:hover { background: var(--primary-hover); border-color: var(--primary-hover); color: white; }
  button.danger { color: var(--red); border-color: #fecaca; }
  button.danger:hover { background: var(--red-bg); }
  button:disabled { opacity: 0.5; cursor: not-allowed; }
  button.large { padding: 14px; font-size: 1.05em; }
  .section-label {
    font-size: 0.78em;
    text-transform: uppercase;
    letter-spacing: 0.06em;
    color: var(--muted);
    font-weight: 600;
    margin: 14px 0 6px;
  }
  .toast {
    position: fixed;
    top: 16px;
    right: 16px;
    padding: 10px 14px;
    background: white;
    border: 1px solid var(--border);
    border-radius: 8px;
    box-shadow: 0 4px 16px rgba(0,0,0,0.1);
    font-size: 0.9em;
    opacity: 0;
    transform: translateX(20px);
    transition: all 0.2s;
  }
  .toast.show { opacity: 1; transform: translateX(0); }
  .toast.success { background: var(--green-bg); border-color: var(--green); color: #166534; }
  .toast.error { background: var(--red-bg); border-color: var(--red); color: #991b1b; }

  /* Settings modal */
  .overlay {
    position: fixed; inset: 0;
    background: rgba(15, 23, 42, 0.45);
    backdrop-filter: blur(3px);
    display: flex; align-items: center; justify-content: center;
    z-index: 1000;
    padding: 12px;
    animation: fadeIn 0.15s ease-out;
  }
  @keyframes fadeIn { from { opacity: 0; } to { opacity: 1; } }
  .overlay[hidden] { display: none; }
  .modal-card {
    background: white;
    border-radius: 10px;
    width: 100%;
    max-width: 460px;
    max-height: 92vh;
    display: flex; flex-direction: column;
    box-shadow: 0 12px 40px rgba(0,0,0,0.25);
  }
  .modal-head {
    padding: 14px 18px;
    border-bottom: 1px solid var(--border);
    display: flex; align-items: center;
  }
  .modal-head h2 { margin: 0; font-size: 1.05em; font-weight: 600; flex: 1; }
  .close-btn {
    border: 1px solid var(--border);
    background: white;
    width: 32px; height: 32px;
    flex: 0;
    border-radius: 6px;
    font-size: 1.2em;
    cursor: pointer;
    color: var(--muted);
    padding: 0;
  }
  .close-btn:hover { background: var(--bg); color: var(--text); }
  .modal-body { padding: 16px 20px; overflow-y: auto; }
  .modal-foot {
    padding: 12px 20px;
    border-top: 1px solid var(--border);
    display: flex; gap: 8px; justify-content: flex-end;
  }
  .modal-foot button { flex: 0 0 auto; min-width: 96px; }
  .muted-note {
    margin: 0 0 14px;
    padding: 8px 12px;
    background: var(--warn-bg);
    color: #78350f;
    border-radius: 6px;
    font-size: 0.85em;
    border: 1px solid #fde68a;
  }
  .field-group { margin-bottom: 14px; }
  .field-group label {
    display: block;
    font-size: 0.86em;
    font-weight: 600;
    color: var(--text);
    margin-bottom: 4px;
  }
  .field-group input,
  .field-group select {
    width: 100%;
    padding: 7px 10px;
    border: 1px solid var(--border);
    border-radius: 6px;
    font: inherit;
    font-size: 0.92em;
    color: var(--text);
    background: white;
    box-sizing: border-box;
  }
  .field-group input:focus,
  .field-group select:focus {
    outline: none;
    border-color: var(--primary);
    box-shadow: 0 0 0 3px var(--primary-soft);
  }
  .field-group small {
    display: block;
    margin-top: 4px;
    font-size: 0.78em;
    color: var(--muted);
    line-height: 1.4;
  }
  .field-group code {
    background: #f1f5f9;
    padding: 1px 5px;
    border-radius: 3px;
    font-size: 0.92em;
  }
</style>
</head>
<body>
<div class="brand">
  <svg viewBox="0 0 100 100">
    <rect width="100" height="100" rx="22" fill="#2563eb"/>
    <path d="M30 28 L50 56 L70 28 M50 56 L50 76" stroke="white" stroke-width="9" stroke-linecap="round" stroke-linejoin="round" fill="none"/>
  </svg>
  <h1>Yehnote 控制台</h1>
</div>

<div id="status" class="status">
  <div class="status-row">
    <span class="dot wait"></span>
    <span id="status-text">檢測中…</span>
  </div>
  <div id="urls" class="urls"></div>
  <div id="counts" class="counts"></div>
</div>

<div id="actions-running" hidden>
  <div class="row">
    <button class="primary large" onclick="run('ctlOpenNotes')">📒 開啟筆記</button>
  </div>
  <div class="row">
    <button onclick="run('ctlOpenAdmin')">🛠 管理頁</button>
    <button onclick="run('ctlOpenLogs')">📋 logs 資料夾</button>
  </div>
  <div class="row">
    <button onclick="onRestart()">🔁 重新啟動</button>
    <button class="danger" onclick="onStop()">⏹ 停止服務</button>
  </div>
</div>

<div id="actions-stopped" hidden>
  <div class="row">
    <button class="primary large" onclick="onStart()">▶ 啟動 Yehnote</button>
  </div>
</div>

<div class="section-label">進階</div>
<div class="row">
  <button onclick="showSettings()">⚙ 設定</button>
  <button onclick="onBackup()">💾 備份 data</button>
</div>
<div class="row">
  <button class="danger" onclick="onReset()">🗑 重設(清除全部)</button>
  <button class="danger" onclick="run('ctlQuit')">✕ 結束控制台</button>
</div>

<div id="settings-overlay" class="overlay" hidden>
  <div class="modal-card">
    <div class="modal-head">
      <h2>⚙ 設定</h2>
      <button class="close-btn" onclick="hideSettings()">×</button>
    </div>
    <div class="modal-body">
      <p class="muted-note">修改後需<strong>重新啟動服務</strong>才會生效。</p>

      <div class="field-group">
        <label>監聽介面 (host)</label>
        <input id="cfg-host" type="text" placeholder="0.0.0.0">
        <small><code>0.0.0.0</code> = 全部介面;<code>127.0.0.1</code> = 只本機(無法區網存取)</small>
      </div>

      <div class="field-group">
        <label>埠號 (port)</label>
        <input id="cfg-port" type="number" min="1" max="65535" placeholder="8080">
        <small>1024 以下需要管理員權限。常用 8080 / 8888 / 3000</small>
      </div>

      <div class="field-group">
        <label>資料目錄 (data_dir)</label>
        <input id="cfg-data-dir" type="text" placeholder="./data">
        <small>⚠ 修改不會自動搬資料,需手動移動 <code>data/</code> 後再改</small>
      </div>

      <div class="field-group">
        <label>站名 (site name)</label>
        <input id="cfg-site-name" type="text" placeholder="Yehnote">
        <small>顯示在 topnav 與分頁標題</small>
      </div>

      <div class="field-group">
        <label>對外網址 (base URL)</label>
        <input id="cfg-base-url" type="text" placeholder="http://localhost:8080">
        <small>用於 RSS feed 等絕對連結。對外部署需改成正式網域</small>
      </div>

      <div class="field-group">
        <label>註冊模式 (registration)</label>
        <select id="cfg-registration">
          <option value="approval">approval — 註冊後等管理員核准(預設)</option>
          <option value="open">open — 註冊即可登入(開放網站)</option>
          <option value="invite">invite — (尚未實作)</option>
        </select>
      </div>
    </div>
    <div class="modal-foot">
      <button onclick="hideSettings()">取消</button>
      <button class="primary" onclick="onSaveConfig()">儲存</button>
      <button class="primary" onclick="onSaveAndRestart()">儲存並重啟</button>
    </div>
  </div>
</div>

<div id="toast" class="toast"></div>

<script>
async function run(name) {
  try { return await window[name](); } catch (e) { toast(String(e), 'error'); }
}
function toast(msg, type) {
  const el = document.getElementById('toast');
  el.textContent = msg;
  el.className = 'toast ' + (type || '');
  requestAnimationFrame(() => el.classList.add('show'));
  setTimeout(() => el.classList.remove('show'), 2500);
}
function render(s) {
  const text = document.getElementById('status-text');
  const dot = document.querySelector('#status .dot');
  const urls = document.getElementById('urls');
  const counts = document.getElementById('counts');
  const running = document.getElementById('actions-running');
  const stopped = document.getElementById('actions-stopped');

  if (s.running) {
    dot.className = 'dot run';
    text.textContent = '服務執行中  ·  PID ' + s.pid + '  ·  埠 ' + s.port;
    let html = '本機:<a href="' + s.url + '" onclick="run(' + "'ctlOpenNotes'" + ');return false;">' + s.url + '</a>';
    for (const lan of s.lan || []) {
      html += '<br>區網:<a href="' + lan + '" onclick="run(' + "'ctlOpenNotes'" + ');return false;">' + lan + '</a>';
    }
    urls.innerHTML = html;
    if (s.counts) {
      counts.innerHTML =
        '<span><strong>' + (s.counts.users || 0) + '</strong> 使用者</span>' +
        '<span><strong>' + (s.counts.notes || 0) + '</strong> 筆記</span>' +
        '<span><strong>' + (s.counts.notebooks || 0) + '</strong> 筆記本</span>';
    }
    running.hidden = false;
    stopped.hidden = true;
  } else {
    dot.className = 'dot stop';
    text.textContent = '服務未執行';
    urls.innerHTML = '';
    counts.innerHTML = '';
    running.hidden = true;
    stopped.hidden = false;
  }
}
async function refresh() {
  const s = await window.ctlGetStatus();
  render(s);
}
async function onStart() {
  document.querySelector('#status .dot').className = 'dot wait';
  document.getElementById('status-text').textContent = '啟動中…';
  const s = await window.ctlStart();
  render(s);
  if (s.running) toast('已啟動', 'success');
  else toast('啟動失敗,請看 data/logs/tray-server.log', 'error');
}
async function onStop() {
  const s = await window.ctlStop();
  render(s);
  toast('已停止', 'success');
}
async function onRestart() {
  document.querySelector('#status .dot').className = 'dot wait';
  document.getElementById('status-text').textContent = '重啟中…';
  const s = await window.ctlRestart();
  render(s);
  toast('已重新啟動', 'success');
}
async function onBackup() {
  const r = await window.ctlBackup();
  if (r.ok) toast('備份完成:' + r.file, 'success');
  else toast('備份失敗:' + (r.error || ''), 'error');
}
async function showSettings() {
  const cfg = await window.ctlGetConfig();
  if (cfg.error) { toast('讀取設定失敗:' + cfg.error, 'error'); return; }
  document.getElementById('cfg-host').value = cfg.host || '';
  document.getElementById('cfg-port').value = cfg.port || 8080;
  document.getElementById('cfg-data-dir').value = cfg.data_dir || './data';
  document.getElementById('cfg-site-name').value = cfg.site_name || 'Yehnote';
  document.getElementById('cfg-base-url').value = cfg.base_url || '';
  document.getElementById('cfg-registration').value = cfg.registration || 'approval';
  document.getElementById('settings-overlay').hidden = false;
}
function hideSettings() {
  document.getElementById('settings-overlay').hidden = true;
}
function getSettingsForm() {
  return {
    host: document.getElementById('cfg-host').value.trim(),
    port: parseInt(document.getElementById('cfg-port').value, 10) || 0,
    data_dir: document.getElementById('cfg-data-dir').value.trim(),
    site_name: document.getElementById('cfg-site-name').value.trim(),
    base_url: document.getElementById('cfg-base-url').value.trim(),
    registration: document.getElementById('cfg-registration').value,
  };
}
async function onSaveConfig() {
  const r = await window.ctlSaveConfig(getSettingsForm());
  if (r.ok) {
    toast('已儲存,點「重新啟動」才會生效', 'success');
    hideSettings();
  } else {
    toast('儲存失敗:' + (r.error || ''), 'error');
  }
}
async function onSaveAndRestart() {
  const r = await window.ctlSaveConfig(getSettingsForm());
  if (!r.ok) { toast('儲存失敗:' + (r.error || ''), 'error'); return; }
  hideSettings();
  document.querySelector('#status .dot').className = 'dot wait';
  document.getElementById('status-text').textContent = '套用設定中…';
  await window.ctlRestart();
  await refresh();
  toast('已套用新設定', 'success');
}
async function onReset() {
  if (!confirm('⚠️  這會刪除所有筆記、使用者、筆記本、設定。\n\n會自動先打包成 zip 備份在工作目錄。\n\n要繼續嗎?')) return;
  if (!confirm('再次確認:第一個註冊的人會自動成為新管理員。\n\n按下「確定」後立即執行。')) return;
  document.querySelector('#status .dot').className = 'dot wait';
  document.getElementById('status-text').textContent = '清除中…';
  const r = await window.ctlReset();
  if (r.ok) {
    toast('已清除並重啟,備份在 ' + r.backup, 'success');
    setTimeout(refresh, 1500);
  } else {
    toast('清除失敗:' + (r.error || ''), 'error');
    refresh();
  }
}

refresh();
setInterval(refresh, 2500);
</script>
</body>
</html>
`
