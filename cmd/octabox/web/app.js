'use strict';
const $ = (id) => document.getElementById(id);
function setText(el, value) {
  value = String(value);
  if (el.textContent !== value) el.textContent = value;
}
function setHTML(el, value) {
  if (el._lastStableHTML !== value) {
    el.innerHTML = value;
    el._lastStableHTML = value;
  }
}
function freshness(entry) {
  return entry
    ? 'Данные на ' + new Date(entry.at).toLocaleTimeString('ru-RU')
    : 'Проверяем состояние…';
}
let state = { settings: {}, profiles: [] };
let profileFilter = 'all';
async function api(path, opts = {}) {
  const session = stateCoordinator.session();
  const mutating =
    !!opts.method && !['GET', 'HEAD'].includes(opts.method.toUpperCase());
  const mutationSession = mutating ? stateCoordinator.beginMutation() : null;
  if (mutating) invalidateLive();
  let res,
    transportFailed = true;
  try {
    res = await fetch(path, {
      headers: { 'Content-Type': 'application/json' },
      ...opts,
    });
    transportFailed = false;
  } finally {
    if (mutating) {
      stateCoordinator.endMutation(mutationSession, transportFailed);
      invalidateLive();
    }
  }
  let data = {};
  try {
    data = await res.json();
  } catch (e) {}
  if (res.status === 401) {
    if (session === stateCoordinator.session()) showLogin();
    const e = new Error(data.error || 'unauthorized');
    e.status = 401;
    throw e;
  }
  if (!res.ok) {
    const e = new Error(data.error || 'HTTP ' + res.status);
    e.status = res.status;
    e.testCooldownSeconds = data.testCooldownSeconds;
    e.testInProgress = data.testInProgress;
    throw e;
  }
  return data;
}
async function apiLive(path) {
  const controller = new AbortController(),
    timer = setTimeout(() => controller.abort(), 6000);
  try {
    return await api(path, { signal: controller.signal });
  } finally {
    clearTimeout(timer);
  }
}
function toast(msg, isError = false) {
  const el = $('toast');
  el.textContent = msg;
  el.className = 'toast' + (isError ? ' error-toast' : '');
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add('hidden'), 5000);
}
function resetConfigPreview() {
  const box = $('configPreview'),
    button = $('showConfig');
  box.textContent = '';
  box.classList.add('hidden');
  button.textContent = 'Показать итоговый config.json';
  button.setAttribute('aria-expanded', 'false');
  button.disabled = false;
}
let cancelPendingLogout = () => {};
function showLogin() {
  cancelPendingLogout();
  stateCoordinator.transition();
  resetConfigPreview();
  confirmUI.finish(false);
  sessionViews.suspend();
  const dialog = $('settingsDialog');
  if (dialog?.open) dialog.close();
  invalidateLive();
  clientUI.resetSession();
  logUI.clearText();
  $('logFreshness').textContent = '';
  $('login').classList.remove('hidden');
  $('app').classList.add('hidden');
  resetMonitor();
  $('loginForm').classList.remove('hidden');
  $('setupForm').classList.add('hidden');
}
function showSetup() {
  cancelPendingLogout();
  stateCoordinator.transition();
  resetConfigPreview();
  confirmUI.finish(false);
  sessionViews.suspend();
  invalidateLive();
  clientUI.resetSession();
  logUI.clearText();
  $('login').classList.remove('hidden');
  $('app').classList.add('hidden');
  $('loginForm').classList.add('hidden');
  $('setupForm').classList.remove('hidden');
}
function showApp() {
  stateCoordinator.transition();
  sessionViews.resume();
  $('login').classList.add('hidden');
  $('app').classList.remove('hidden');
}
function esc(s) {
  return String(s ?? '').replace(
    /[&<>"']/g,
    (c) =>
      ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[
        c
      ],
  );
}
function fmtTime(t) {
  if (!t || String(t).startsWith('0001')) return '—';
  try {
    return new Date(t).toLocaleString();
  } catch (e) {
    return String(t);
  }
}
// Show the configured server-side transport, not the client traffic carried by it.
// The returned text is HTML-escaped and safe to interpolate into
// innerHTML; callers must not escape it again.
function outboundEndpoint(server, ports) {
  return `${esc(server || '—')}:${esc(ports || '—')}`;
}
function outboundTransport(network) {
  switch (String(network || 'tcp').toLowerCase()) {
    case 'tcp':
      return 'TCP';
    case 'ws':
      return 'TCP · WebSocket';
    case 'grpc':
      return 'TCP · gRPC';
    case 'http':
      return 'TCP · HTTP';
    case 'h2':
      return 'TCP · HTTP/2';
    case 'xhttp':
      return 'XHTTP';
    case 'mkcp':
    case 'kcp':
      return 'UDP · mKCP';
    case 'httpupgrade':
      return 'TCP · HTTPUpgrade';
    default:
      return esc(String(network));
  }
}
function profileDetail(p) {
  if (p.trojan)
    return `${outboundEndpoint(p.trojan.server, p.trojan.port)} · ${outboundTransport(p.trojan.network)} · ${esc((p.trojan.security || 'none').toUpperCase())}`;
  if (p.anytls)
    return `${outboundEndpoint(p.anytls.server, p.anytls.port)} · TCP · TLS`;
  if (p.vmess)
    return 'Старый профиль: новые подключения этого типа больше не добавляются';
  if (p.vless)
    return `${outboundEndpoint(p.vless.server, p.vless.port)} · ${outboundTransport(p.vless.network)} · ${esc((p.vless.security || 'none').toUpperCase())}`;
  if (p.tuic)
    return `${outboundEndpoint(p.tuic.server, p.tuic.port)} · UDP · QUIC · ${esc((p.tuic.congestionControl || 'cubic').toUpperCase())} · UDP relay: ${esc((p.tuic.udpRelayMode || 'native').toUpperCase())}`;
  if (p.hysteria2) {
    const o = p.hysteria2,
      ports = o.ports || o.port;
    return `${outboundEndpoint(o.server, ports)} · UDP · QUIC${o.ports ? ' · смена портов' : ''}`;
  }
  if (p.mieru) {
    const o = p.mieru,
      bindings = Array.isArray(o.bindings) ? o.bindings : [],
      index =
        Number.isInteger(o.activeBinding) &&
        o.activeBinding >= 0 &&
        o.activeBinding < bindings.length
          ? o.activeBinding
          : 0,
      active = bindings[index];
    if (!active)
      return `${outboundEndpoint(o.server, '—')} · транспорт не указан`;
    const protocol = String(active.protocol || '').toUpperCase(),
      selected = o.useAllBindings
        ? bindings.filter(
            (b) => String(b.protocol || '').toUpperCase() === protocol,
          )
        : [active];
    return `${outboundEndpoint(o.server, selected.map((b) => b.port).join(', '))} · ${esc(protocol || 'транспорт не указан')}`;
  }
  if (p.naive)
    return `${outboundEndpoint(p.naive.server, p.naive.port)} · ${p.naive.quic ? 'UDP · QUIC · HTTP/3' : 'TCP · HTTP/2'}`;
  if (p.trusttunnel)
    return `${outboundEndpoint(p.trusttunnel.server, p.trusttunnel.port)} · ${p.trusttunnel.quic ? 'UDP · QUIC · HTTP/3' : 'TCP · HTTP/2'}`;
  return '';
}
function targetOptions(selected) {
  const opts = [
    ['direct', 'Direct (напрямую)'],
    ['block', 'Block (запретить)'],
  ];
  for (const g of state.settings.groups || []) {
    const type = g.type === 'urltest' ? 'urltest' : 'fallback';
    opts.push([
      'group:' + g.id,
      `Группа · ${g.name} [${type}]`,
      `Группа · ${g.name}`,
      type,
      false,
      type,
    ]);
  }
  for (const p of state.profiles)
    opts.push([
      p.id,
      `${p.name} [${p.type}]${p.enabled ? '' : ' (выкл)'}`,
      p.name,
      p.type,
      !p.enabled,
    ]);
  if (selected && !opts.some(([v]) => v === selected))
    opts.push([selected, 'Неизвестный outbound (не найден)']);
  return opts
    .map(
      ([v, t, name, type, disabled, groupType]) =>
        `<option value="${esc(v)}"${type ? ` data-outbound-name="${esc(name)}" data-outbound-type="${esc(type)}"${disabled ? ' data-outbound-disabled="1"' : ''}${groupType ? ` data-outbound-group="${groupType}"` : ''}` : ''}${v === selected ? ' selected' : ''}>${esc(t)}</option>`,
    )
    .join('');
}
// Compact, consistent pictograms for entry and exit cards. Protocol remains in its badge.
function endpointIcon(type) {
  const paths =
    type === 'tun'
      ? '<circle cx="12" cy="5" r="2"/><circle cx="5" cy="19" r="2"/><circle cx="19" cy="19" r="2"/><path d="M12 7v5M5 17v-2a3 3 0 0 1 3-3h8a3 3 0 0 1 3 3v2"/>'
      : type === 'socks'
        ? '<rect x="4" y="4" width="16" height="7" rx="2"/><rect x="4" y="13" width="16" height="7" rx="2"/><path d="M8 7.5h.01M8 16.5h.01M12 7.5h5M12 16.5h5"/>'
        : '<circle cx="10" cy="11" r="6.5"/><path d="M10 11h9m-3-3 3 3-3 3"/>';
  return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">${paths}</svg>`;
}

function render() {
  if (state.platform === 'ubuntu') configureUbuntuUI();
  document
    .querySelector('[data-tab=clients]')
    .classList.toggle('hidden', state.platform === 'ubuntu');
  document
    .querySelectorAll('.source-tun-note')
    .forEach((el) =>
      el.classList.toggle('hidden', state.platform === 'ubuntu'),
    );
  $('version').textContent = 'v' + state.version;
  $('navCount').textContent = state.profiles.length;
  $('profilesCount').textContent = state.profiles.length;
  const enabledCount = $('importEnabledCount');
  if (enabledCount)
    enabledCount.textContent = state.profiles.filter((p) => p.enabled).length;
  const savedInputs = inboundUI.fromSettings(),
    bindings = new Map();
  for (const inbound of savedInputs) {
    if (!bindings.has(inbound.target)) bindings.set(inbound.target, []);
    bindings.get(inbound.target).push(inbound);
  }
  const bound = (p) => bindings.get(p.id) || [];
  $('filterAll').textContent = state.profiles.length;
  $('filterEnabled').textContent = state.profiles.filter(
    (p) => p.enabled,
  ).length;
  $('filterUnbound').textContent = state.profiles.filter(
    (p) => bound(p).length === 0,
  ).length;
  const c = state.core || {};
  $('diagnosticsCoreBadge').textContent = c.running
    ? '● Работает'
    : '● Остановлено';
  $('diagnosticsCoreBadge').classList.toggle('off', !c.running);
  $('sideCore').textContent = c.running ? 'Работает' : 'Остановлено';
  document.querySelectorAll('.mobile-core').forEach((el) => {
    el.textContent = 'Ядро';
    el.classList.toggle('running', !!c.running);
  });
  document
    .querySelectorAll('.core-state-dot')
    .forEach((el) => el.classList.toggle('running', !!c.running));
  document
    .querySelector('.side-status')
    .classList.toggle('running', !!c.running);
  $('panelVersionStatus').textContent =
    `Запущенная панель: ${state.version} · Установленная: ${state.installedVersion || 'не определена'}${state.panelNeedsRestart ? ' · Обновление установлено, но запущен старый процесс: требуется перезапуск веб-службы.' : ' '}`;
  $('opkgWarning').classList.toggle('hidden', !state.opkgConfigWarning);
  $('coreStatus').innerHTML =
    `Состояние: <b>${c.running ? 'работает' : 'остановлено'}</b>${c.running ? ` · PID ${c.pid} · с ${fmtTime(c.startedAt)}` : ''}<br>Бинарник: <code>${esc(c.path)}</code>${c.lastError ? `<br><span class="error">${esc(c.lastError)}</span>` : ''}`;
  const list = $('profiles');
  const existing = new Map(
    [...list.querySelectorAll(':scope > .profile')].map((el) => [
      el.dataset.profileKey,
      el,
    ]),
  );
  const visible = panelOrderedItems(
    'profiles',
    state.profiles.filter(
      (p) =>
        profileFilter === 'all' ||
        (profileFilter === 'enabled' && p.enabled) ||
        (profileFilter === 'unbound' && bound(p).length === 0),
    ),
  );
  if (!visible.length) {
    list.innerHTML =
      '<div class="card hint">' +
      (state.profiles.length
        ? 'Нет профилей для выбранного фильтра.'
        : 'Профилей пока нет. Импортируйте ссылку или добавьте профиль.') +
      '</div>';
  } else {
    list.querySelectorAll(':scope > .hint').forEach((el) => el.remove());
  }
  let position = 0;
  for (const p of visible) {
    const assigned = bound(p),
      memberGroups = (state.settings.groups || []).filter((g) =>
        g.profiles.includes(p.id),
      ),
      signature = JSON.stringify([
        p,
        assigned,
        memberGroups.map((g) => [g.id, g.name]),
        (state.settings.subscriptions || []).find(
          (s) => s.id === p.subscriptionId,
        )?.name,
      ]);
    const previous = existing.get(p.id);
    if (previous && previous._profileSignature === signature) {
      existing.delete(p.id);
      const current = list.children[position];
      if (current !== previous) list.insertBefore(previous, current || null);
      position++;
      continue;
    }
    const badges = assigned
      .map((v) => {
        const type = v.type === 'tun' ? 'TUN' : 'SOCKS5';
        const name = v.name || type;
        return `<span class="profile-inbound ${v.type === 'tun' ? 'tun' : 'socks'} ${v.enabled ? '' : 'off'}">${esc(name)}${v.enabled ? '' : ' · выключен'}</span>`;
      })
      .join('');
    const cardWarnings = (p.warnings || []).filter(
      (w) =>
        !(
          p.type === 'hysteria2' &&
          w.startsWith(
            'Fingerprint (fp) из ссылки сохранён, но для Hysteria2 не применяется:',
          )
        ),
    );
    const el = document.createElement('div');
    el.className = 'profile' + (p.enabled ? '' : ' disabled');
    el.dataset.profileKey = p.id;
    el.innerHTML = `<div class="profile-info"><div class="profile-icon">${endpointIcon('out')}</div><div class="profile-content"><div class="profile-heading"><h3>${esc(p.name)}</h3><span class="tag">${esc(p.type)}</span><span class="profile-state ${p.enabled ? 'enabled' : ''}">${p.enabled ? 'Включён' : 'Выключен'}</span></div><div class="meta">${profileDetail(p)}</div><div class="meta updated">Обновлён ${fmtTime(p.updatedAt)}</div>${cardWarnings.length ? `<div class="warning">${cardWarnings.map(esc).join('<br>')}</div>` : ''}</div></div>
      <div class="profile-inbounds"><div class="profile-inbounds-heading"><span>ПРИВЯЗАННЫЕ ВХОДЫ</span><span>${assigned.length}</span></div>${assigned.length ? `<div class="profile-inbound-list">${badges}</div>` : p.subscriptionId ? '' : '<p class="profile-inbound-empty">Нет прямых привязок</p>'}${p.subscriptionId ? `<p class="profile-group-membership">Участвует в подписке: ${esc((state.settings.subscriptions || []).find((s) => s.id === p.subscriptionId)?.name || 'Подписка')}${p.subscriptionMissing ? ' · не найден в подписке' : ''}</p>` : ''}${memberGroups.length ? `<p class="profile-group-membership">Участвует в группе: ${memberGroups.map((g) => esc(g.name)).join(', ')}</p>` : ''}</div>
      <div class="actions">
        <button type="button" class="switch-control profile-toggle" role="switch" aria-checked="${p.enabled}" aria-label="${p.enabled ? 'Выключить' : 'Включить'} профиль ${esc(p.name)}" data-act="toggle" data-id="${esc(p.id)}"></button>
        <button type="button" class="small ghost" data-act="test" data-id="${p.id}">Тест</button>
        <button type="button" class="small ghost" data-act="speed" data-id="${esc(p.id)}">Скорость</button>
        <button type="button" class="small ghost" data-act="edit" data-id="${p.id}">Изменить</button>
        <button type="button" class="small danger" data-act="delete" data-id="${p.id}">Удалить</button>
      </div>`;
    el._profileSignature = signature;
    let node = el;
    if (previous) {
      previous.replaceWith(el);
      existing.delete(p.id);
    }
    const current = list.children[position];
    if (current !== node) list.insertBefore(node, current || null);
    position++;
  }
  for (const node of existing.values()) node.remove();
  applyPanelOrder('profiles');
  subscriptionUI.render();
  inboundUI.render();
  groupUI.render(false);
  if (monitorVisible()) renderSavedBindings();
  setTestLimit(state.testCooldownSeconds || 0, !!state.testInProgress);
  applyConnectionDisplay();
  const s = state.settings;
  if (!settingsUI.isDirty()) {
    $('autoStart').checked = !!s.autoStart;
    $('logLevel').value = s.logLevel || 'info';
    $('logMaxSizeMB').value = s.logMaxSizeMB || 5;
    $('logMaxFiles').value = s.logMaxFiles || 2;
    $('testUrl').value = s.testUrl || '';
    $('testUrl2').value = s.testUrl2 || '';
    $('tunWarning').classList.toggle(
      'hidden',
      state.platform === 'ubuntu' || !!state.tunAvailable,
    );
    $('certStore').value = s.certificateStore || 'system';
    const rawFont = String(s.uiFont || '')
      .trim()
      .toLowerCase();
    let savedFontLS = null;
    try {
      savedFontLS = localStorage.getItem('octabox-font');
    } catch (e) {}
    $('uiFont').value = [
      'golos',
      'inter',
      'rubik',
      'roboto',
      'overpass',
      'onest',
      'ibm-plex-sans',
      'manrope',
      'nunito-sans',
      'fira-sans',
      'ubuntu',
      'pt-sans',
    ].includes(rawFont)
      ? rawFont
      : rawFont === 'system' && savedFontLS === 'system'
        ? 'system'
        : 'pt-sans';
    window.applyUiFont?.($('uiFont').value);
    $('certPath').value = s.certificatePath || '';
    $('certificate').value = s.certificate || '';
    $('webListen').value = s.webListen || '';
    $('webHosts').value = (s.webAllowedHosts || []).join(', ');
    $('webSubnets').value = (s.webAllowedSubnets || []).join(', ');
  }
}
function refresh() {
  return stateCoordinator.refresh();
}
// Preserve the last view while refreshing, marked as a previous snapshot.
let navigationRevision = 0;
function switchTab(name, initialMonitor = null) {
  if (name === 'connections' && state.settings?.panelDisplay?.hideConnections)
    return;
  if (name === 'clients' && state.platform === 'ubuntu') return;
  navigationRevision++;
  const wasMonitor = monitorVisible();
  $('breadcrumb').textContent =
    {
      profiles: 'ВЫХОДЫ',
      groups: 'ГРУППЫ',
      subscriptions: 'ПОДПИСКИ',
      mapping: 'ВХОДЫ И ПРИВЯЗКИ',
      settings: 'НАСТРОЙКИ',
      status: 'СТАТУС',
      connections: 'СОЕДИНЕНИЯ',
      clients: 'КЛИЕНТЫ',
      diagnostics: 'ДИАГНОСТИКА',
      help: 'СПРАВКА',
    }[name] || name;
  document
    .querySelectorAll('nav button')
    .forEach((b) => b.classList.toggle('active', b.dataset.tab === name));
  const activeNavButton = document.querySelector('nav button.active'),
    navEl = activeNavButton?.closest('nav');
  if (activeNavButton && navEl) {
    const r = activeNavButton.getBoundingClientRect(),
      nr = navEl.getBoundingClientRect();
    navEl.scrollTo({
      left: Math.max(
        0,
        navEl.scrollLeft + (r.left - nr.left) - (nr.width - r.width) / 2,
      ),
      behavior: 'smooth',
    });
  }
  document
    .querySelectorAll('.tab')
    .forEach((s) => s.classList.toggle('active', s.id === 'tab-' + name));
  if (name === 'clients') clientUI.load();
  if (name === 'diagnostics') {
    logUI.showSnapshot();
    logUI.load();
    logUI.start();
  } else logUI.stop();
  if (name === 'status' || name === 'connections') {
    window.scrollTo(0, 0);
    if (
      !wasMonitor &&
      liveRecent(liveCache.monitor) &&
      liveCache.monitor.data?.available
    ) {
      monitorUI.showCached(liveCache.monitor);
    } else if (!monitorUI.hasSnapshot()) monitorDraw();
    loadMonitor(initialMonitor);
  } else resetMonitor();
  if (name === 'mapping') {
    if (liveRecent(liveCache.inbound))
      inboundUI.paintStatus(liveCache.inbound.data);
    inboundUI.loadStatus();
  }
  if (name === 'groups') {
    if (liveRecent(liveCache.group)) groupUI.paintStatus(liveCache.group.data);
    groupUI.loadStatus();
  } else groupUI.invalidateEpoch();
}
// Suspend body-level app modals while authentication is required, without discarding drafts.
function createSessionViews({ document }) {
  let suspended = null;
  function suspend() {
    if (suspended) return;
    suspended = [];
    for (const modal of document.querySelectorAll('body > .modal')) {
      suspended.push([modal, modal.inert]);
      modal.inert = true;
    }
    document.body.classList.add('session-locked');
  }
  function resume() {
    if (!suspended) return;
    for (const [modal, previous] of suspended) modal.inert = previous;
    suspended = null;
    document.body.classList.remove('session-locked');
  }
  return Object.freeze({
    suspend,
    resume,
    isSuspended: () => suspended !== null,
  });
}
const sessionViews = createSessionViews({ document });
// Memory-only live snapshots and generation; exposed facade has fixed keys.
function createLiveRuntime({
  document,
  $,
  getState,
  getMonitor,
  getGroups,
  getInbound,
}) {
  let generation = 0;
  const entries = { group: null, inbound: null, monitor: null, log: null },
    cache = {};
  for (const key of Object.keys(entries))
    Object.defineProperty(cache, key, {
      enumerable: true,
      get: () => entries[key],
      set: (value) => {
        entries[key] = value;
      },
    });
  Object.freeze(cache);
  function invalidate() {
    generation++;
    for (const key of Object.keys(entries)) entries[key] = null;
    const monitor = getMonitor();
    if (monitor.isCached()) monitor.resetMonitor();
  }
  function ready() {
    return !document.hidden && !$('app').classList.contains('hidden');
  }
  function recent(entry) {
    return entry && Date.now() - entry.at < 15000;
  }
  function stamp(entry) {
    return (
      ' · снимок на ' +
      new Date(entry.at).toLocaleTimeString('ru-RU') +
      '; обновляем'
    );
  }
  function warm() {
    if (!ready()) return;
    if ((getState().settings.groups || []).length) getGroups().loadStatus();
    if (getInbound().fromSettings().length) getInbound().loadStatus();
  }
  return Object.freeze({
    cache,
    generation: () => generation,
    invalidate,
    ready,
    recent,
    stamp,
    warm,
  });
}
const liveRuntime = createLiveRuntime({
  document,
  $,
  getState: () => state,
  getMonitor: () => monitorUI,
  getGroups: () => groupUI,
  getInbound: () => inboundUI,
});
const liveCache = liveRuntime.cache;
function invalidateLive() {
  return liveRuntime.invalidate();
}
function liveReady() {
  return liveRuntime.ready();
}
function liveRecent(entry) {
  return liveRuntime.recent(entry);
}
function liveStamp(entry) {
  return liveRuntime.stamp(entry);
}
function warmLive() {
  return liveRuntime.warm();
}
// Reject or retry snapshots invalidated by another refresh, mutation or session change.
function createStateCoordinator({
  api,
  apply,
  onError,
  onPendingChange = () => {},
  onForeignDone = () => {},
}) {
  let revision = 0,
    sessionEpoch = 0,
    latestRequest = 0,
    activeTicket = 0,
    activeSession = 0,
    waiters = [],
    uncertain = false;
  const pendingBySession = new Map();
  function pendingCurrent() {
    return pendingBySession.get(sessionEpoch) || 0;
  }
  function foreignPending() {
    let n = 0;
    for (const [session, count] of pendingBySession)
      if (session !== sessionEpoch) n += count;
    return n;
  }
  function report() {
    onPendingChange({ foreign: foreignPending(), uncertain });
  }
  function wake() {
    const current = waiters;
    waiters = [];
    for (const resolve of current) resolve();
  }
  function invalidate() {
    revision++;
  }
  function transition() {
    sessionEpoch++;
    invalidate();
    wake();
    report();
  }
  function beginMutation() {
    const session = sessionEpoch;
    pendingBySession.set(session, (pendingBySession.get(session) || 0) + 1);
    invalidate();
    report();
    return session;
  }
  function endMutation(session, transportFailed = false) {
    const count = pendingBySession.get(session) || 0;
    if (!count) throw Error('Unbalanced mutation lifecycle');
    if (count === 1) pendingBySession.delete(session);
    else pendingBySession.set(session, count - 1);
    const foreign = session !== sessionEpoch;
    if (foreign && transportFailed) uncertain = true;
    invalidate();
    if (!pendingCurrent()) wake();
    report();
    if (foreign) onForeignDone();
  }
  function acknowledgeUncertain() {
    uncertain = false;
    report();
  }
  async function refresh() {
    const ticket = ++latestRequest,
      session = sessionEpoch;
    activeTicket = ticket;
    activeSession = session;
    const current = () => ticket === latestRequest && session === sessionEpoch;
    try {
      while (current()) {
        if (pendingCurrent()) {
          await new Promise((resolve) => waiters.push(resolve));
          continue;
        }
        const started = revision;
        try {
          const snapshot = await api('/api/state');
          if (!current()) return;
          if (started !== revision || pendingCurrent()) continue;
          apply(snapshot);
          return;
        } catch (error) {
          if (!current()) return;
          if (started !== revision || pendingCurrent()) continue;
          onError(error);
          return;
        }
      }
    } finally {
      if (activeTicket === ticket) activeTicket = 0;
    }
  }
  return Object.freeze({
    invalidate,
    transition,
    beginMutation,
    endMutation,
    acknowledgeUncertain,
    refresh,
    isRefreshing: () => !!activeTicket && activeSession === sessionEpoch,
    session: () => sessionEpoch,
  });
}
const stateCoordinator = createStateCoordinator({
  api,
  apply: (snapshot) => {
    state = snapshot;
    invalidateLive();
    render();
    warmLive();
  },
  onError: (error) => {
    if (error.message !== 'unauthorized') toast(error.message, true);
  },
  onPendingChange: ({ foreign, uncertain }) => {
    const box = $('sessionPendingNotice'),
      text = $('sessionPendingText'),
      dismiss = $('sessionPendingDismiss');
    const message = foreign
      ? uncertain
        ? 'Запрос предыдущего сеанса ещё выполняется; результат другого запроса неизвестен. Проверьте изменения перед повтором.'
        : 'Запрос предыдущего сеанса ещё выполняется. Данные могут измениться; дождитесь результата перед повтором действия.'
      : 'Связь с запросом предыдущего сеанса прервалась. Его результат неизвестен: проверьте изменения перед повтором.';
    setText(text, message);
    box.classList.toggle('hidden', !foreign && !uncertain);
    dismiss.classList.toggle('hidden', !uncertain);
  },
  onForeignDone: () => {
    queueMicrotask(() => {
      if (liveReady() && !stateCoordinator.isRefreshing()) refresh();
    });
  },
});
// Confirmation lifecycle is private. Overlapping actions are rejected, not queued.
function createConfirmUI({ $, document }) {
  let pending = null;
  function finish(answer) {
    if (!pending) return;
    const current = pending;
    pending = null;
    const modal = $('confirmModal');
    if (modal.open) modal.close();
    modal.classList.add('hidden');
    for (const [element, wasInert] of current.inertBefore)
      element.inert = wasInert;
    if (current.previous?.isConnected) current.previous.focus();
    current.resolve(!!answer);
  }
  function ask(
    message,
    {
      title = 'Подтвердить действие',
      accept = 'Продолжить',
      danger = false,
    } = {},
  ) {
    if (pending) return Promise.resolve(false);
    const modal = $('confirmModal'),
      previous = document.activeElement;
    $('confirmTitle').textContent = title;
    $('confirmMessage').textContent = message;
    $('confirmAccept').textContent = accept;
    $('confirmAccept').classList.toggle('confirm-danger', danger);
    $('confirmIcon').classList.toggle('confirm-icon-danger', danger);
    const inertBefore = [];
    for (const child of document.body.children) {
      if (child !== modal) {
        inertBefore.push([child, child.inert]);
        child.inert = true;
      }
    }
    modal.classList.remove('hidden');
    try {
      modal.showModal();
    } catch (error) {
      modal.classList.add('hidden');
      for (const [element, wasInert] of inertBefore) element.inert = wasInert;
      throw error;
    }
    $('confirmCancel').focus();
    return new Promise((resolve) => {
      pending = { resolve, previous, inertBefore };
    });
  }
  function init() {
    $('confirmAccept').onclick = () => finish(true);
    $('confirmCancel').onclick = () => finish(false);
    $('confirmModal').onclick = (e) => {
      if (e.target === $('confirmModal')) finish(false);
    };
    $('confirmModal').addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        finish(false);
      } else if (e.key === 'Tab') {
        const buttons = [$('confirmCancel'), $('confirmAccept')],
          index = buttons.indexOf(document.activeElement);
        if (
          index < 0 ||
          (e.shiftKey && index === 0) ||
          (!e.shiftKey && index === buttons.length - 1)
        ) {
          e.preventDefault();
          buttons[e.shiftKey ? buttons.length - 1 : 0].focus();
        }
      }
    });
  }
  return Object.freeze({ ask, finish, init, isPending: () => !!pending });
}
const confirmUI = createConfirmUI({ $, document });
function confirmPanel(message, options) {
  return sessionViews.isSuspended()
    ? Promise.resolve(false)
    : confirmUI.ask(message, options);
}
// Profile editor state and helpers are private to this instance.
function createProfileEditorUI({
  $,
  api,
  confirmPanel,
  esc,
  getProfileHelpUI,
  getState,
}) {
  let editDraft = null,
    patternDirty = false,
    patternReady = false,
    patternGeneration = 0,
    profileDirty = false,
    editRevision = 0,
    editPreviousFocus = null,
    editAppWasInert = false;
  // The backing value keeps the existing ordered, comma-separated API representation.
  function setupALPN(input) {
    const defaults = ['h2', 'http/1.1', 'h3', 'h3-29', 'spdy/3.1'];
    let selected = input.value
      ? input.value
          .split(',')
          .map((v) => v.trim())
          .filter(Boolean)
      : [];
    const details = document.createElement('details');
    details.className = 'alpn-picker';
    details.innerHTML =
      '<summary aria-label="ALPN">По умолчанию</summary><div class="alpn-panel"><div class="alpn-list"></div><div class="alpn-custom"><input type="text" maxlength="255" placeholder="Свой ALPN" aria-label="Свой ALPN"><button type="button" class="small ghost">Добавить</button></div><div class="alpn-error error" role="alert"></div><p class="hint">Порядок выбранных значений задаёт приоритет. Пустой список — настройка ядра по умолчанию.</p></div>';
    input.type = 'hidden';
    input.after(details);
    const summary = details.querySelector('summary'),
      list = details.querySelector('.alpn-list'),
      custom = details.querySelector('.alpn-custom input'),
      error = details.querySelector('.alpn-error');
    function sync() {
      input.value = selected.join(',');
      input.dispatchEvent(new Event('change', { bubbles: true }));
      render();
    }
    function render() {
      summary.textContent = selected.length
        ? selected.join(', ')
        : 'По умолчанию';
      list.replaceChildren();
      for (const value of [
        ...selected,
        ...defaults.filter((v) => !selected.includes(v)),
      ]) {
        const row = document.createElement('div');
        row.className = 'alpn-row';
        const check = document.createElement('input');
        check.type = 'checkbox';
        check.checked = selected.includes(value);
        check.setAttribute('aria-label', value);
        check.onchange = () => {
          selected = check.checked
            ? [...selected, value]
            : selected.filter((v) => v !== value);
          sync();
        };
        const text = document.createElement('span');
        text.textContent = value;
        row.append(check, text);
        if (check.checked) {
          for (const [symbol, shift] of [
            ['↑', -1],
            ['↓', 1],
          ]) {
            const button = document.createElement('button');
            button.type = 'button';
            button.className = 'alpn-move';
            button.textContent = symbol;
            button.setAttribute(
              'aria-label',
              (shift < 0 ? 'Выше ' : 'Ниже ') + value,
            );
            const index = selected.indexOf(value);
            button.disabled =
              index + shift < 0 || index + shift >= selected.length;
            button.onclick = () => {
              const next = index + shift;
              [selected[index], selected[next]] = [
                selected[next],
                selected[index],
              ];
              sync();
            };
            row.append(button);
          }
        }
        list.append(row);
      }
    }
    function addCustom() {
      const value = custom.value.trim();
      if (
        !value ||
        new TextEncoder().encode(value).length > 255 ||
        /[^\x21-\x7e]|,/.test(value)
      ) {
        error.textContent =
          'Введите одно значение ALPN: до 255 печатных ASCII-символов без запятой.';
        return;
      }
      if (selected.includes(value)) {
        error.textContent = 'Это значение уже выбрано.';
        return;
      }
      error.textContent = '';
      custom.value = '';
      selected.push(value);
      sync();
    }
    details.querySelector('.alpn-custom button').onclick = addCustom;
    custom.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        addCustom();
      }
    });
    render();
  }
  const commonFieldHelp = {
    server: 'IP-адрес или DNS-имя сервера без схемы и порта.',
    port: 'Порт сервера; должен совпадать с настройками сервера.',
    uuid: 'UUID пользователя, выданный сервером.',
    password: 'Секрет для авторизации; должен совпадать с сервером.',
    username: 'Имя пользователя на сервере.',
    sni: 'Имя для TLS и проверки сертификата, обычно домен сертификата.',
    alpn: 'Протоколы TLS в порядке предпочтения; значения должны поддерживаться сервером.',
    fingerprint:
      'uTLS имитирует TLS-профиль клиента. Для REALITY нужен совместимый fingerprint.',
    insecure:
      'Отключает проверку сертификата и снижает безопасность; без необходимости не включайте.',
    certificate: 'Дополнительный доверенный сертификат CA в формате PEM.',
    certificatePath: 'Путь к PEM-файлу CA на роутере.',
    network: 'Транспорт подключения; должен соответствовать серверу.',
    security:
      'Защита соединения. None отключает TLS; REALITY требует совместимого сервера, ключа и uTLS.',
    publicKey: 'Публичный ключ REALITY от сервера, не приватный ключ.',
    shortId: 'Short ID REALITY от сервера, шестнадцатеричные символы.',
    flow: 'Режим VLESS. Vision требует поддержки сервера и обычно используется с TCP.',
    host: 'Host для выбранного транспорта; должен совпадать с сервером.',
    path: 'Путь выбранного транспорта; должен совпадать с сервером.',
    serviceName: 'Имя сервиса gRPC, настроенное на сервере.',
    mode: 'Режим XHTTP должен быть совместим с сервером; stream-one несовместим с download.',
    idleSessionCheckInterval:
      'Интервал проверки простаивающих AnyTLS-сессий, например 30s.',
    idleSessionTimeout:
      'Время до закрытия простаивающей AnyTLS-сессии, например 30s.',
    minIdleSession:
      'Минимум свободных AnyTLS-сессий; 0 — настройка ядра по умолчанию.',
    clientMetadata:
      'Необязательные метаданные AnyTLS; используйте при поддержке сервером.',
    congestionControl:
      'Алгоритм контроля перегрузки QUIC; согласуйте с сервером при необходимости.',
    udpRelayMode:
      'Способ передачи UDP в TUIC: native или QUIC stream. Нужна совместимость с сервером.',
    zeroRttHandshake:
      '0-RTT ускоряет повторное подключение, но допускает риск повтора данных; нужна поддержка сервера.',
    idleTimeout:
      'Тайм-аут бездействия клиентского QUIC-соединения, например 15s.',
    heartbeat: 'Интервал поддержания TUIC-соединения, например 10s.',
    ports: 'Порты или диапазоны port hopping; сервер должен их поддерживать.',
    hopInterval: 'Интервал смены порта при port hopping, например 30s.',
    upMbps: 'Скорость отправки в Мбит/с; 0 — значение ядра по умолчанию.',
    downMbps: 'Скорость получения в Мбит/с; 0 — значение ядра по умолчанию.',
    bbrProfile: 'Профиль управления перегрузкой Hysteria2 в этом ядре.',
    obfs: 'Маскировка Hysteria2; тип должен поддерживаться и совпадать с сервером.',
    obfsPassword: 'Пароль маскировки; должен совпадать с серверным.',
    geckoMinPacketSize:
      'Минимальный размер пакета; применяется только к Gecko.',
    geckoMaxPacketSize:
      'Максимальный размер пакета; применяется только к Gecko.',
    profile: 'Имя профиля Mieru в настройках клиента.',
    mtu: 'MTU Mieru: 1280–1400; пустое поле — по умолчанию.',
    multiplexing:
      'Степень объединения потоков Mieru в соединения; Default использует значение ядра.',
    handshakeMode:
      'Режим Mieru handshake; No wait уменьшает задержку, проверьте поддержку сервером.',
    insecureConcurrency:
      'Число одновременных туннельных соединений Naive. Увеличение может облегчить анализ трафика.',
    quicCongestionControl:
      'Алгоритм контроля перегрузки; применяется только при QUIC.',
    extraHeadersText: 'HTTP-заголовки Naive: один Header: value на строку.',
    quic: 'QUIC включает HTTP/3; выключено — HTTP/2. Режим должен поддерживаться сервером.',
    udpOverTcp:
      'UDP over TCP v2 требует совместимого сервера; не является обычным UDP поверх Naive.',
    antiDpi:
      'Фрагментация TLS для TrustTunnel; в этом ядре несовместима с QUIC.',
    healthCheck: 'Проверка работоспособности соединения TrustTunnel.',
    congestionController:
      'Контроль перегрузки TrustTunnel при QUIC; без QUIC не применяется.',
  };
  const specificFieldHelp = {
    'hysteria2.fingerprint':
      'Значение fp из ссылки сохраняется в профиле и экспорте, но не применяется к соединению Hysteria2 в текущем ядре. Ядро отдельно использует имитацию QUIC-рукопожатия Chrome.',
    'vless.extra.support-x25519mlkem768':
      'Включает гибридный обмен ключами X25519MLKEM768 для REALITY, если его требует сервер; совместимость зависит от uTLS fingerprint.',
    'hysteria2.hopIntervalMax':
      'Необязательно. С портами и Hop Interval задаёт диапазон случайного интервала; не меньше Hop Interval, который должен быть не меньше 5s. Например 2m. Пусто — прежнее поведение ядра.',
    'hysteria2.idleTimeout':
      'Необязательно. Тайм-аут простоя QUIC, например 2m; пусто — поведение ядра по умолчанию. Сервер также влияет на тайм-аут.',
    'hysteria2.keepAlivePeriod':
      'Необязательно. Интервал служебных пакетов QUIC для поддержания соединения, например 30s; пусто — поведение ядра по умолчанию. Трафик и расход ресурсов могут увеличиться.',
    'trojan.extra.support-x25519mlkem768':
      'Включает гибридный обмен ключами X25519MLKEM768 для REALITY, если его требует сервер; совместимость зависит от uTLS fingerprint.',
    'vless.extra.xhttp_extra':
      'Дополнительный JSON XHTTP: поддерживается часть полей sing-box; неизвестные и дублированные поля отклоняются. Xray downloadSettings не поддерживается.',
    'trojan.extra.xhttp_extra':
      'Дополнительный JSON XHTTP: поддерживается часть полей sing-box; неизвестные и дублированные поля отклоняются. Xray downloadSettings не поддерживается.',
    'naive.extra.ech':
      'ECH-конфигурация для Naive; нужна поддержка и корректная конфигурация сервера.',
  };
  const patternHelp = {
    tpSeed: 'Начальное значение генератора; пусто — случайный выбор.',
    tpUnlock: 'Разрешает генератору шире выбирать параметры pattern.',
    tpFragment: 'Делит TCP-трафик на части; на UDP не влияет.',
    tpSleep: 'Максимальная пауза при TCP-фрагментации, миллисекунды.',
    tpFragTarget:
      'Какие сегменты резать: все управляющие сегменты сессии (Session) или только первую запись на соединение (First write). Пусто — выбор по Seed.',
    tpFragMin:
      'Минимальная длина фрагмента TCP, байты (0–1024). Пусто — выбор по Seed.',
    tpFragMax:
      'Максимальная длина фрагмента TCP, байты (0–1024), не меньше минимальной. Пусто — выбор по Seed.',
    tpFragCount:
      'Максимум фрагментов на сегмент: 0 — стандартный предел ядра (16), иначе 2–16. Пусто — выбор по Seed.',
    tpNonce: 'Тип префикса nonce; Fixed использует заданные значения.',
    tpAllUdp: 'Применять nonce ко всем UDP-пакетам.',
    tpMin: 'Минимальная длина nonce в байтах.',
    tpMax: 'Максимальная длина nonce в байтах.',
    tpHex: 'Фиксированные префиксы в hex, по одному на строку.',
    tpPaddingMiddle: 'Максимальная длина промежуточного padding в байтах.',
    tpPaddingEnd: 'Максимальная длина завершающего padding в байтах.',
    tpEntropy:
      'Снижает энтропию с расходом трафика; нужна поддержка принимающей стороны.',
    tpRotation:
      'Вращение маски low entropy; согласуйте с принимающей стороной.',
  };
  const inboundHelp = {
    name: 'Локальное название входа в панели.',
    target: 'Трафик этого входа направляется в выбранный outbound.',
    interfaceName:
      'Имя реального TUN-интерфейса для настройки маршрутизации, например tun0.',
    address:
      'Адреса интерфейса в CIDR; используйте отдельную подсеть для каждого TUN.',
    mtu: 'Размер пакета TUN; подбирается под сеть и туннель.',
    stack:
      'Сетевой стек sing-box: gvisor, system или mixed; доступность зависит от устройства.',
    listen:
      'Локальный IP прослушивания SOCKS5. 127.0.0.1 доступен только на роутере.',
    port: 'Порт SOCKS5; не должен конфликтовать с другими службами.',
    username: 'Необязательный логин SOCKS5; задаётся вместе с паролем.',
    password:
      'Необязательный пароль SOCKS5; вместе с логином включает авторизацию.',
  };
  function addFieldHelp(input, text) {
    if (!input || !text) return;
    const label = input.closest('label');
    if (!label || label.querySelector(':scope > .field-help')) return;
    const help = document.createElement('small');
    help.className = 'field-help';
    help.textContent = text;
    label.append(help);
  }
  function addProfileHelp(root) {
    root.querySelectorAll('[data-key]').forEach((input) => {
      const key = input.dataset.key,
        part = key.slice(key.indexOf('.') + 1);
      addFieldHelp(input, specificFieldHelp[key] || commonFieldHelp[part]);
    });
  }
  function addInboundHelp() {
    document
      .querySelectorAll('#inboundList [data-field]:not([data-field=target])')
      .forEach((input) =>
        addFieldHelp(input, inboundHelp[input.dataset.field]),
      );
  }
  function addPatternHelp() {
    for (const [id, text] of Object.entries(patternHelp))
      addFieldHelp($(id), text);
  }
  function fillEditFields(p) {
    const f = $('editFields'),
      defs = [];
    f.classList.remove('vless-editor', 'hy2-editor', 'mieru-editor');
    const legacy = p.vless || p.trojan;
    if (
      ['mkcp', 'kcp'].includes(legacy?.network) &&
      legacy?.extra?.headerType &&
      !legacy.extra.kcp_header_type
    ) {
      legacy.extra.kcp_header_type = legacy.extra.headerType;
      delete legacy.extra.headerType;
    }
    const add = (key, label, type = 'text', options = null) =>
      defs.push({ key, label, type, options });
    const bool = [
      ['', 'По умолчанию / нет'],
      ['true', 'Да'],
      ['false', 'Нет'],
    ];
    const fingerprints = [
      ['', 'Без uTLS'],
      ['chrome', 'Chrome'],
      ['firefox', 'Firefox'],
      ['safari', 'Safari'],
      ['edge', 'Edge'],
      ['ios', 'iOS'],
      ['android', 'Android'],
      ['360', '360'],
      ['qq', 'QQ'],
      ['random', 'Random'],
      ['randomized', 'Randomized'],
      ['chrome_psk', 'Chrome PSK (совместимость)'],
      ['chrome_psk_shuffle', 'Chrome PSK Shuffle (совместимость)'],
      [
        'chrome_padding_psk_shuffle',
        'Chrome Padding PSK Shuffle (совместимость)',
      ],
      ['chrome_pq', 'Chrome PQ (совместимость)'],
      ['chrome_pq_psk', 'Chrome PQ PSK (совместимость)'],
    ];
    if (p.vmess) {
      const x = 'vmess.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'uuid', 'UUID');
      add(x + 'alterId', 'Alter ID', 'number');
      add(x + 'cipher', 'VMess encryption', 'select', [
        ['auto', 'auto (AES-128-GCM)'],
        ['aes-128-gcm', 'aes-128-gcm'],
        ['chacha20-poly1305', 'chacha20-poly1305'],
        ['none', 'none'],
      ]);
      add(x + 'security', 'TLS', 'select', [
        ['none', 'None'],
        ['tls', 'TLS'],
      ]);
      add(x + 'sni', 'SNI');
      add(x + 'fingerprint', 'uTLS fingerprint', 'select', fingerprints);
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Skip certificate verification', 'select', bool);
      add(x + 'network', 'Transport', 'select', [
        ['tcp', 'TCP'],
        ['ws', 'WebSocket'],
        ['grpc', 'gRPC'],
        ['httpupgrade', 'HTTPUpgrade'],
      ]);
      add(x + 'host', 'Host');
      add(x + 'path', 'Path');
      add(x + 'serviceName', 'gRPC service name');
    }
    if (p.vless) {
      add('vless.server', 'Server');
      add('vless.port', 'Port', 'number');
      add('vless.uuid', 'UUID');
      add('vless.extra.encryption', 'Encryption');
      add('vless.flow', 'Flow', 'select', [
        ['', 'None'],
        ['xtls-rprx-vision', 'xtls-rprx-vision'],
      ]);
      add('vless.security', 'Security', 'select', [
        ['none', 'None'],
        ['tls', 'TLS'],
        ['reality', 'REALITY'],
      ]);
      add('vless.sni', 'SNI');
      add(
        'vless.fingerprint',
        'uTLS fingerprint',
        'select',
        fingerprints.map(([a, b]) => [a, a || 'None']),
      );
      add('vless.publicKey', 'Public Key');
      add('vless.shortId', 'Short ID');
      add(
        'vless.extra.support-x25519mlkem768',
        'Support X25519MLKEM768',
        'select',
        [
          ['', 'Default (off)'],
          ['true', 'On'],
          ['false', 'Off'],
        ],
      );
      add('vless.alpn', 'ALPN');
      add('vless.insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add('vless.network', 'Transport', 'select', [
        ['tcp', 'TCP'],
        ['ws', 'WS'],
        ['grpc', 'gRPC'],
        ['http', 'HTTP'],
        ['h2', 'HTTP/2 (h2)'],
        ['httpupgrade', 'HTTPUPGRADE'],
        ['xhttp', 'XHTTP'],
        ['mkcp', 'mKCP'],
      ]);
      add('vless.host', 'Host');
      add('vless.path', 'Path');
      add('vless.serviceName', 'Service Name');
      add('vless.mode', 'XHTTP mode', 'select', [
        ['', 'Default'],
        ['auto', 'auto'],
        ['packet-up', 'packet-up'],
        ['stream-up', 'stream-up'],
        ['stream-one', 'stream-one'],
      ]);
      add('vless.extra.xhttp_extra', 'XHTTP extra JSON', 'textarea');
      add('vless.extra.kcp_seed', 'mKCP Seed', 'password');
      add('vless.extra.kcp_header_type', 'mKCP Header', 'select', [
        ['', 'Default (none)'],
        ['none', 'none'],
        ['srtp', 'srtp'],
        ['utp', 'utp'],
        ['wechat-video', 'wechat-video'],
        ['dtls', 'dtls'],
        ['wireguard', 'wireguard'],
      ]);
      for (const [k, l] of [
        ['kcp_mtu', 'mKCP MTU'],
        ['kcp_tti', 'mKCP TTI (ms)'],
        ['kcp_uplink', 'Upload Capacity (MB/s)'],
        ['kcp_downlink', 'Download Capacity (MB/s)'],
        ['kcp_read_buffer', 'Read Buffer (MiB)'],
        ['kcp_write_buffer', 'Write Buffer (MiB)'],
      ])
        add('vless.extra.' + k, l);
      add('vless.extra.kcp_congestion', 'Congestion', 'select', [
        ['', 'Default (off)'],
        ['false', 'Off'],
        ['true', 'On'],
      ]);
    }
    if (p.trojan) {
      const x = 'trojan.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'password', 'Password', 'password');
      add(x + 'security', 'Security', 'select', [
        ['none', 'None'],
        ['tls', 'TLS'],
        ['reality', 'REALITY'],
      ]);
      add(x + 'sni', 'SNI');
      add(
        x + 'fingerprint',
        'uTLS fingerprint',
        'select',
        fingerprints.map(([a]) => [a, a || 'None']),
      );
      add(x + 'publicKey', 'Public Key');
      add(x + 'shortId', 'Short ID');
      add(
        x + 'extra.support-x25519mlkem768',
        'Support X25519MLKEM768',
        'select',
        [
          ['', 'Default (off)'],
          ['true', 'On'],
          ['false', 'Off'],
        ],
      );
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add(x + 'network', 'Transport', 'select', [
        ['tcp', 'TCP'],
        ['ws', 'WS'],
        ['grpc', 'gRPC'],
        ['http', 'HTTP'],
        ['h2', 'HTTP/2 (h2)'],
        ['httpupgrade', 'HTTPUPGRADE'],
        ['xhttp', 'XHTTP'],
        ['mkcp', 'mKCP'],
      ]);
      add(x + 'host', 'Host');
      add(x + 'path', 'Path');
      add(x + 'serviceName', 'Service Name');
      add(x + 'mode', 'XHTTP mode', 'select', [
        ['', 'Default'],
        ['auto', 'auto'],
        ['packet-up', 'packet-up'],
        ['stream-up', 'stream-up'],
        ['stream-one', 'stream-one'],
      ]);
      add(x + 'extra.xhttp_extra', 'XHTTP extra JSON', 'textarea');
      add(x + 'extra.kcp_seed', 'mKCP Seed', 'password');
      add(x + 'extra.kcp_header_type', 'mKCP Header', 'select', [
        ['', 'Default (none)'],
        ['none', 'none'],
        ['srtp', 'srtp'],
        ['utp', 'utp'],
        ['wechat-video', 'wechat-video'],
        ['dtls', 'dtls'],
        ['wireguard', 'wireguard'],
      ]);
      for (const [k, l] of [
        ['kcp_mtu', 'mKCP MTU'],
        ['kcp_tti', 'mKCP TTI (ms)'],
        ['kcp_uplink', 'Upload Capacity (MB/s)'],
        ['kcp_downlink', 'Download Capacity (MB/s)'],
        ['kcp_read_buffer', 'Read Buffer (MiB)'],
        ['kcp_write_buffer', 'Write Buffer (MiB)'],
      ])
        add(x + 'extra.' + k, l);
      add(x + 'extra.kcp_congestion', 'Congestion', 'select', [
        ['', 'Default (off)'],
        ['false', 'Off'],
        ['true', 'On'],
      ]);
    }
    if (p.anytls) {
      const x = 'anytls.';
      add(x + 'server', 'Сервер');
      add(x + 'port', 'Порт', 'number');
      add(x + 'password', 'Пароль', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'fingerprint', 'uTLS fingerprint', 'select', fingerprints);
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Отключить проверку сертификата', 'select', bool);
      add(
        x + 'idleSessionCheckInterval',
        'Проверка неактивных сессий (например 30s)',
      );
      add(
        x + 'idleSessionTimeout',
        'Тайм-аут неактивной сессии (например 30s)',
      );
      add(x + 'minIdleSession', 'Мин. неактивных сессий', 'number');
      add(x + 'clientMetadata', 'Client metadata');
    }
    if (p.tuic) {
      const x = 'tuic.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'uuid', 'UUID');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'congestionControl', 'Congestion Control', 'select', [
        ['', 'Default (cubic)'],
        ['cubic', 'CUBIC'],
        ['new_reno', 'New Reno'],
        ['bbr', 'BBR'],
      ]);
      add(x + 'udpRelayMode', 'UDP Relay Mode', 'select', [
        ['', 'Default (native)'],
        ['native', 'Native'],
        ['quic', 'QUIC'],
      ]);
      add(x + 'zeroRttHandshake', '0-RTT Handshake', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'idleTimeout', 'Idle Timeout');
      add(x + 'heartbeat', 'Heartbeat');
    }
    if (p.hysteria2) {
      const x = 'hysteria2.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'alpn', 'ALPN');
      add(x + 'fingerprint', 'uTLS fingerprint');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add(x + 'ports', 'Server Ports');
      add(x + 'hopInterval', 'Hop Interval');
      add(x + 'hopIntervalMax', 'Максимальный интервал смены портов');
      add(x + 'idleTimeout', 'Тайм-аут простоя');
      add(x + 'keepAlivePeriod', 'Интервал поддержания соединения');
      add(x + 'upMbps', 'Upload (Mbps)', 'number');
      add(x + 'downMbps', 'Download (Mbps)', 'number');
      add(x + 'bbrProfile', 'BBR Profile', 'select', [
        ['', 'Default'],
        ['standard', 'Standard'],
        ['conservative', 'Conservative'],
        ['aggressive', 'Aggressive'],
      ]);
      add(x + 'obfs', 'Obfuscation Type', 'select', [
        ['', 'None'],
        ['salamander', 'Salamander'],
        ['gecko', 'Gecko'],
      ]);
      add(x + 'obfsPassword', 'Obfuscation Password', 'password');
      add(x + 'geckoMinPacketSize', 'Min Packet Size', 'number');
      add(x + 'geckoMaxPacketSize', 'Max Packet Size', 'number');
    }
    if (p.mieru) {
      add('mieru.server', 'Server');
      add('mieru.username', 'Username');
      add('mieru.password', 'Password', 'password');
      add('mieru.profile', 'Profile Name');
      add('mieru.mtu', 'MTU', 'number');
      add('mieru.multiplexing', 'Multiplexing', 'select', [
        ['', 'Default'],
        ['MULTIPLEXING_OFF', 'Off'],
        ['MULTIPLEXING_LOW', 'Low'],
        ['MULTIPLEXING_MIDDLE', 'Middle'],
        ['MULTIPLEXING_HIGH', 'High'],
      ]);
      add('mieru.handshakeMode', 'Handshake Mode', 'select', [
        ['', 'Default'],
        ['HANDSHAKE_STANDARD', 'Standard (1-RTT)'],
        ['HANDSHAKE_NO_WAIT', 'No wait (0-RTT)'],
      ]);
    }
    if (p.naive) {
      const x = 'naive.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'username', 'Username');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'certificate', 'CA Certificate (PEM)', 'textarea');
      add(x + 'certificatePath', 'CA Certificate Path');
      add(x + 'insecureConcurrency', 'Insecure Concurrency', 'number');
      add(x + 'quicCongestionControl', 'QUIC Congestion Control', 'select', [
        ['', 'Default'],
        ['bbr', 'BBR'],
        ['bbr2', 'BBR2'],
        ['cubic', 'CUBIC'],
        ['reno', 'Reno'],
      ]);
      add(x + 'extraHeadersText', 'Extra Headers', 'textarea');
      add(x + 'quic', 'QUIC / HTTP/3', 'select', [
        ['false', 'Off (HTTP/2)'],
        ['true', 'On (HTTP/3)'],
      ]);
      add(x + 'udpOverTcp', 'UDP over TCP', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'extra.ech', 'ECH Config', 'textarea');
    }
    if (p.trusttunnel) {
      const x = 'trusttunnel.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'username', 'Username');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'certificate', 'CA Certificate (PEM)', 'textarea');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add(x + 'antiDpi', 'TLS Fragment (Anti-DPI)', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'healthCheck', 'Health Check', 'select', [
        ['true', 'On (default)'],
        ['false', 'Off'],
      ]);
      add(x + 'quic', 'QUIC / HTTP/3', 'select', [
        ['false', 'Off (HTTP/2)'],
        ['true', 'On (HTTP/3)'],
      ]);
      add(x + 'congestionController', 'QUIC Congestion Control', 'select', [
        ['', 'Default'],
        ['bbr', 'BBR'],
        ['cubic', 'CUBIC'],
        ['reno', 'Reno'],
      ]);
      add(x + 'cwnd', 'QUIC CWND', 'number');
      add(
        x + 'disablePathMtuDiscovery',
        'Disable Path MTU Discovery',
        'select',
        [
          ['false', 'Off'],
          ['true', 'On'],
        ],
      );
      add(x + 'multiplexEnabled', 'Multiplex', 'select', [
        ['false', 'Default / off'],
        ['true', 'On'],
      ]);
      add(x + 'multiplexMaxConnections', 'Multiplex max connections', 'number');
      add(x + 'multiplexMinStreams', 'Multiplex min streams', 'number');
      add(x + 'multiplexMaxStreams', 'Multiplex max streams', 'number');
    }
    const get = (obj, path) => path.split('.').reduce((o, k) => o?.[k], obj);
    f.innerHTML = defs
      .map((d) => {
        const raw = get(p, d.key);
        const v =
          d.key === 'mieru.mtu' && raw === 0
            ? ''
            : d.key === 'naive.extraHeadersText'
              ? Object.entries(p.naive.extraHeaders || {})
                  .map(([k, v]) => k + ': ' + v)
                  .join('\n')
              : d.key === 'trusttunnel.healthCheck'
                ? raw === false
                  ? 'false'
                  : 'true'
                : [
                      'naive.udpOverTcp',
                      'naive.quic',
                      'trusttunnel.quic',
                      'trusttunnel.antiDpi',
                      'trusttunnel.disablePathMtuDiscovery',
                      'trusttunnel.multiplexEnabled',
                      'tuic.insecure',
                      'tuic.zeroRttHandshake',
                    ].includes(d.key)
                  ? raw === true
                    ? 'true'
                    : 'false'
                  : raw;
        if (d.type === 'select' || d.type === 'binding') {
          let options =
            d.type === 'binding'
              ? (p.mieru.bindings || []).map((b, i) => [
                  String(i),
                  `${b.protocol} · ${b.port}`,
                ])
              : d.options;
          options = options.map((x) =>
            Array.isArray(x) ? x : [x, x || 'По умолчанию'],
          );
          const selected =
            d.key.endsWith('.support-x25519mlkem768') && v === '1'
              ? 'true'
              : d.key.endsWith('.support-x25519mlkem768') && v === '0'
                ? 'false'
                : (d.key === 'mieru.multiplexing' &&
                      v === 'MULTIPLEXING_DEFAULT') ||
                    (d.key === 'mieru.handshakeMode' &&
                      v === 'HANDSHAKE_DEFAULT')
                  ? ''
                  : String(v ?? '');
          if (selected && !options.some((x) => x[0] === selected))
            options.unshift([
              selected,
              selected +
                (d.key.startsWith('mieru.')
                  ? ' (unknown)'
                  : ' (неизвестное значение)'),
            ]);
          return `<label>${esc(d.label)}<select data-key="${d.key}">${options.map(([a, b]) => `<option value="${esc(a)}" ${a === selected ? 'selected' : ''}>${esc(b)}</option>`).join('')}</select></label>`;
        }
        if (d.type === 'textarea')
          return `<label>${esc(d.label)}<textarea data-key="${d.key}" rows="3">${esc(v ?? '')}</textarea></label>`;
        return `<label>${esc(d.label)}<input data-key="${d.key}" type="${d.type}" value="${esc(v ?? '')}"></label>`;
      })
      .join('');
    decoratePasswordInputs(f);
    f.querySelectorAll('[data-key]').forEach((input) =>
      input.addEventListener('change', () => {
        if (input.dataset.key === 'naive.extraHeadersText') {
          const headers = {};
          let problem = '';
          for (const line of input.value.split('\n')) {
            if (!line.trim()) continue;
            const i = line.indexOf(':');
            const key = line.slice(0, i).trim();
            if (
              i < 1 ||
              !/^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/.test(key) ||
              /[\r\n]/.test(line)
            ) {
              problem = 'Одна строка: Header: value';
              break;
            }
            headers[key] = line.slice(i + 1).trim();
          }
          input.setCustomValidity(problem);
          if (!problem) p.naive.extraHeaders = headers;
          return;
        }
        const path = input.dataset.key.split('.');
        let obj = p;
        for (let i = 0; i < path.length - 1; i++) {
          if (!obj[path[i]]) obj[path[i]] = {};
          obj = obj[path[i]];
        }
        let v = input.value;
        if (
          input.type === 'number' ||
          input.dataset.key === 'mieru.activeBinding'
        )
          v = v === '' ? 0 : Number(v);
        if (
          [
            'vmess.insecure',
            'vless.insecure',
            'hysteria2.insecure',
            'naive.quic',
            'naive.udpOverTcp',
            'trojan.insecure',
            'anytls.insecure',
            'trusttunnel.quic',
            'trusttunnel.insecure',
            'trusttunnel.antiDpi',
            'trusttunnel.healthCheck',
            'trusttunnel.disablePathMtuDiscovery',
            'trusttunnel.multiplexEnabled',
            'tuic.insecure',
            'tuic.zeroRttHandshake',
          ].includes(input.dataset.key)
        )
          v = v === 'true';
        obj[path[path.length - 1]] = v;
        if (p.vmess && input.dataset.key === 'vmess.network')
          updateVMessTransport(p);
        if (
          (p.vless || p.trojan) &&
          /^(vless|trojan)\.(network|flow|security|fingerprint|publicKey)$/.test(
            input.dataset.key,
          )
        )
          updateVlessFields(p);
        if (p.hysteria2 && input.dataset.key === 'hysteria2.obfs')
          updateHysteriaFields(p);
        if (
          (p.naive || p.trusttunnel) &&
          /^(naive|trusttunnel)\.(quic|antiDpi)$/.test(input.dataset.key)
        )
          updateProxyFields(p);
      }),
    );
    f.querySelectorAll('[data-key$=".alpn"]').forEach(setupALPN);
    // Immediate syntax checks supplement server-side validation.
    f.querySelectorAll('[data-key$=".server"]').forEach((input) => {
      const check = () => {
        const v = input.value;
        const invalid =
          !v ||
          v !== v.trim() ||
          /[^a-zA-Z0-9.:-]/.test(v) ||
          v.includes('://') ||
          v.includes('..') ||
          v.length > 253;
        input.setCustomValidity(
          invalid
            ? 'Укажите IPv4, IPv6 или ASCII DNS-имя (IDN в формате punycode) без порта и пути.'
            : '',
        );
      };
      input.required = true;
      input.addEventListener('input', check);
      check();
    });
    f.querySelectorAll('[data-key$=".port"]').forEach((input) => {
      input.min = '1';
      input.max = '65535';
      input.step = '1';
      input.required = true;
    });
    const uuid = f.querySelector(
      '[data-key="vless.uuid"], [data-key="vmess.uuid"], [data-key="tuic.uuid"]',
    );
    if (uuid) {
      uuid.required = true;
      uuid.pattern =
        '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}';
      uuid.title = 'UUID: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx';
    }
    for (const k of [
      'tuic.password',
      'trojan.password',
      'anytls.password',
      'hysteria2.password',
      'mieru.username',
      'mieru.password',
      'trusttunnel.username',
      'trusttunnel.password',
    ]) {
      const el = f.querySelector(`[data-key="${k}"]`);
      if (el) el.required = true;
    }
    for (const [key, min, max] of [
      ['kcp_mtu', 576, 1460],
      ['kcp_tti', 10, 100],
      ['kcp_uplink', 1, 1000],
      ['kcp_downlink', 1, 1000],
      ['kcp_read_buffer', 1, 32],
      ['kcp_write_buffer', 1, 32],
    ]) {
      const el = f.querySelector(`[data-key$=".extra.${key}"]`);
      if (el) {
        el.inputMode = 'numeric';
        el.pattern = '[0-9]*';
        el.title = `Пусто или целое число ${min}–${max}`;
        el.addEventListener('input', () => {
          const v = el.value.trim(),
            n = Number(v);
          el.setCustomValidity(
            !v || (/^[0-9]+$/.test(v) && n >= min && n <= max) ? '' : el.title,
          );
        });
      }
    }
    const mtu = f.querySelector('[data-key="mieru.mtu"]');
    if (mtu) {
      mtu.min = '1280';
      mtu.max = '1400';
      mtu.step = '1';
    }
    for (const k of [
      'naive.insecureConcurrency',
      'hysteria2.upMbps',
      'hysteria2.downMbps',
      'hysteria2.geckoMinPacketSize',
      'hysteria2.geckoMaxPacketSize',
      'anytls.minIdleSession',
      'trusttunnel.cwnd',
      'trusttunnel.multiplexMaxConnections',
      'trusttunnel.multiplexMinStreams',
      'trusttunnel.multiplexMaxStreams',
    ]) {
      const el = f.querySelector(`[data-key="${k}"]`);
      if (el) {
        el.min = '0';
        el.step = '1';
      }
    }
    if (p.vmess) updateVMessTransport(p);
    if (p.vless || p.trojan) groupVlessFields(p);
    if (p.naive || p.trusttunnel) groupProxyFields(p);
    if (p.mieru) groupMieruFields(p);
    if (p.tuic) groupTUICFields(p);
    if (p.hysteria2) {
      groupHysteriaFields(p);
      updateHysteriaFields(p);
    }
    if (p.vless || p.trojan) updateVlessFields(p);
    if (p.naive || p.trusttunnel) updateProxyFields(p);
    addProfileHelp(f);
    $('editExtras').innerHTML = p.vmess
      ? '<p class="hint">VMess: auto использует AES-128-GCM. Укажите TLS и настройки транспорта как на сервере; режим none не заменяет TLS. Поддерживаются ссылки vmess:// в формате Base64 JSON v2.</p>'
      : p.vless || p.trojan
        ? '<div class="vless-hint hint" id="vlessTransportHint"></div><div class="profile-warning-list hidden" id="vlessFlowWarning" role="status" aria-live="polite"></div>'
        : p.mieru
          ? `<div class="binding-section"><h2>Transport &amp; Ports</h2><p class="hint">Все указанные порты и диапазоны выбранного транспорта передаются ядру. Они должны совпадать с настройками сервера.</p><label>Transport<select id="mieruTransport"><option value="TCP">TCP</option><option value="UDP">UDP</option></select></label><p class="hint" id="mieruLegacyWarning"></p><div id="mieruBindings"></div><button type="button" class="small ghost" id="addMieruBinding">＋ Добавить порт или диапазон</button></div><div class="pattern-section"><h2>Traffic pattern</h2><p class="hint">Mieru 3.41.0: клиент и сервер могут задавать traffic pattern независимо. Low entropy требует поддержки на принимающей стороне. Пустой Base64 — настройки ядра по умолчанию, а не гарантия отключения функций.</p><label>Base64 protobuf<textarea id="patternRaw" rows="2">${esc(p.mieru.trafficPattern || '')}</textarea></label><button type="button" class="small ghost" id="patternDecode">Разобрать и редактировать</button><p id="patternMessage" class="hint"></p><div id="patternFields" class="grid2"></div></div>`
          : p.naive
            ? '<p class="hint">UDP over TCP использует UoT v2 и требует поддержки серверной стороны. Без UoT Naive передаёт только TCP. Эта настройка сохраняется в панели и не входит в обычную Naive-ссылку.</p>'
            : p.trusttunnel
              ? '<p class="hint">Параметры ссылки DNS upstreams, TLS profile и client random хранятся для экспорта, но это ядро не применяет их к outbound.</p>'
              : '';
    if (p.vless || p.trojan) updateVlessFields(p);
    if (p.mieru) {
      $('editFields').insertBefore(
        $('editExtras').querySelector('.binding-section'),
        $('editFields').querySelectorAll('.mieru-section')[1],
      );
      renderMieruBindings(p);
      $('mieruTransport').onchange = (e) => {
        const m = p.mieru,
          protocol = e.target.value;
        let i = m.bindings.findIndex((b) => b.protocol === protocol);
        if (i < 0) {
          m.bindings.push({ protocol, port: '' });
          i = m.bindings.length - 1;
        }
        m.activeBinding = i;
        renderMieruBindings(p);
      };
      $('addMieruBinding').onclick = () => {
        const m = p.mieru;
        m.bindings.push({
          protocol: m.bindings[m.activeBinding]?.protocol || 'TCP',
          port: '',
        });
        renderMieruBindings(p);
      };
      $('patternDecode').onclick = loadPattern;
      $('patternRaw').oninput = () => {
        patternGeneration++;
        patternReady = false;
        patternDirty = false;
        $('patternFields').innerHTML = '';
        $('patternMessage').textContent =
          'Нажмите «Разобрать и редактировать», чтобы изменить отдельные поля.';
      };
      loadPattern();
    }
  }
  function groupTUICFields(p) {
    const root = $('editFields');
    root.classList.add('hy2-editor');
    const section = (title, keys, hint) => {
      const box = document.createElement('section');
      box.className = 'hy2-section';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const key of keys) {
        const el = root.querySelector(`[data-key="tuic.${key}"]`);
        if (el) grid.append(el.closest('label'));
      }
      if (hint) {
        const t = document.createElement('p');
        t.className = 'hint';
        t.textContent = hint;
        box.append(t);
      }
      root.append(box);
    };
    section('Connection', ['server', 'port', 'uuid', 'password']);
    section(
      'TLS',
      ['sni', 'alpn', 'fingerprint', 'insecure'],
      'ALPN должен совпадать с настройками сервера; можно выбрать несколько значений в нужном порядке.',
    );
    section('Transport', ['congestionControl', 'udpRelayMode']);
    section(
      'Advanced',
      ['zeroRttHandshake', 'idleTimeout', 'heartbeat'],
      'Время указывайте с единицей, например 15s. 0-RTT может быть уязвим к повтору данных и требует поддержки сервером.',
    );
  }
  function groupMieruFields(p) {
    const root = $('editFields');
    root.classList.add('mieru-editor');
    const section = (title, keys) => {
      const box = document.createElement('section');
      box.className = 'mieru-section';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const key of keys) {
        const field = root.querySelector(`[data-key="mieru.${key}"]`);
        if (field) grid.append(field.closest('label'));
      }
      root.append(box);
    };
    section('Connection', ['server', 'username', 'password']);
    section('Advanced', ['profile', 'mtu', 'multiplexing', 'handshakeMode']);
  }
  function groupProxyFields(p) {
    const kind = p.naive ? 'naive' : 'trusttunnel',
      root = $('editFields');
    root.classList.add('hy2-editor');
    const section = (title, keys, hint) => {
      const box = document.createElement('section');
      box.className = 'hy2-section';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const key of keys) {
        const el = root.querySelector(`[data-key="${kind}.${key}"]`);
        if (el) grid.append(el.closest('label'));
      }
      if (hint) {
        const t = document.createElement('p');
        t.className = 'hint';
        t.textContent = hint;
        box.append(t);
      }
      root.append(box);
    };
    section('Connection', ['server', 'port', 'username', 'password']);
    section('TLS', [
      'sni',
      'certificate',
      ...(p.naive ? ['certificatePath'] : ['insecure']),
    ]);
    if (p.naive)
      section(
        'Advanced',
        [
          'insecureConcurrency',
          'quic',
          'quicCongestionControl',
          'udpOverTcp',
          'extraHeadersText',
          'extra.ech',
        ],
        'Extra Headers: одна строка Header: value. UDP over TCP v2 требует поддержки сервером.',
      );
    else
      section(
        'Advanced',
        [
          'antiDpi',
          'healthCheck',
          'quic',
          'congestionController',
          'cwnd',
          'disablePathMtuDiscovery',
          'multiplexEnabled',
          'multiplexMaxConnections',
          'multiplexMinStreams',
          'multiplexMaxStreams',
        ],
        'TLS Fragment применяется только при HTTP/2 (TCP), не при QUIC. CWND и Path MTU применяются только при QUIC. Параметры Multiplex применяются при его включении; 0 — настройка ядра по умолчанию.',
      );
  }
  function updateProxyFields(p) {
    const kind = p.naive ? 'naive' : 'trusttunnel',
      v = p[kind];
    const el = $('editFields').querySelector(
      `[data-key="${kind}.${p.naive ? 'quicCongestionControl' : 'congestionController'}"]`,
    );
    if (el) el.closest('label').classList.toggle('hidden', !v.quic);
  }
  function groupHysteriaFields(p) {
    const root = $('editFields');
    root.classList.add('hy2-editor');
    const section = (title, keys, hint) => {
      const box = document.createElement('section');
      box.className = 'hy2-section';
      const h = document.createElement('h3');
      h.textContent = title;
      box.append(h);
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(grid);
      for (const key of keys) {
        const field = root.querySelector(`[data-key="hysteria2.${key}"]`);
        if (field) grid.append(field.closest('label'));
      }
      if (hint) {
        const text = document.createElement('p');
        text.className = 'hint';
        text.textContent = hint;
        box.append(text);
      }
      root.append(box);
    };
    section('Connection', ['server', 'port', 'password']);
    section(
      'TLS',
      ['sni', 'alpn', 'fingerprint', 'insecure'],
      'Hysteria2 использует TLS; отключение проверки сертификата снижает безопасность.',
    );
    section(
      'Port Hopping',
      ['ports', 'hopInterval', 'hopIntervalMax'],
      'Укажите порты и диапазоны через запятую, например 1000-2000,3000-4000. Если заполнено, поле Port не используется.',
    );
    section(
      'Bandwidth Limits',
      ['upMbps', 'downMbps', 'bbrProfile'],
      'Upload и Download влияют на алгоритм в разных направлениях. Upload — от клиента к серверу: пусто или 0 означает BBR независимо от Download; указанная скорость может включить Brutal. Download передаётся серверу и влияет на отправку от сервера к клиенту: без скорости обычно используется BBR, с заданной — Brutal. Сервер может переопределить выбор, ограничить скорость или отклонить подключение. BBR измеряет канал сам; BBR Profile действует только при BBR (Default — Standard).',
    );
    section(
      'Obfuscation',
      ['obfs', 'obfsPassword', 'geckoMinPacketSize', 'geckoMaxPacketSize'],
      'Параметры Gecko должны соответствовать серверу. 0 или пусто — значения ядра: min 512, max 1200. Размеры Gecko могут входить в ссылку; BBR Profile сохраняется только в профиле панели.',
    );
    const advanced = document.createElement('details');
    advanced.className = 'hy2-section hy2-advanced';
    const summary = document.createElement('summary');
    summary.textContent = 'Дополнительно';
    const grid = document.createElement('div');
    grid.className = 'grid2';
    advanced.append(summary, grid);
    for (const key of ['idleTimeout', 'keepAlivePeriod']) {
      const field = root.querySelector(`[data-key="hysteria2.${key}"]`);
      if (field) grid.append(field.closest('label'));
    }
    root.append(advanced);
  }
  function updateHysteriaFields(p) {
    const obfs = p.hysteria2.obfs || '';
    for (const key of [
      'obfsPassword',
      'geckoMinPacketSize',
      'geckoMaxPacketSize',
    ]) {
      const field = $('editFields').querySelector(
        `[data-key="hysteria2.${key}"]`,
      );
      if (field)
        field
          .closest('label')
          .classList.toggle(
            'hidden',
            key === 'obfsPassword' ? !obfs : obfs !== 'gecko',
          );
    }
  }
  function groupVlessFields(p) {
    const kind = p.vless ? 'vless' : 'trojan';
    const root = $('editFields');
    root.classList.add('vless-editor');
    const section = (title, keys) => {
      const box = document.createElement('section');
      box.className = 'vless-section';
      const h = document.createElement('h3');
      h.textContent = title;
      box.append(h);
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(grid);
      for (const key of keys) {
        const field = root.querySelector(`[data-key="${kind}.${key}"]`);
        if (field) grid.append(field.closest('label'));
      }
      root.append(box);
      return box;
    };
    const connection = section(
      'Connection',
      p.vless
        ? ['server', 'port', 'uuid', 'flow', 'extra.encryption']
        : ['server', 'port', 'password'],
    );
    if (p.vless) {
      const hint = document.createElement('p');
      hint.className = 'hint';
      hint.textContent =
        'Encryption: пусто или none — выключено. Вставьте клиентское значение encryption с сервера целиком; не путайте с серверным decryption. Совместимость TLS, Vision, UDP и нестандартных режимов зависит от сервера и отдельно не проверена. 0-RTT может допускать повтор данных.';
      connection.append(hint);
    }
    const tls = section('TLS', [
      'security',
      'sni',
      'fingerprint',
      'insecure',
      'alpn',
    ]);
    const reality = document.createElement('div');
    reality.className = 'vless-reality';
    reality.id = 'vlessRealityBlock';
    reality.innerHTML = '<h3>REALITY</h3><div class="grid2"></div>';
    for (const key of [
      'publicKey',
      'shortId',
      'extra.support-x25519mlkem768',
    ]) {
      const field = root.querySelector(`[data-key="${kind}.${key}"]`);
      if (field) reality.querySelector('.grid2').append(field.closest('label'));
    }
    tls.append(reality);
    const trans = section('Transport', [
      'network',
      'host',
      'path',
      'serviceName',
      'mode',
      'extra.xhttp_extra',
      'extra.kcp_seed',
      'extra.kcp_header_type',
      'extra.kcp_mtu',
      'extra.kcp_tti',
      'extra.kcp_uplink',
      'extra.kcp_downlink',
      'extra.kcp_read_buffer',
      'extra.kcp_write_buffer',
      'extra.kcp_congestion',
    ]);
    const select = trans.querySelector(`[data-key="${kind}.network"]`);
    const label = select.closest('label');
    label.classList.add('vless-native-transport');
    const tabs = document.createElement('div');
    tabs.className = 'transport-tabs';
    tabs.setAttribute('role', 'group');
    tabs.setAttribute('aria-label', 'Transport');
    for (const opt of select.options) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.textContent = opt.textContent;
      btn.dataset.transport = opt.value;
      btn.onclick = () => {
        select.value = opt.value;
        select.dispatchEvent(new Event('change', { bubbles: true }));
      };
      tabs.append(btn);
    }
    trans.insertBefore(tabs, trans.querySelector('.grid2'));
  }
  function updateVMessTransport(p) {
    const network = p.vmess.network || 'tcp';
    for (const [key, show] of Object.entries({
      host: network === 'ws' || network === 'httpupgrade',
      path: network === 'ws' || network === 'httpupgrade',
      serviceName: network === 'grpc',
    })) {
      const input = $('editFields').querySelector(`[data-key="vmess.${key}"]`);
      if (input) input.closest('label').classList.toggle('hidden', !show);
    }
  }
  function updateVlessFields(p) {
    const kind = p.vless ? 'vless' : 'trojan',
      v = p[kind];
    const network = v.network || 'tcp';
    const visible = {
      'vless.host': ['ws', 'http', 'h2', 'httpupgrade', 'xhttp'],
      'vless.path': ['ws', 'http', 'h2', 'httpupgrade', 'xhttp'],
      'vless.serviceName': ['grpc'],
      'vless.mode': ['xhttp'],
      'vless.extra.xhttp_extra': ['xhttp'],
      ...Object.fromEntries(
        [
          'kcp_seed',
          'kcp_header_type',
          'kcp_mtu',
          'kcp_tti',
          'kcp_uplink',
          'kcp_downlink',
          'kcp_read_buffer',
          'kcp_write_buffer',
          'kcp_congestion',
        ].map((k) => ['vless.extra.' + k, ['mkcp']]),
      ),
    };
    for (const [key, networks] of Object.entries(visible)) {
      const input = $('editFields').querySelector(
        `[data-key="${key.replace('vless.', kind + '.')}"]`,
      );
      if (input) {
        input
          .closest('label')
          .classList.toggle('hidden', !networks.includes(network));
        if (key.includes('.extra.kcp_'))
          input.disabled = !networks.includes(network);
      }
    }
    if (p.vless || p.trojan) {
      const security = v.security || (p.trojan ? 'tls' : 'none');
      $('vlessRealityBlock')?.classList.toggle(
        'hidden',
        security !== 'reality',
      );
      for (const key of [
        'sni',
        'fingerprint',
        'insecure',
        'alpn',
        'publicKey',
        'shortId',
      ]) {
        const el = $('editFields').querySelector(`[data-key="${kind}.${key}"]`);
        if (el)
          el.closest('label').classList.toggle(
            'hidden',
            security === 'none' ||
              (['publicKey', 'shortId'].includes(key) &&
                security !== 'reality'),
          );
      }
      document.querySelectorAll('.transport-tabs button').forEach((b) => {
        const active = b.dataset.transport === network;
        b.classList.toggle('active', active);
        b.setAttribute('aria-pressed', String(active));
      });
    }
    const hint = $('vlessTransportHint');
    if (hint)
      hint.textContent =
        network === 'mkcp'
          ? 'mKCP использует UDP. Для современного Xray требуется совместимый mkcp-legacy с Header none; другие Header требуют совпадения с сервером и отдельно не проверены. Seed должен совпадать. REALITY и другие UDP-маски не поддерживаются. Пустые числовые поля — значения ядра по умолчанию. mKCP не заменяет TLS.'
          : 'Показаны настройки выбранного транспорта. Скрытые параметры сохраняются в профиле, но не применяются для другого транспорта.';
    const warn = $('vlessFlowWarning');
    if (warn) {
      const vision = (v.flow || '').startsWith('xtls-rprx-vision');
      let messages = [];
      if (network === 'mkcp' && v.security === 'reality')
        messages.push('mKCP несовместим с REALITY.');
      if (vision && network !== 'tcp')
        messages.push(
          'XTLS Vision обычно используют с TCP; проверьте совместимость транспорта и сервера.',
        );
      if (vision && !['tls', 'reality'].includes(v.security))
        messages.push(
          'XTLS Vision требует совместимой TLS/REALITY-конфигурации.',
        );
      if (p.vless && v.security === 'reality' && !v.fingerprint)
        messages.push(
          'Для REALITY требуется uTLS fingerprint; выберите, например, chrome.',
        );
      if (p.vless && v.security === 'reality' && !v.publicKey)
        messages.push('Для REALITY требуется Public Key.');
      if (v.flow && !['xtls-rprx-vision'].includes(v.flow))
        messages.push(
          'Неизвестный flow сохранён из профиля; совместимость с ядром не гарантирована.',
        );
      warn.replaceChildren(
        ...messages.map((message) => {
          const badge = document.createElement('span');
          badge.className = 'profile-warning-badge';
          badge.textContent = message;
          return badge;
        }),
      );
      warn.classList.toggle('hidden', !messages.length);
    }
  }
  function renderMieruBindings(p) {
    const m = p.mieru;
    if (!Array.isArray(m.bindings)) m.bindings = [];
    if (
      !Number.isInteger(m.activeBinding) ||
      m.activeBinding < 0 ||
      m.activeBinding >= m.bindings.length
    )
      m.activeBinding = 0;
    if (!m.bindings.length) m.bindings.push({ protocol: 'TCP', port: '' });
    const protocol = m.bindings[m.activeBinding].protocol,
      root = $('mieruBindings');
    $('mieruTransport').value = protocol;
    const list = m.bindings
      .map((b, i) => ({ b, i }))
      .filter((x) => x.b.protocol === protocol);
    const other = m.bindings.filter(
      (b) => b.protocol !== protocol && b.port,
    ).length;
    const legacy =
      !m.useAllBindings && list.length > 1
        ? 'После сохранения будут использоваться все порты выбранного транспорта. До сохранения работает только ранее выбранная пара. '
        : '';
    $('mieruLegacyWarning').textContent =
      legacy +
      (other
        ? 'Порты другого транспорта сохранены в профиле, но не используются до переключения транспорта.'
        : '');
    root.innerHTML = list
      .map(
        ({ b, i }, j) =>
          `<div class="binding-row port-row" data-binding="${i}"><label>Port / Range ${j + 1}<input data-binding-field="port" value="${esc(b.port || '')}" placeholder="443 или 2000-2010" autocomplete="off"></label><button type="button" class="small danger binding-remove" ${list.length === 1 ? 'disabled title="Нужен хотя бы один порт"' : ''}>Удалить</button></div>`,
      )
      .join('');
    root.querySelectorAll('.binding-row').forEach((row) => {
      const i = Number(row.dataset.binding);
      row.querySelector('[data-binding-field=port]').oninput = (e) => {
        m.bindings[i].port = e.target.value.trim();
      };
      row.querySelector('.binding-remove').onclick = () => {
        if (list.length <= 1) return;
        m.bindings.splice(i, 1);
        if (m.activeBinding === i)
          m.activeBinding = m.bindings.findIndex(
            (b) => b.protocol === protocol,
          );
        else if (m.activeBinding > i) m.activeBinding--;
        renderMieruBindings(p);
      };
    });
  }
  function validateMieruBindings(m) {
    if (!Array.isArray(m.bindings) || !m.bindings.length)
      return 'Добавьте хотя бы одну пару транспорта и порта.';
    if (
      !Number.isInteger(m.activeBinding) ||
      m.activeBinding < 0 ||
      m.activeBinding >= m.bindings.length
    )
      return 'Выберите активную пару.';
    for (let i = 0; i < m.bindings.length; i++) {
      const b = m.bindings[i],
        match = /^(\d+)(?:-(\d+))?$/.exec(b.port || '');
      if (!['TCP', 'UDP'].includes(b.protocol))
        return `Пара ${i + 1}: выберите TCP или UDP.`;
      if (
        !match ||
        Number(match[1]) < 1 ||
        Number(match[1]) > 65535 ||
        (match[2] &&
          (Number(match[2]) < Number(match[1]) || Number(match[2]) > 65535))
      )
        return `Пара ${i + 1}: укажите порт от 1 до 65535 или диапазон, например 2000-2010.`;
    }
    return '';
  }
  async function loadPattern() {
    const generation = ++patternGeneration,
      raw = $('patternRaw').value.trim();
    patternReady = false;
    patternDirty = false;
    $('patternFields').innerHTML = '';
    $('patternMessage').textContent = 'Разбираем…';
    try {
      const result = await api('/api/traffic-pattern', {
        method: 'POST',
        body: JSON.stringify({ action: 'decode', encoded: raw }),
      });
      if (
        generation !== patternGeneration ||
        !$('patternFields') ||
        $('patternRaw').value.trim() !== raw
      )
        return;
      const p = result.pattern || {},
        tcp = p.tcpFragment || {},
        nonce = p.nonce || {},
        padding = p.padding || {},
        entropy = p.lowEntropy || {};
      const opts = (v, choices) =>
        choices
          .map(
            ([value, label]) =>
              `<option value="${value}" ${String(v ?? '') === value ? 'selected' : ''}>${label}</option>`,
          )
          .join('');
      const tri = [
        ['', 'Default'],
        ['true', 'True'],
        ['false', 'False'],
      ];
      const rotations = [
        ['', 'Default'],
        ['LOW_ENTROPY_MASK_NO_ROTATION', 'No rotation'],
        ...Array.from({ length: 15 }, (_, i) => [
          `LOW_ENTROPY_MASK_ROTATE_RIGHT_${i + 1}`,
          `Right ${i + 1}`,
        ]),
        ...Array.from({ length: 15 }, (_, i) => [
          `LOW_ENTROPY_MASK_ROTATE_LEFT_${i + 1}`,
          `Left ${i + 1}`,
        ]),
      ];
      $('patternFields').innerHTML =
        `<label>Seed (int32)<input id="tpSeed" type="number" min="-2147483648" max="2147483647" value="${esc(p.seed ?? '')}"></label><label>Unlock All<select id="tpUnlock">${opts(p.unlockAll, tri)}</select></label><label>TCP fragmentation<select id="tpFragment">${opts(tcp.enable, tri)}</select></label><label>Max Sleep (ms, 0–100)<input id="tpSleep" type="number" min="0" max="100" value="${esc(tcp.maxSleepMs ?? '')}"></label><label>Fragment Target<select id="tpFragTarget">${opts(
          tcp.target,
          [
            ['', 'Default'],
            ['TCP_FRAGMENT_TARGET_SESSION', 'Session'],
            ['TCP_FRAGMENT_TARGET_FIRST_WRITE', 'First write'],
          ],
        )}</select></label><label>Fragment Min Len (0–1024)<input id="tpFragMin" type="number" min="0" max="1024" value="${esc(tcp.minLen ?? '')}"></label><label>Fragment Max Len (0–1024)<input id="tpFragMax" type="number" min="0" max="1024" value="${esc(tcp.maxLen ?? '')}"></label><label>Max Fragments (0 or 2–16)<input id="tpFragCount" type="number" min="0" max="16" value="${esc(tcp.maxFragments ?? '')}"></label><label>Nonce Type<select id="tpNonce">${opts(
          nonce.type,
          [
            ['', 'Default'],
            ['NONCE_TYPE_RANDOM', 'Random'],
            ['NONCE_TYPE_PRINTABLE', 'Printable'],
            ['NONCE_TYPE_PRINTABLE_SUBSET', 'Printable subset'],
            ['NONCE_TYPE_FIXED', 'Fixed'],
          ],
        )}</select></label><label>Apply to All UDP Packets<select id="tpAllUdp">${opts(nonce.applyToAllUDPPacket, tri)}</select></label><label>Min Length (0–12)<input id="tpMin" type="number" min="0" max="12" value="${esc(nonce.minLen ?? '')}"></label><label>Max Length (0–12)<input id="tpMax" type="number" min="0" max="12" value="${esc(nonce.maxLen ?? '')}"></label><label class="pattern-wide">Fixed Nonce Prefixes (hex)<textarea id="tpHex" rows="3">${esc((nonce.customHexStrings || []).join('\n'))}</textarea></label><label>Max Middle Padding (0–255)<input id="tpPaddingMiddle" type="number" min="0" max="255" value="${esc(padding.maxMiddlePaddingLen ?? '')}"></label><label>Max End Padding (0–255)<input id="tpPaddingEnd" type="number" min="0" max="255" value="${esc(padding.maxEndPaddingLen ?? '')}"></label><label>Low Entropy<select id="tpEntropy">${opts(
          entropy.mode,
          [
            ['', 'Default'],
            ['LOW_ENTROPY_MODE_OFF', 'Off'],
            ['LOW_ENTROPY_MODE_32', '32 bits (×2)'],
            ['LOW_ENTROPY_MODE_40', '40 bits (×1.6)'],
            ['LOW_ENTROPY_MODE_48', '48 bits (×1.34)'],
            ['LOW_ENTROPY_MODE_56', '56 bits (×1.15)'],
          ],
        )}</select></label><label>Mask Rotation<select id="tpRotation">${opts(entropy.maskRotation, rotations)}</select></label><p class="hint pattern-wide">Low entropy увеличивает трафик и нагрузку на процессор; принимающая сторона должна поддерживать этот режим.</p>`;
      groupPatternFields();
      addPatternHelp();
      $('patternFields').oninput = () => {
        patternDirty = true;
      };
      $('patternFields').onchange = () => {
        patternDirty = true;
        updateNoncePatternFields();
      };
      updateNoncePatternFields();
      patternReady = true;
      $('patternMessage').textContent =
        'Изменения будут закодированы при сохранении.';
    } catch (err) {
      if (generation === patternGeneration && $('patternMessage'))
        $('patternMessage').textContent =
          err.message + ' Исходный base64 не изменён.';
    }
  }
  function groupPatternFields() {
    const root = $('patternFields');
    root.classList.remove('grid2');
    root.classList.add('pattern-groups');
    const section = (title, ids, hint) => {
      const box = document.createElement('section');
      box.className = 'pattern-subsection';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const id of ids) {
        const input = $(id);
        if (input) grid.append(input.closest('label'));
      }
      if (hint) {
        const text = document.createElement('p');
        text.className = 'hint';
        text.textContent = hint;
        box.append(text);
      }
      root.append(box);
    };
    section(
      'Generation',
      ['tpSeed', 'tpUnlock'],
      'Одинаковые Seed и Unlock All дают одинаковые автоматически выбранные значения. Без Seed ядро выбирает случайное значение.',
    );
    section(
      'TCP Fragmentation',
      [
        'tpFragment',
        'tpSleep',
        'tpFragTarget',
        'tpFragMin',
        'tpFragMax',
        'tpFragCount',
      ],
      'Не влияет на UDP. Пустые поля выбирает ядро по Seed.',
    );
    section(
      'Nonce Prefix',
      ['tpNonce', 'tpAllUdp', 'tpMin', 'tpMax', 'tpHex'],
      'Значения скрытых полей сохраняются. Fixed без префиксов работает как Random; hex — по одному значению на строку, до 12 байт.',
    );
    section(
      'Padding',
      ['tpPaddingMiddle', 'tpPaddingEnd'],
      '0 отключает соответствующий padding; пусто оставляет выбор ядру.',
    );
    section(
      'Low Entropy',
      ['tpEntropy', 'tpRotation'],
      'Увеличивает объём трафика и нагрузку; принимающая сторона должна поддерживать этот режим.',
    );
    const seed = $('tpSeed');
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'small ghost';
    button.textContent = 'Random seed';
    button.onclick = () => {
      const a = new Uint32Array(1);
      crypto.getRandomValues(a);
      seed.value = String(a[0] & 0x7fffffff);
      patternDirty = true;
    };
    seed.closest('label').append(button);
  }
  function updateNoncePatternFields() {
    const kind = $('tpNonce')?.value || '';
    for (const id of ['tpMin', 'tpMax'])
      $(id)
        ?.closest('label')
        .classList.toggle(
          'hidden',
          kind === 'NONCE_TYPE_RANDOM' || kind === 'NONCE_TYPE_FIXED',
        );
    $('tpHex')
      ?.closest('label')
      .classList.toggle('hidden', kind !== 'NONCE_TYPE_FIXED');
  }
  function currentPattern() {
    const p = {},
      tcp = {},
      nonce = {};
    const number = (id, obj, key) => {
      const v = $(id).value.trim();
      if (v !== '') obj[key] = Number(v);
    };
    const boolean = (id, obj, key) => {
      const v = $(id).value;
      if (v !== '') obj[key] = v === 'true';
    };
    number('tpSeed', p, 'seed');
    boolean('tpUnlock', p, 'unlockAll');
    boolean('tpFragment', tcp, 'enable');
    number('tpSleep', tcp, 'maxSleepMs');
    if ($('tpFragTarget').value) tcp.target = $('tpFragTarget').value;
    number('tpFragMin', tcp, 'minLen');
    number('tpFragMax', tcp, 'maxLen');
    number('tpFragCount', tcp, 'maxFragments');
    if (Object.keys(tcp).length) p.tcpFragment = tcp;
    if ($('tpNonce').value) nonce.type = $('tpNonce').value;
    boolean('tpAllUdp', nonce, 'applyToAllUDPPacket');
    number('tpMin', nonce, 'minLen');
    number('tpMax', nonce, 'maxLen');
    const hex = $('tpHex').value.split(/\s+/).filter(Boolean);
    if (hex.length) nonce.customHexStrings = hex;
    if (Object.keys(nonce).length) p.nonce = nonce;
    const padding = {},
      entropy = {};
    number('tpPaddingMiddle', padding, 'maxMiddlePaddingLen');
    number('tpPaddingEnd', padding, 'maxEndPaddingLen');
    if (Object.keys(padding).length) p.padding = padding;
    if ($('tpEntropy').value) entropy.mode = $('tpEntropy').value;
    if ($('tpRotation').value) entropy.maskRotation = $('tpRotation').value;
    if (Object.keys(entropy).length) p.lowEntropy = entropy;
    return p;
  }
  function newManualProfile(type) {
    const p = {
      id: '',
      name:
        type === 'hysteria2'
          ? 'Hysteria2'
          : type === 'trusttunnel'
            ? 'TrustTunnel'
            : type === 'naive'
              ? 'NaiveProxy'
              : type.toUpperCase(),
      type,
      enabled: true,
      link: '',
    };
    const options = {
      vmess: {
        server: '',
        port: 443,
        uuid: '',
        alterId: 0,
        cipher: 'auto',
        security: 'tls',
        network: 'tcp',
      },
      vless: {
        server: '',
        port: 443,
        uuid: '',
        security: 'tls',
        network: 'tcp',
        extra: {},
      },
      trojan: {
        server: '',
        port: 443,
        password: '',
        security: 'tls',
        network: 'tcp',
        extra: {},
      },
      anytls: { server: '', port: 443, password: '' },
      tuic: { server: '', port: 443, uuid: '', password: '' },
      hysteria2: { server: '', port: 443, password: '' },
      mieru: {
        server: '',
        username: '',
        password: '',
        profile: 'default',
        bindings: [{ protocol: 'TCP', port: '' }],
        activeBinding: 0,
        useAllBindings: true,
      },
      naive: {
        server: '',
        port: 443,
        username: '',
        password: '',
        quic: false,
        udpOverTcp: false,
        extra: {},
      },
      trusttunnel: {
        server: '',
        port: 443,
        username: '',
        password: '',
        quic: false,
      },
    };
    if (!options[type]) throw new Error('Неизвестный протокол');
    p[type] = options[type];
    return p;
  }
  // Link fields expand to their contents; the enclosing dialog remains scrollable.
  function resizeLinkField(field) {
    if (!field || !field.getClientRects().length) return;
    field.style.height = 'auto';
    field.style.height =
      field.scrollHeight + field.offsetHeight - field.clientHeight + 'px';
  }
  function resizeVisibleLinks() {
    for (const id of ['links', 'editLink']) resizeLinkField($(id));
  }
  window.addEventListener('resize', resizeVisibleLinks);
  function openEdit(p) {
    editPreviousFocus = document.activeElement;
    editAppWasInert = $('app').inert;
    patternGeneration++;
    editRevision++;
    editDraft = structuredClone(p);
    patternDirty = false;
    patternReady = false;
    $('fillProfileMessage').textContent = '';
    $('fillProfileMessage').className = 'hint';
    $('editId').value = p.id;
    $('editName').value = p.name;
    $('editEnabled').checked = !!p.enabled;
    $('editLink').value = p.link || '';
    $('editTitle').textContent =
      (p.id ? 'Профиль: ' : 'Новый профиль: ') + p.type;
    const info = getProfileHelpUI().info(p.type);
    $('showProfileHelp').classList.toggle('hidden', !info);
    $('showProfileHelp').textContent = info
      ? 'Справка по ' + info.name
      : 'Справка по протоколу';
    $('editError').textContent = '';
    $('profileRisk').textContent = '';
    $('profileRisk').classList.add('hidden');
    fillEditFields(editDraft);
    updateProfileRisk(editDraft);
    profileDirty = false;
    $('editModal').classList.remove('hidden');
    $('app').inert = true;
    $('editModal').querySelector('.modal-card').scrollTop = 0;
    $('editName').focus();
    resizeLinkField($('editLink'));
  }
  async function closeEdit(force = false) {
    if (
      force !== true &&
      profileDirty &&
      !(await confirmPanel('Отменить несохранённые изменения профиля?', {
        title: 'Несохранённый профиль',
        accept: 'Отменить изменения',
      }))
    )
      return;
    patternGeneration++;
    editRevision++;
    profileDirty = false;
    $('editModal').classList.add('hidden');
    $('app').inert = editAppWasInert;
    const focusBack = editPreviousFocus;
    editPreviousFocus = null;
    if (
      focusBack?.isConnected &&
      !focusBack.disabled &&
      !focusBack.closest('.modal.hidden')
    )
      focusBack.focus();
    else $('showAdd')?.focus();
  }
  function applyParsedProfilePreview(draft, parsed, link) {
    patternGeneration++;
    patternReady = false;
    patternDirty = false;
    draft[draft.type] = structuredClone(parsed[parsed.type]);
    draft.link = link;
    fillEditFields(draft);
    updateProfileRisk(draft);
    profileDirty = true;
    editRevision++;
  }
  function profileRiskMessages(p) {
    const o = p?.[p.type];
    if (!o || !o.insecure) return [];
    if (
      ['vless', 'vmess', 'trojan'].includes(p.type) &&
      (!o.security || o.security === 'none')
    )
      return [];
    return [
      'Проверка сертификата отключена. Соединение может быть перехвачено.',
    ];
  }
  function updateProfileRisk(p) {
    const messages = profileRiskMessages(p);
    $('profileRisk').textContent = messages.join(' ');
    $('profileRisk').classList.toggle('hidden', !messages.length);
  }
  async function confirmApply(
    warnings = [],
    willRestart = !!getState().core?.running,
  ) {
    const restart = willRestart
      ? getState().platform === 'ubuntu'
        ? 'Если активная конфигурация изменится, ядро перезапустится и соединения прервутся. Настройки сторонних программ не изменятся.'
        : 'Если активная конфигурация изменится, ядро перезапустится, соединения прервутся, TUN-интерфейсы временно исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть.'
      : '';
    if (!restart && !warnings.length) return true;
    return await confirmPanel(
      [...warnings, restart, 'Продолжить?'].filter(Boolean).join('\n\n'),
      {
        title: warnings.length
          ? 'Проверьте предупреждение'
          : 'Применить изменения',
        accept: 'Применить',
      },
    );
  }
  function clearFieldIssue(input) {
    if (!input || !input.matches?.('input,select,textarea')) return;
    input.removeAttribute('aria-invalid');
    const label = input.closest('label');
    if (label) label.querySelector(':scope > .validation-field')?.remove();
    else if (input.nextElementSibling?.classList.contains('validation-field'))
      input.nextElementSibling.remove();
  }
  function showFieldIssue(input, message) {
    if (!input) return;
    clearFieldIssue(input);
    input.setAttribute('aria-invalid', 'true');
    const msg = document.createElement('small');
    msg.className = 'validation-field';
    msg.textContent = message;
    const label = input.closest('label');
    if (label) label.append(msg);
    else input.insertAdjacentElement('afterend', msg);
  }
  function validationText(input) {
    const v = input.validity,
      key = input.dataset.key || '';
    if (key.endsWith('.uuid'))
      return 'UUID: 32 шестнадцатеричных символа (0–9, a–f) с дефисами в формате xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx. Например: 123e4567-e89b-12d3-a456-426614174000.';
    if (v.customError) return input.validationMessage;
    if (input.type === 'number') {
      const min = input.getAttribute('min'),
        max = input.getAttribute('max'),
        step = input.getAttribute('step');
      let range =
        min !== null && max !== null
          ? ` от ${min} до ${max}`
          : min !== null
            ? ` не меньше ${min}`
            : max !== null
              ? ` не больше ${max}`
              : '';
      let kind = !step || step === '1' ? 'целое число' : 'число';
      if (v.valueMissing) return `Обязательное поле: введите ${kind}${range}.`;
      if (v.badInput || v.rangeUnderflow || v.rangeOverflow || v.stepMismatch) {
        let extra =
          step && step !== '1' && step !== 'any'
            ? `; допустимый шаг ${step}`
            : '';
        return `Введите ${kind}${range}${extra}.`;
      }
    }
    if (v.valueMissing) return 'Обязательное поле: укажите значение.';
    if (v.patternMismatch)
      return (
        input.title || 'Неверный формат. Проверьте подсказку у этого поля.'
      );
    if (v.tooLong) return `Максимальная длина: ${input.maxLength} символов.`;
    if (v.tooShort) return `Минимальная длина: ${input.minLength} символов.`;
    if (v.typeMismatch && input.type === 'email')
      return 'Введите адрес электронной почты, например name@example.com.';
    if (v.typeMismatch && input.type === 'url')
      return 'Введите полный адрес, например https://example.com.';
    return input.validationMessage || 'Проверьте значение этого поля.';
  }

  function showProfileServerError(message, p) {
    $('editError').textContent = message;
    const t = String(message).toLowerCase();
    let key = '';
    if (t.includes('vless encryption')) key = 'extra.encryption';
    else if (t.includes('uuid')) key = 'uuid';
    else if (t.includes('short id')) key = 'shortId';
    else if (t.includes('public key')) key = 'publicKey';
    else if (t.includes('fingerprint')) key = 'fingerprint';
    else if (t.includes('sni:')) key = 'sni';
    else if (t.includes('alpn:')) key = 'alpn';
    else if (t.includes('server:')) key = 'server';
    else if (t.includes('port:')) key = 'port';
    else if (t.includes('alterid')) key = 'alterId';
    else if (t.includes('ca certificate')) key = 'certificate';
    if (key) {
      const input = $('editFields').querySelector(
        `[data-key="${p.type}.${key}"]`,
      );
      if (input && !input.closest('label')?.classList.contains('hidden'))
        showFieldIssue(input, message);
    }
  }

  function busyLabel(button, text) {
    if (!button || button.classList.contains('profile-toggle')) return () => {};
    const old = button.textContent;
    button.textContent = text;
    return () => {
      button.textContent = old;
    };
  }

  return Object.freeze({
    inboundHelp,
    addFieldHelp,
    addInboundHelp,
    validateMieruBindings,
    currentPattern,
    newManualProfile,
    resizeLinkField,
    openEdit,
    closeEdit,
    applyParsedProfilePreview,
    profileRiskMessages,
    updateProfileRisk,
    confirmApply,
    clearFieldIssue,
    showFieldIssue,
    validationText,
    showProfileServerError,
    busyLabel,
    getDraft: () => editDraft,
    getRevision: () => editRevision,
    isDirty: () => profileDirty,
    isPatternDirty: () => patternDirty,
    isPatternReady: () => patternReady,
    markLinkEdited: () => {
      editRevision++;
      profileDirty = true;
    },
    markFieldEdited: () => {
      editRevision++;
      profileDirty = true;
    },
  });
}
const profileEditorUI = createProfileEditorUI({
  $,
  api,
  confirmPanel,
  esc,
  getProfileHelpUI: () => profileHelpUI,
  getState: () => state,
});
const {
  inboundHelp,
  addFieldHelp,
  addInboundHelp,
  validateMieruBindings,
  currentPattern,
  newManualProfile,
  resizeLinkField,
  openEdit,
  closeEdit,
  applyParsedProfilePreview,
  profileRiskMessages,
  updateProfileRisk,
  confirmApply,
  clearFieldIssue,
  showFieldIssue,
  validationText,
  showProfileServerError,
  busyLabel,
} = profileEditorUI;
// Import has one in-flight operation and tracks the currently open form.
function createImportUI({
  $,
  api,
  confirmPanel,
  esc,
  profileDetail,
  getState,
  refresh,
  resizeLinkField,
  toast,
}) {
  let busy = false,
    session = 0,
    revision = 0;
  function open() {
    session++;
    $('importModal').classList.remove('hidden');
    resizeLinkField($('links'));
    $('links').focus();
  }
  function close() {
    session++;
    $('importModal').classList.add('hidden');
    $('showImport').focus();
  }
  function markEdit() {
    revision++;
  }
  async function run() {
    if (busy) return;
    const link = $('links').value.trim();
    if (!link) return toast('Вставьте ссылку', true);
    const name = $('importName').value.trim(),
      startedSession = session,
      startedRevision = revision,
      button = $('import');
    let sent = false;
    busy = true;
    button.disabled = true;
    const sameSession = () =>
      session === startedSession &&
      !$('importModal').classList.contains('hidden');
    const unchanged = () =>
      sameSession() &&
      revision === startedRevision &&
      $('links').value.trim() === link &&
      $('importName').value.trim() === name;
    const stale = () => {
      if (sameSession())
        $('importResult').textContent =
          'Данные изменились. Повторите предварительную проверку.';
    };
    try {
      const preview = await api('/api/import', {
        method: 'POST',
        body: JSON.stringify({ link, name, preview: true }),
      });
      if (!unchanged()) {
        stale();
        return;
      }
      let previewHtml =
        '<p><b>Предварительная проверка — ещё не сохранено</b></p>';
      for (const p of preview.imported || [])
        previewHtml += `<p>${esc(p.name)} · ${esc(p.type)} · ${profileDetail(p)}${p.warnings?.length ? '<br>' + p.warnings.map(esc).join('<br>') : ''}</p>`;
      if (preview.errors?.length)
        previewHtml += `<p class="error">${preview.errors.map(esc).join('<br>')}</p>`;
      $('importResult').innerHTML = previewHtml;
      if (!preview.imported?.length) return;
      const previewWarnings = [
        ...new Set((preview.imported || []).flatMap((p) => p.warnings || [])),
      ];
      if (
        !(await confirmPanel(
          `Импортировать проверенных профилей: ${preview.imported.length}?${preview.errors?.length ? ' Некоторые ссылки содержат ошибки и не будут импортированы.' : ''}${previewWarnings.length ? '\n\n' + previewWarnings.slice(0, 5).join('\n') + (previewWarnings.length > 5 ? '\nОстальные предупреждения показаны в предварительной проверке.' : '') : ''}\n\nПрофили не привязываются к входам автоматически.`,
          { title: 'Импорт профилей', accept: 'Импортировать' },
        ))
      )
        return;
      if (!unchanged()) {
        stale();
        return;
      }
      sent = true;
      const data = await api('/api/import', {
        method: 'POST',
        body: JSON.stringify({ link, name }),
      });
      if (sameSession()) {
        const newer = !unchanged();
        let html = '';
        if (data.imported?.length)
          html += `<p class="import-counts"><span>Импортировано: <b>${data.imported.length}</b></span><span>Включено: <b id="importEnabledCount">${getState().profiles.filter((p) => p.enabled).length}</b></span></p>`;
        if (data.errors?.length)
          html += `<p class="error">${data.errors.map(esc).join('<br>')}</p>${newer ? '' : '<p class="hint">Уже импортированные ссылки остались в поле; удалите их перед повтором, чтобы не создать дубликаты.</p>'}`;
        if (newer)
          html +=
            '<p class="hint">Новые данные в полях ещё не импортированы.</p>';
        $('importResult').innerHTML = html;
        if (data.imported?.length && !data.errors?.length && !newer) {
          $('links').value = '';
          resizeLinkField($('links'));
          $('importName').value = '';
        }
      }
      if (data.imported?.length) {
        await refresh();
        toast(
          'Профиль добавлен. Привяжите его к inbound, чтобы направить трафик.',
        );
      }
    } catch (e) {
      if (sent || unchanged()) toast(e.message, true);
      else stale();
    } finally {
      button.disabled = false;
      busy = false;
    }
  }
  return Object.freeze({ open, close, markEdit, run });
}
const importUI = createImportUI({
  $,
  api,
  confirmPanel,
  esc,
  profileDetail,
  getState: () => state,
  refresh,
  resizeLinkField,
  toast,
});
// Save workflow owns the in-flight guard; editor data is supplied explicitly.
function createProfileSaveUI({
  $,
  api,
  busyLabel,
  closeEdit,
  confirmApply,
  currentPattern,
  getDraft,
  getPatternDirty,
  getPatternReady,
  getRevision,
  getState,
  profileRiskMessages,
  refresh,
  showProfileServerError,
  toast,
  validateMieruBindings,
}) {
  let editSaving = false,
    unconfirmedCreation = null;
  async function saveEdit(e) {
    e.preventDefault();
    if (editSaving) return;
    editSaving = true;
    const operationButton = $('editForm').querySelector('[type=submit]');
    if (operationButton) operationButton.disabled = true;
    try {
      const id = $('editId').value;
      const p = getDraft();
      if (!p || p.id !== id) return;
      if (unconfirmedCreation === p) {
        $('editError').textContent =
          'Профиль создан, но его ID не получен. Закройте редактор и проверьте список профилей перед повторным сохранением.';
        return;
      }
      const revision = getRevision();
      if (p.mieru) {
        const m = p.mieru,
          selected = m.bindings[m.activeBinding];
        m.bindings = m.bindings.filter((b) => b === selected || b.port);
        m.activeBinding = m.bindings.indexOf(selected);
        const bindingError = validateMieruBindings(m);
        if (bindingError) {
          $('editError').textContent = bindingError;
          return;
        }
        m.useAllBindings = true;
        try {
          p.mieru.trafficPattern = $('patternRaw').value.trim();
          if (getPatternDirty() && getPatternReady()) {
            const r = await api('/api/traffic-pattern', {
              method: 'POST',
              body: JSON.stringify({
                action: 'encode',
                pattern: currentPattern(),
              }),
            });
            p.mieru.trafficPattern = r.encoded;
          }
        } catch (err) {
          $('editError').textContent = err.message;
          return;
        }
      }
      if (
        getDraft() !== p ||
        getRevision() !== revision ||
        $('editModal').classList.contains('hidden')
      )
        return;
      const enteredLink = $('editLink').value.trim();
      if (enteredLink && enteredLink !== (p.link || '')) {
        $('editError').textContent =
          'Нажмите «Заполнить поля», чтобы применить новую ссылку, или очистите поле.';
        return;
      }
      p.name = $('editName').value.trim();
      p.enabled = $('editEnabled').checked;
      if (
        !(await confirmApply(
          profileRiskMessages(p),
          !!id && !!getState().core?.running,
        ))
      )
        return;
      if (
        getDraft() !== p ||
        getRevision() !== revision ||
        $('editModal').classList.contains('hidden')
      )
        return;
      const restoreLabel = busyLabel(operationButton, 'Сохранение…');
      try {
        const result = await api(
          id
            ? '/api/profiles/' +
                encodeURIComponent(id) +
                '?apply=1&structured=1'
            : '/api/profiles',
          { method: id ? 'PUT' : 'POST', body: JSON.stringify(p) },
        );
        if (getDraft() === p && !$('editModal').classList.contains('hidden')) {
          if (getRevision() === revision) closeEdit(true);
          else {
            if (!id) {
              if (result.profile?.id) {
                p.id = result.profile.id;
                $('editId').value = p.id;
              } else unconfirmedCreation = p;
            }
            $('editError').textContent =
              !id && !result.profile?.id
                ? 'Профиль создан, но его ID не получен. Закройте редактор и проверьте список перед повторным сохранением.'
                : 'Отправленная версия сохранена. Новые изменения ещё не сохранены.';
          }
        }
        await refresh();
        toast(
          id
            ? getState().core?.running
              ? 'Профиль сохранён'
              : 'Сохранено; ядро остановлено'
            : 'Профиль создан. Привяжите его к входу, чтобы направить трафик.',
        );
      } catch (err) {
        if (getDraft() === p && !$('editModal').classList.contains('hidden'))
          showProfileServerError(err.message, p);
        else toast('Не удалось сохранить профиль: ' + err.message, true);
      } finally {
        restoreLabel();
      }
    } finally {
      if (operationButton) operationButton.disabled = false;
      editSaving = false;
    }
  }
  return Object.freeze({ save: saveEdit });
}
const profileSaveUI = createProfileSaveUI({
  $,
  api,
  busyLabel,
  closeEdit,
  confirmApply,
  currentPattern,
  getDraft: () => profileEditorUI.getDraft(),
  getPatternDirty: () => profileEditorUI.isPatternDirty(),
  getPatternReady: () => profileEditorUI.isPatternReady(),
  getRevision: () => profileEditorUI.getRevision(),
  getState: () => state,
  profileRiskMessages,
  refresh,
  showProfileServerError,
  toast,
  validateMieruBindings,
});
// Link preview uses explicit editor accessors and never saves a profile itself.
function createProfileFillUI({
  $,
  api,
  applyPreview,
  confirmPanel,
  getDraft,
  getRevision,
}) {
  async function fillProfileFromLink() {
    const field = $('editLink'),
      message = $('fillProfileMessage'),
      button = $('fillProfileButton');
    const link = field.value.trim(),
      draft = getDraft(),
      revision = getRevision();
    const report = (text, error = false) => {
      message.textContent = text;
      message.className = error ? 'error' : 'hint';
    };
    if (!link) {
      report('Вставьте ссылку.', true);
      field.focus();
      return;
    }
    if (link.split(/[\r\n]+/).filter((x) => x.trim()).length !== 1) {
      report('Вставьте ровно одну ссылку.', true);
      return;
    }
    if (!draft) return;
    button.disabled = true;
    report('Проверяем ссылку…');
    try {
      const data = await api('/api/import', {
        method: 'POST',
        body: JSON.stringify({ link, preview: true }),
      });
      if (
        getDraft() !== draft ||
        getRevision() !== revision ||
        field.value.trim() !== link ||
        $('editModal').classList.contains('hidden')
      )
        return;
      if (data.errors?.length || data.imported?.length !== 1) {
        report(data.errors?.join(' ') || 'Не удалось разобрать ссылку.', true);
        return;
      }
      const parsed = data.imported[0];
      if (parsed.type !== draft.type || !parsed[parsed.type]) {
        report(
          `Ссылка содержит ${parsed.type}, а открыт профиль ${draft.type}. Выберите подходящий протокол.`,
          true,
        );
        return;
      }
      if (
        !(await confirmPanel(
          'Заполнить параметры из ссылки? Текущие параметры протокола будут заменены, включая настройки, которых нет в ссылке. Имя и состояние не изменятся. Профиль пока не сохраняется.',
          { title: 'Заполнить из ссылки', accept: 'Заполнить' },
        ))
      ) {
        report('Заполнение отменено.');
        return;
      }
      if (
        getDraft() !== draft ||
        getRevision() !== revision ||
        field.value.trim() !== link ||
        $('editModal').classList.contains('hidden')
      ) {
        report(
          'Форма изменилась. Проверьте данные и повторите заполнение.',
          true,
        );
        return;
      }
      applyPreview(draft, parsed, link);
      report(
        'Поля заполнены. Проверьте параметры и нажмите «Сохранить».' +
          (parsed.warnings?.length ? ' ' + parsed.warnings.join(' ') : ''),
      );
    } catch (e) {
      if (getDraft() === draft && !$('editModal').classList.contains('hidden'))
        report('Не удалось разобрать ссылку: ' + e.message, true);
    } finally {
      button.disabled = false;
    }
  }
  return Object.freeze({ fill: fillProfileFromLink });
}
const profileFillUI = createProfileFillUI({
  $,
  api,
  applyPreview: applyParsedProfilePreview,
  confirmPanel,
  getDraft: () => profileEditorUI.getDraft(),
  getRevision: () => profileEditorUI.getRevision(),
});
// Shared connectivity and speed-test workflow owns its state.
function createProbeUI({ $, api, liveReady, getState, formatBytes }) {
  // The server enforces a shared cooldown; the client only displays it.
  let testCooldownUntil = 0,
    testBusy = false,
    testLocalBusy = false,
    testStatusPoll = false,
    testStatusRevision = 0;
  function setTestLimit(seconds, busy = false) {
    testStatusRevision++;
    testBusy = busy || testLocalBusy;
    testCooldownUntil = Date.now() + Math.max(0, Number(seconds) || 0) * 1000;
    updateTestLimitUI(true);
  }
  let lastTestLimitKey = '';
  function updateTestLimitUI(force = false) {
    const seconds = Math.max(
        0,
        Math.ceil((testCooldownUntil - Date.now()) / 1000),
      ),
      key = `${testBusy}:${seconds}`;
    if (!force && key === lastTestLimitKey) return;
    lastTestLimitKey = key;
    const text = testBusy
      ? 'Проверка выполняется. Повторить можно сразу после её завершения.'
      : seconds
        ? `Следующая проверка outbound доступна через ${seconds} с.`
        : '';
    for (const id of [
      'profileTestCooldown',
      'inboundTestCooldown',
      'modalTestCooldown',
    ]) {
      const el = $(id);
      if (el) el.textContent = text;
    }
    document
      .querySelectorAll('[data-act="test"], [data-act="speed"], .inbound-test')
      .forEach((b) => {
        b.disabled = testBusy || seconds > 0;
        b.title = text;
      });
  }
  setInterval(() => {
    updateTestLimitUI();
    if (liveReady() && testBusy && !testLocalBusy && !testStatusPoll) {
      testStatusPoll = true;
      const revision = testStatusRevision;
      api('/api/test-status')
        .then((s) => {
          if (revision === testStatusRevision)
            setTestLimit(s.testCooldownSeconds || 0, !!s.testInProgress);
        })
        .catch(() => {})
        .finally(() => {
          testStatusPoll = false;
        });
    }
  }, 1000);
  let testGeneration = 0;
  function closeTest() {
    testGeneration++;
    $('testModal').classList.add('hidden');
  }
  async function runConnectionTest(target, fromInbound = false) {
    if (testBusy || testLocalBusy || Date.now() < testCooldownUntil) return;
    const generation = ++testGeneration;
    const p =
      getState().profiles.find((x) => x.id === target) ||
      (getState().settings.groups || []).find(
        (g) => 'group:' + g.id === target,
      );
    $('testModal').classList.remove('hidden');
    $('testScope').textContent = fromInbound
      ? 'Проверяется выбранный в форме outbound, включая несохранённую привязку. Сам вход, TUN, маршруты и пользовательский UDP не проверяются.'
      : 'Проверяются два HTTP-адреса через временный SOCKS. TUN и пользовательский UDP не проверяются.';
    $('testName').textContent =
      p?.name || { direct: 'Direct', block: 'Block' }[target] || target;
    $('testStatus').textContent = 'Проверяем соединение…';
    $('testStatus').className = 'test-status pending';
    $('testSummary').textContent =
      'Запускается временное ядро и выполняются два HTTP-запроса.';
    $('testMetrics').textContent = '';
    $('testLog').textContent = '';
    $('testLogBox').classList.add('hidden');
    $('closeTest').focus();
    try {
      testLocalBusy = true;
      setTestLimit(0, true);
      const r = await api('/api/test', {
        method: 'POST',
        body: JSON.stringify({ target }),
      });
      testLocalBusy = false;
      setTestLimit(r.testCooldownSeconds || 0, false);
      if (generation !== testGeneration) return;
      const ok = r.ok === true;
      $('testStatus').textContent = ok
        ? 'Соединение проверено'
        : 'Проверка не прошла';
      $('testStatus').className = 'test-status ' + (ok ? 'success' : 'failure');
      $('testSummary').textContent = ok
        ? 'Хотя бы один тестовый HTTP-запрос через выбранный outbound получил ответ.'
        : r.error || 'Тестовый сервер вернул неподходящий HTTP-статус.';
      const metrics = [];
      if (Array.isArray(r.probes)) {
        for (const p of [...r.probes].sort((a, b) => a.site - b.site)) {
          const st =
            p.status === 'success'
              ? 'доступен'
              : p.status === 'unknown'
                ? 'не удалось проверить'
                : 'недоступен';
          metrics.push(
            'Сайт ' +
              p.site +
              ': ' +
              st +
              (p.httpCode ? ' (HTTP ' + p.httpCode + ')' : ''),
          );
        }
      }
      if (Number.isFinite(r.httpCode) && r.httpCode > 0)
        metrics.push('HTTP: ' + r.httpCode);
      if (Number.isFinite(r.latencyMs))
        metrics.push('Время запроса: ' + r.latencyMs + ' мс');
      $('testMetrics').textContent = metrics.join('  ·  ');
      if (r.log) {
        $('testLog').textContent = r.log;
        $('testLogBox').classList.remove('hidden');
      }
    } catch (err) {
      testLocalBusy = false;
      setTestLimit(err.testCooldownSeconds || 0, !!err.testInProgress);
      if (generation !== testGeneration) return;
      $('testStatus').textContent = 'Не удалось выполнить проверку';
      $('testStatus').className = 'test-status failure';
      $('testSummary').textContent = err.message;
    }
  }
  let speedTarget = '',
    speedController = null,
    speedGeneration = 0;
  function openSpeedTest(p) {
    if (testBusy || testLocalBusy || Date.now() < testCooldownUntil) return;
    speedTarget = p.id;
    speedGeneration++;
    $('speedName').textContent = p.name;
    $('speedStatus').textContent = 'Готово к проверке';
    $('speedStatus').className = 'test-status pending';
    $('speedSummary').textContent = '';
    $('speedMetrics').textContent = '';
    $('speedStart').disabled = false;
    ['speedServer', 'speedStreams', 'speedLimit'].forEach((id) => {
      $(id).disabled = false;
      $(id).dispatchEvent(new Event('change'));
    });
    $('speedStart').classList.remove('hidden');
    $('speedClose').textContent = 'Закрыть';
    $('speedModal').classList.remove('hidden');
    $('speedStart').focus();
  }
  function closeSpeedTest() {
    speedGeneration++;
    if (speedController) speedController.abort();
    $('speedModal').classList.add('hidden');
  }
  async function runSpeedTest() {
    if (speedController || testBusy || testLocalBusy || !speedTarget) return;
    const generation = ++speedGeneration,
      controller = new AbortController();
    let remaining = 0,
      serverBusy = false;
    speedController = controller;
    testLocalBusy = true;
    setTestLimit(0, true);
    $('speedStart').disabled = true;
    $('speedStart').classList.add('hidden');
    ['speedServer', 'speedStreams', 'speedLimit'].forEach((id) => {
      $(id).disabled = true;
      $(id).dispatchEvent(new Event('change'));
    });
    $('speedClose').textContent = 'Отменить';
    $('speedStatus').textContent = 'Проверяем скорость…';
    $('speedSummary').textContent =
      'Скачиваем данные. С учётом запуска ядра тест может занять до 45 секунд.';
    try {
      const r = await api('/api/speed-test', {
        method: 'POST',
        body: JSON.stringify({
          target: speedTarget,
          server: $('speedServer').value,
          streams: Number($('speedStreams').value),
          limitBytes: Number($('speedLimit').value),
        }),
        signal: controller.signal,
      });
      remaining = r.testCooldownSeconds || 0;
      if (generation !== speedGeneration) return;
      $('speedStatus').textContent = r.ok
        ? 'Скачивание завершено'
        : 'Проверка не прошла';
      $('speedStatus').className =
        'test-status ' + (r.ok ? 'success' : 'failure');
      $('speedSummary').textContent = r.ok
        ? r.complete === false
          ? 'Скорость приблизительная: тест завершён по времени, скачана часть данных. Сервер: ' +
            (r.server || 'выбранный сервер') +
            '.'
          : 'Скорость приблизительная. Потоков: ' +
            (r.streams || $('speedStreams').value) +
            '. Сервер: ' +
            (r.server || 'выбранный сервер') +
            '.'
        : r.error || 'Не удалось получить тестовые данные.';
      $('speedMetrics').textContent =
        (Number.isFinite(r.downloadMbps)
          ? 'Средняя: ' +
            r.downloadMbps.toFixed(1).replace('.', ',') +
            ' Мбит/с · '
          : '') +
        (Number.isFinite(r.peakMbps)
          ? 'Пиковая: ' + r.peakMbps.toFixed(1).replace('.', ',') + ' Мбит/с · '
          : r.ok
            ? 'Пиковая: недостаточно данных · '
            : '') +
        (Number.isFinite(r.downloadBytes)
          ? 'Получено: ' + formatBytes(r.downloadBytes)
          : '');
    } catch (err) {
      remaining = err.testCooldownSeconds || 0;
      serverBusy = !!err.testInProgress;
      if (generation !== speedGeneration) return;
      $('speedStatus').textContent = 'Не удалось выполнить проверку';
      $('speedStatus').className = 'test-status failure';
      $('speedSummary').textContent = err.message;
    } finally {
      if (speedController === controller) speedController = null;
      testLocalBusy = false;
      setTestLimit(remaining, serverBusy);
      if (generation === speedGeneration)
        $('speedClose').textContent = 'Закрыть';
      if (controller.signal.aborted && liveReady()) {
        try {
          const revision = testStatusRevision,
            status = await api('/api/test-status');
          if (revision === testStatusRevision)
            setTestLimit(
              status.testCooldownSeconds || 0,
              !!status.testInProgress,
            );
        } catch (e) {}
      }
    }
  }

  async function testInbound(target) {
    await runConnectionTest(target, true);
  }
  return Object.freeze({
    setTestLimit,
    updateTestLimitUI,
    closeTest,
    runConnectionTest,
    openSpeedTest,
    closeSpeedTest,
    runSpeedTest,
    testInbound,
  });
}
const probeUI = createProbeUI({
  $,
  api,
  liveReady,
  getState: () => state,
  formatBytes: (n) => monitorBytes(n),
});
const {
  setTestLimit,
  updateTestLimitUI,
  closeTest,
  runConnectionTest,
  openSpeedTest,
  closeSpeedTest,
  runSpeedTest,
  testInbound,
} = probeUI;
// Profile card actions own their per-profile busy state.
function createProfileActions({
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState,
  openEdit,
  openSpeedTest,
  refresh,
  runConnectionTest,
  toast,
}) {
  const profileBusy = new Set();
  async function profileAction(act, id) {
    const p = getState().profiles.find((x) => x.id === id);
    if (!p) return;
    if (act === 'edit') return openEdit(p);
    if (act === 'toggle') {
      if (profileBusy.has(id)) return;
      profileBusy.add(id);
      try {
        if (!(await confirmApply())) return;
        const button = document.querySelector(
            `[data-id="${CSS.escape(id)}"][data-act="toggle"]`,
          ),
          restore = busyLabel(button, 'Сохранение…');
        if (button) button.disabled = true;
        try {
          const edited = structuredClone(p);
          edited.enabled = !p.enabled;
          await api('/api/profiles/' + encodeURIComponent(p.id) + '?apply=1', {
            method: 'PUT',
            body: JSON.stringify(edited),
          });
          await refresh();
          toast(
            getState().core?.running
              ? 'Состояние сохранено'
              : 'Состояние сохранено; ядро остановлено',
          );
        } catch (e) {
          toast(e.message, true);
        } finally {
          restore();
          if (button) button.disabled = false;
        }
      } finally {
        profileBusy.delete(id);
      }
      return;
    }
    if (act === 'delete') {
      if (profileBusy.has(id)) return;
      profileBusy.add(id);
      try {
        if (
          !(await confirmPanel(
            `Удалить профиль «${p.name}»? ${getState().core?.running ? 'Ядро перезапустится, соединения прервутся, TUN временно исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть.' : 'Ядро останется остановленным.'}`,
            { title: 'Удаление профиля', accept: 'Удалить', danger: true },
          ))
        )
          return;
        const button = document.querySelector(
            `[data-id="${CSS.escape(id)}"][data-act="delete"]`,
          ),
          restore = busyLabel(button, 'Удаление…');
        if (button) button.disabled = true;
        try {
          await api('/api/profiles/' + encodeURIComponent(id) + '?apply=1', {
            method: 'DELETE',
          });
          await refresh();
          toast(
            getState().core?.running
              ? 'Профиль удалён'
              : 'Удалено; ядро остановлено',
          );
        } catch (e) {
          toast(e.message, true);
        } finally {
          restore();
          if (button) button.disabled = false;
        }
        return;
      } finally {
        profileBusy.delete(id);
      }
    }
    if (act === 'test') {
      await runConnectionTest(id);
      return;
    }
    if (act === 'speed') {
      openSpeedTest(p);
      return;
    }
    if (act === 'link') {
      try {
        const r = await api('/api/link', {
          method: 'POST',
          body: JSON.stringify({ id }),
        });
        await navigator.clipboard.writeText(r.link);
        toast('Ссылка скопирована');
      } catch (e) {
        toast(e.message, true);
      }
    }
  }
  return Object.freeze({ run: profileAction });
}
const profileActions = createProfileActions({
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState: () => state,
  openEdit,
  openSpeedTest,
  refresh,
  runConnectionTest,
  toast,
});
// Protocol help owns its modal focus and inert state.
function createProfileHelpUI({ $, getDraft }) {
  function profileHelpInfo(type) {
    return (
      {
        vless: { id: 'vless', name: 'VLESS' },
        trojan: { id: 'trojan', name: 'Trojan' },
        anytls: { id: 'anytls', name: 'AnyTLS' },
        hysteria2: { id: 'hysteria2', name: 'Hysteria2' },
        tuic: { id: 'tuic', name: 'TUIC' },
        mieru: { id: 'mieru', name: 'Mieru' },
        naive: { id: 'naiveproxy', name: 'NaiveProxy' },
        trusttunnel: { id: 'trusttunnel', name: 'TrustTunnel' },
      }[type] || null
    );
  }
  let helpPreviousFocus = null,
    helpPreviousInert = false;
  function openProfileHelp() {
    const info = profileHelpInfo(getDraft()?.type),
      source = info && $('help-' + info.id);
    if (!source) return;
    const copy = source.cloneNode(true);
    copy.removeAttribute('id');
    copy.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'));
    copy.querySelectorAll('.help-crosslink').forEach((el) => el.remove());
    copy.open = true;
    const common = document
      .querySelector('#protocolHelpReference .common-guide')
      ?.cloneNode(true);
    if (common) {
      common.removeAttribute('id');
      common.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'));
      common.open = false;
    }
    const sharedTransport =
      info.id === 'vless' || info.id === 'trojan'
        ? document
            .querySelector('#protocolHelpReference .transport-guide')
            ?.cloneNode(true)
        : null;
    if (sharedTransport) {
      sharedTransport.removeAttribute('id');
      sharedTransport
        .querySelectorAll('[id]')
        .forEach((el) => el.removeAttribute('id'));
      sharedTransport.open = false;
    }
    const content = $('profileHelpContent');
    content.replaceChildren(
      copy,
      ...(sharedTransport ? [sharedTransport] : []),
      ...(common ? [common] : []),
    );
    $('profileHelpTitle').textContent = 'Справка по ' + info.name;
    helpPreviousFocus = document.activeElement;
    helpPreviousInert = $('editModal').inert;
    $('editModal').inert = true;
    $('profileHelpModal').classList.remove('hidden');
    $('profileHelpModal').querySelector('.modal-card').scrollTop = 0;
    $('closeProfileHelp').focus();
  }
  function closeProfileHelp() {
    if ($('profileHelpModal').classList.contains('hidden')) return;
    $('profileHelpModal').classList.add('hidden');
    $('editModal').inert = helpPreviousInert;
    if (helpPreviousFocus?.isConnected) helpPreviousFocus.focus();
    helpPreviousFocus = null;
  }
  function initProfileHelp() {
    $('showProfileHelp').onclick = openProfileHelp;
    $('closeProfileHelp').onclick = closeProfileHelp;
    $('profileHelpModal').onclick = (e) => {
      if (e.target === $('profileHelpModal')) closeProfileHelp();
    };
    $('profileHelpModal').addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        closeProfileHelp();
        return;
      }
      if (e.key === 'Tab') {
        const nodes = [
          ...$('profileHelpModal').querySelectorAll(
            'button:not([disabled]),a[href],summary,[tabindex]:not([tabindex="-1"])',
          ),
        ].filter((x) => x.getClientRects().length);
        if (!nodes.length) return;
        const first = nodes[0],
          last = nodes[nodes.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    });
  }
  return Object.freeze({
    info: profileHelpInfo,
    open: openProfileHelp,
    close: closeProfileHelp,
    init: initProfileHelp,
  });
}
const profileHelpUI = createProfileHelpUI({
  $,
  getDraft: () => profileEditorUI.getDraft(),
});
// Settings draft and save lifecycle are owned by this instance.
function createSettingsUI({
  $,
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState,
  refresh,
  toast,
}) {
  let settingsSaving = false,
    settingsDirty = false,
    settingsRevision = 0;
  function markDirty() {
    settingsDirty = true;
    settingsRevision++;
  }
  function clearDirty() {
    settingsDirty = false;
    settingsRevision++;
  }
  async function saveSettings(e) {
    e?.preventDefault();
    if (settingsSaving) return;
    settingsSaving = true;
    $('settingsSaveFeedback').classList.add('hidden');
    const form = e?.currentTarget || $('settingsForm'),
      section = form.dataset.settingsSection || 'general',
      operationButton = form.querySelector('[type=submit]'),
      savedRevision = settingsRevision;
    if (operationButton) operationButton.disabled = true;
    try {
      e?.preventDefault();
      const s = structuredClone(getState().settings);
      if (section === 'general') {
        s.autoStart = $('autoStart').checked;
        s.logLevel = $('logLevel').value;
        s.logMaxSizeMB = Number($('logMaxSizeMB').value);
        s.logMaxFiles = Number($('logMaxFiles').value);
        s.testUrl = $('testUrl').value.trim();
        s.testUrl2 = $('testUrl2').value.trim();
        s.uiFont = $('uiFont').value;
      }
      if (section === 'tls') {
        s.certificateStore = $('certStore').value;
        s.certificatePath = $('certPath').value.trim();
        s.certificate = $('certificate').value.trim();
      }
      if (section === 'web') {
        s.webListen = $('webListen').value.trim();
        s.webAllowedHosts = $('webHosts')
          .value.split(',')
          .map((x) => x.trim())
          .filter(Boolean);
        s.webAllowedSubnets = $('webSubnets')
          .value.split(/[\s,]+/)
          .map((x) => x.trim())
          .filter(Boolean);
      }
      const addressChanged = s.webListen !== getState().settings.webListen;
      if (
        addressChanged &&
        !(await confirmPanel(
          'Адрес панели изменится сразу после сохранения. Возможно, потребуется открыть новый адрес и заново войти. Проверьте доступность адреса с этого устройства. Продолжить?',
          { title: 'Смена адреса панели', accept: 'Сохранить' },
        ))
      )
        return;
      if (
        getState().core?.running &&
        s.logLevel !== getState().settings.logLevel &&
        !(await confirmApply())
      )
        return;
      if (settingsRevision !== savedRevision) {
        $('settingsSaveFeedback').textContent =
          'Настройки изменились. Проверьте их и сохраните снова.';
        $('settingsSaveFeedback').className = 'settings-save-feedback error';
        return;
      }
      const restoreLabel = busyLabel(operationButton, 'Сохранение…');
      try {
        const result = await api('/api/settings', {
          method: 'POST',
          body: JSON.stringify(s),
        });
        if (settingsRevision === savedRevision) settingsDirty = false;
        if (result.webListenChanged) {
          const raw = s.webListen;
          let host, port;
          if (raw.startsWith('[')) {
            const i = raw.indexOf(']');
            host = raw.slice(1, i);
            port = raw.slice(i + 2);
          } else {
            const i = raw.lastIndexOf(':');
            host = raw.slice(0, i);
            port = raw.slice(i + 1);
          }
          if (host === '0.0.0.0' || host === '::')
            host = location.hostname.replace(/^\[|\]$/g, '');
          const dest = new URL(location.href);
          dest.hostname = host.includes(':') ? '[' + host + ']' : host;
          dest.port = port;
          const warn = () => {
            $('settingsSaveFeedback').textContent =
              'Адрес сохранён: ' +
              dest.href +
              '. Новые изменения ещё не сохранены. Скопируйте их перед переходом на новый адрес.';
            $('settingsSaveFeedback').className =
              'settings-save-feedback error';
          };
          if (settingsRevision !== savedRevision) {
            warn();
            return;
          }
          toast('Адрес изменён. Открываем панель по новому адресу…');
          setTimeout(() => {
            if (settingsRevision !== savedRevision) {
              warn();
              return;
            }
            location.href = dest.href;
          }, 600);
          return;
        }
        const restarted =
          !!getState().core?.running &&
          s.logLevel !== getState().settings.logLevel;
        await refresh();
        const newer = settingsRevision !== savedRevision;
        $('settingsSaveFeedback').textContent = newer
          ? 'Отправленная версия сохранена. Новые изменения ещё не сохранены.'
          : restarted
            ? 'Настройки сохранены, ядро перезапущено'
            : 'Настройки сохранены';
        $('settingsSaveFeedback').className =
          'settings-save-feedback ' + (newer ? 'error' : 'success');
      } catch (err) {
        $('settingsSaveFeedback').textContent = err.message;
        $('settingsSaveFeedback').className = 'settings-save-feedback error';
      } finally {
        restoreLabel();
      }
    } finally {
      if (operationButton) operationButton.disabled = false;
      settingsSaving = false;
    }
  }

  return Object.freeze({
    save: saveSettings,
    markDirty,
    clearDirty,
    isDirty: () => settingsDirty,
    isSaving: () => settingsSaving,
  });
}
const settingsUI = createSettingsUI({
  $,
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState: () => state,
  refresh,
  toast,
});
// Styled selects use the native select as the source of truth.
function createPanelSelectUI() {
  // Styled selects keep the original <select> as the single source of truth.
  let panelOpenSelect = null;
  function enhancePanelSelect(select) {
    if (select.dataset.panelEnhanced || select.multiple) return;
    select.dataset.panelEnhanced = '1';
    const wrap = document.createElement('span');
    wrap.className = 'panel-select';
    select.parentNode.insertBefore(wrap, select);
    wrap.appendChild(select);
    select.classList.add('panel-select-native');
    select.tabIndex = -1;
    select.setAttribute('aria-hidden', 'true');
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'panel-select-button';
    button.setAttribute('aria-haspopup', 'listbox');
    button.setAttribute('aria-expanded', 'false');
    wrap.appendChild(button);
    const popup = document.createElement('div');
    popup.className = 'panel-select-menu hidden';
    popup.setAttribute('role', 'listbox');
    document.body.appendChild(popup);
    popup._owner = select;
    select._panelPopup = popup;
    const renderOption = (container, option) => {
      container.replaceChildren();
      if (!option) {
        container.textContent = 'Выберите';
        return;
      }
      if (!option.dataset.outboundType) {
        container.textContent = option.textContent;
        return;
      }
      const content = document.createElement('span');
      content.className = 'outbound-option-content';
      const name = document.createElement('span');
      name.className = 'outbound-option-name';
      name.textContent = option.dataset.outboundName;
      const badge = document.createElement('span');
      badge.className = 'outbound-protocol-badge';
      if (
        option.dataset.outboundGroup === 'urltest' ||
        option.dataset.badgeAccent === 'urltest'
      )
        badge.classList.add('outbound-group-urltest');
      else if (
        option.dataset.outboundGroup === 'fallback' ||
        option.dataset.badgeAccent === 'fallback'
      )
        badge.classList.add('outbound-group-fallback');
      badge.textContent = option.dataset.outboundType;
      content.append(name, badge);
      if (option.dataset.outboundDisabled) {
        const status = document.createElement('span');
        status.className = 'outbound-option-disabled';
        status.textContent = '(выкл)';
        content.append(status);
      }
      container.append(content);
    };
    const sync = () => {
      const option = select.selectedOptions[0];
      renderOption(button, option);
      button.disabled = select.disabled;
      const label = select.closest('label')?.childNodes[0]?.textContent?.trim();
      button.setAttribute(
        'aria-label',
        [label, option?.textContent || 'Выберите'].filter(Boolean).join(': '),
      );
    };
    const position = () => {
      const r = button.getBoundingClientRect();
      popup.style.width = Math.max(r.width, 180) + 'px';
      popup.style.left =
        Math.max(8, Math.min(r.left, innerWidth - Math.max(r.width, 180) - 8)) +
        'px';
      const below = Math.max(0, innerHeight - r.bottom - 13),
        above = Math.max(0, r.top - 13);
      // All eight manual protocols fit without a nested scrollbar whenever the
      // viewport is tall enough. On very short screens retain a bounded fallback.
      if (select.id === 'newProfileType') {
        popup.style.maxHeight = Math.max(0, innerHeight - 16) + 'px';
        const h = popup.getBoundingClientRect().height;
        const desired =
          below >= h ? r.bottom + 5 : above >= h ? r.top - h - 5 : r.bottom + 5;
        popup.style.top =
          Math.max(8, Math.min(desired, innerHeight - h - 8)) + 'px';
        return;
      }
      const wanted = Math.min(popup.scrollHeight, 280),
        openAbove = below < wanted && above > below,
        available = openAbove ? above : below;
      popup.style.maxHeight = Math.max(0, Math.min(280, available)) + 'px';
      const height = popup.getBoundingClientRect().height;
      popup.style.top =
        (openAbove ? Math.max(8, r.top - height - 5) : r.bottom + 5) + 'px';
    };
    const close = (focus = false) => {
      popup.classList.add('hidden');
      button.setAttribute('aria-expanded', 'false');
      if (panelOpenSelect?.button === button) panelOpenSelect = null;
      if (focus) button.focus();
    };
    const options = () => Array.from(select.options);
    const choose = (i) => {
      if (!options()[i] || options()[i].disabled) return;
      select.selectedIndex = i;
      sync();
      select.dispatchEvent(new Event('change', { bubbles: true }));
      close(true);
    };
    const show = () => {
      if (select.disabled) return;
      if (panelOpenSelect) panelOpenSelect.close();
      const host = select.closest('dialog[open]') || document.body;
      if (popup.parentNode !== host) host.appendChild(popup);
      popup.innerHTML = '';
      options().forEach((option, i) => {
        const el = document.createElement('button');
        el.type = 'button';
        el.className = 'panel-select-option';
        el.setAttribute('role', 'option');
        el.setAttribute('aria-selected', String(option.selected));
        el.disabled = option.disabled;
        renderOption(el, option);
        el.onclick = () => choose(i);
        popup.appendChild(el);
      });
      popup.classList.remove('hidden');
      button.setAttribute('aria-expanded', 'true');
      panelOpenSelect = { button, popup, close, position };
      position();
      const selected = popup.querySelector('[aria-selected="true"]');
      if (selected) selected.scrollIntoView({ block: 'nearest' });
    };
    button.onclick = () =>
      panelOpenSelect?.button === button ? close() : show();
    const label = select.closest('label');
    if (label)
      label.addEventListener('click', (e) => {
        if (!wrap.contains(e.target)) {
          e.preventDefault();
          button.focus();
          button.click();
        }
      });
    button.onkeydown = (e) => {
      if (['ArrowDown', 'ArrowUp', 'Enter', ' '].includes(e.key)) {
        e.preventDefault();
        if (!panelOpenSelect || panelOpenSelect.button !== button) {
          show();
          if (e.key === 'ArrowDown' || e.key === 'ArrowUp')
            popup.querySelector('[aria-selected="true"]')?.focus();
        } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
          const els = Array.from(
            popup.querySelectorAll('button:not(:disabled)'),
          );
          (e.key === 'ArrowDown' ? els[0] : els[els.length - 1])?.focus();
        }
      }
    };
    popup.onkeydown = (e) => {
      const els = Array.from(popup.querySelectorAll('button:not(:disabled)'));
      let i = els.indexOf(document.activeElement);
      if (e.key === 'Escape') {
        e.preventDefault();
        close(true);
      } else if (['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) {
        e.preventDefault();
        i =
          e.key === 'Home'
            ? 0
            : e.key === 'End'
              ? els.length - 1
              : (i + (e.key === 'ArrowDown' ? 1 : -1) + els.length) %
                els.length;
        els[i]?.focus();
      } else if (e.key === 'Tab') close();
    };
    select.addEventListener('change', sync);
    // Programmatic assignments in render() must also update the styled label.
    const descriptor = Object.getOwnPropertyDescriptor(
      HTMLSelectElement.prototype,
      'value',
    );
    Object.defineProperty(select, 'value', {
      configurable: true,
      get() {
        return descriptor.get.call(this);
      },
      set(v) {
        descriptor.set.call(this, v);
        sync();
      },
    });
    sync();
  }
  function installPanelSelects() {
    const scan = (node) => {
      if (node.nodeType !== 1) return;
      if (node.matches?.('select')) enhancePanelSelect(node);
      node.querySelectorAll?.('select').forEach(enhancePanelSelect);
    };
    scan(document.body);
    const cleanup = (select) => {
      if (!select.isConnected && select._panelPopup) {
        if (panelOpenSelect?.popup === select._panelPopup)
          panelOpenSelect.close();
        select._panelPopup.remove();
        select._panelPopup = null;
      }
    };
    const removed = (node) => {
      if (node.nodeType !== 1) return;
      if (node.matches?.('select[data-panel-enhanced]')) cleanup(node);
      node.querySelectorAll?.('select[data-panel-enhanced]').forEach(cleanup);
    };
    new MutationObserver((records) => {
      for (const record of records) {
        for (const node of record.addedNodes) if (node.isConnected) scan(node);
        for (const node of record.removedNodes) removed(node);
      }
    }).observe(document.body, { childList: true, subtree: true });
    document.addEventListener('pointerdown', (e) => {
      if (
        panelOpenSelect &&
        !panelOpenSelect.button.contains(e.target) &&
        !panelOpenSelect.popup.contains(e.target)
      )
        panelOpenSelect.close();
    });
    document.addEventListener(
      'close',
      (e) => {
        if (
          e.target instanceof HTMLDialogElement &&
          panelOpenSelect &&
          e.target.contains(panelOpenSelect.popup)
        )
          panelOpenSelect.close();
      },
      true,
    );
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape' && panelOpenSelect) {
        e.preventDefault();
        panelOpenSelect.close(true);
      }
    });
    window.addEventListener('resize', () => panelOpenSelect?.position());
    document.addEventListener(
      'scroll',
      () => panelOpenSelect?.position(),
      true,
    );
  }
  return Object.freeze({
    install: installPanelSelects,
    getOpenSelect: () => panelOpenSelect,
  });
}
const panelSelectUI = createPanelSelectUI();
// Entry editor, validation and runtime status own their mutable state.
function createInboundUI({
  $,
  addFieldHelp,
  addInboundHelp,
  api,
  apiLive,
  applyPanelOrder,
  busyLabel,
  clearFieldIssue,
  confirmApply,
  confirmPanel,
  endpointIcon,
  esc,
  getLiveGeneration,
  getOpenSelect,
  getState,
  inboundHelp,
  liveCache,
  liveReady,
  liveRecent,
  panelOrderedItems,
  refresh,
  setText,
  showFieldIssue,
  targetOptions,
  testInbound,
  toast,
  updateTestLimitUI,
}) {
  function inboundsFromSettings() {
    const s = getState().settings;
    if (Array.isArray(s.inbounds)) return structuredClone(s.inbounds);
    return [
      { id: 'socks-in', name: 'SOCKS5', type: 'socks', ...s.socks },
      {
        id: 'tun-in',
        name: 'TUN',
        type: 'tun',
        ...s.tun,
        autoRedirect: !!s.tun?.autoRoute && !!s.tun?.autoRedirect,
      },
    ];
  }
  let inboundDraft = [],
    inboundDirty = false;
  let inboundRenderKey = '';
  const inboundExpanded = new Set();
  function inboundEndpoint(v) {
    return v.type === 'tun'
      ? v.address || 'адрес не задан'
      : (v.listen || '127.0.0.1') + ':' + (v.port || '—');
  }
  function inboundBadge(v) {
    return v.type === 'tun' ? v.interfaceName || 'TUN' : 'SOCKS5';
  }
  // Status polling owns its request; panel snapshots and current draft are injected.
  function createInboundStatusUI({
    $,
    apiLive,
    getDraft,
    getLiveGeneration,
    liveCache,
    liveReady,
    setText,
  }) {
    function formatTrafficBytes(value) {
      const n = Number(value);
      if (!Number.isFinite(n) || n < 0) return 'нет данных';
      const units = ['Б', 'КБ', 'МБ', 'ГБ', 'ТБ'];
      let v = n,
        i = 0;
      while (v >= 1000 && i < units.length - 1) {
        v /= 1000;
        i++;
      }
      return (
        (i === 0
          ? String(Math.round(v))
          : v.toFixed(1).replace(/\.0$/, '').replace('.', ',')) +
        ' ' +
        units[i]
      );
    }
    // Reserve the same line height while counters refresh to avoid card movement.
    function inboundStatusReserve() {
      return '<span class="runtime-reserve" aria-hidden="true">С запуска ядра: принято от клиента 88888888,8 ТБ · отдано клиенту 88888888,8 ТБ</span>';
    }
    let inboundStatusInFlight = null;
    function paintInboundStatus(stats) {
      document.querySelectorAll('[data-monitor]').forEach((el) => {
        const item = getDraft().find((x) => x.id === el.dataset.monitor),
          v = stats[el.dataset.monitor];
        if (item?.monitorOutbound && v?.monitorStatus)
          setText(el, 'Контроль выхода: ' + v.monitorStatus);
        else if (!item?.monitorOutbound) setText(el, '');
      });
      document.querySelectorAll('[data-nat]').forEach((el) => {
        const item = getDraft().find((x) => x.id === el.dataset.nat),
          v = stats[el.dataset.nat];
        if (item?.type === 'tun' && v?.clientNat)
          setText(el, 'NAT клиентов: ' + v.clientNat);
        else setText(el, '');
      });
      document.querySelectorAll('[data-runtime]').forEach((el) => {
        const item = getDraft().find((x) => x.id === el.dataset.runtime),
          v = stats[el.dataset.runtime];
        let text;
        if (!item || !v) text = 'Новый или несохранённый вход';
        else if (!v.active) text = 'В активном ядре вход не запущен';
        else
          text = v.countersKnown
            ? `С запуска ядра: принято от клиента ${formatTrafficBytes(v.rxBytes)} · отдано клиенту ${formatTrafficBytes(v.txBytes)}`
            : 'Трафик с запуска ядра: нет данных';
        // Only traffic-number changes are throttled. State changes and counter resets
        // are shown immediately; never change collection or underlying counters.
        const kind =
          !item || !v
            ? 'missing'
            : !v.active
              ? 'inactive'
              : v.countersKnown
                ? 'counters'
                : 'unknown';
        const rx = Number(v?.rxBytes) || 0,
          tx = Number(v?.txBytes) || 0,
          now = performance.now();
        const reset =
          kind === 'counters' &&
          el._inboundKind === 'counters' &&
          (rx < el._inboundSeenRX || tx < el._inboundSeenTX);
        el._inboundSeenRX = rx;
        el._inboundSeenTX = tx;
        if (
          kind === 'counters' &&
          el._inboundKind === kind &&
          !reset &&
          now - el._inboundPaintAt < 15000
        )
          return;
        setText(el, text);
        el._inboundKind = kind;
        el._inboundPaintAt = now;
        el._inboundRX = rx;
        el._inboundTX = tx;
      });
    }
    async function loadInboundStatus() {
      if (!liveReady()) return;
      if (inboundStatusInFlight) return inboundStatusInFlight;
      const generation = getLiveGeneration();
      const request = (async () => {
        try {
          const stats = await apiLive('/api/inbound-status');
          if (generation !== getLiveGeneration() || !liveReady()) return;
          liveCache.inbound = { data: stats, at: Date.now() };
          if ($('tab-mapping').classList.contains('active')) {
            paintInboundStatus(stats);
            setText($('inboundFreshness'), '');
          }
        } catch (e) {
          if (generation === getLiveGeneration()) {
            if (liveReady() && $('tab-mapping').classList.contains('active')) {
              if (liveCache.inbound) {
                setText(
                  $('inboundFreshness'),
                  'Не удалось обновить · снимок на ' +
                    new Date(liveCache.inbound.at).toLocaleTimeString('ru-RU'),
                );
              } else {
                document.querySelectorAll('[data-runtime]').forEach((el) => {
                  setText(el, 'Не удалось проверить состояние');
                  el._inboundKind = null;
                });
                setText($('inboundFreshness'), 'Состояние недоступно');
              }
            }
          }
        } finally {
          inboundStatusInFlight = null;
          if (
            generation !== getLiveGeneration() &&
            liveReady() &&
            $('tab-mapping').classList.contains('active')
          )
            loadInboundStatus();
        }
      })();
      inboundStatusInFlight = request;
      return request;
    }
    setInterval(() => {
      if (!document.hidden && $('tab-mapping').classList.contains('active'))
        loadInboundStatus();
    }, 5000);
    return Object.freeze({
      paint: paintInboundStatus,
      load: loadInboundStatus,
      reserve: inboundStatusReserve,
    });
  }
  const inboundStatusUI = createInboundStatusUI({
    $,
    apiLive,
    getDraft: () => inboundDraft,
    getLiveGeneration,
    liveCache,
    liveReady,
    setText,
  });
  function updateMappingFooter() {
    const saved = inboundsFromSettings();
    const changed = [
      ...document.querySelectorAll('#inboundList [data-index]'),
    ].some((card) => {
      const item = inboundDraft[Number(card.dataset.index)],
        old = saved.find((x) => x.id === item?.id),
        select = card.querySelector('[data-field="target"]');
      return old && select && select.value !== (old.target || 'direct');
    });
    $('mappingFooter').classList.toggle('hidden', !changed);
    return changed;
  }
  function renderInbounds() {
    if (inboundDirty) {
      collectInboundCards();
    } else {
      inboundDraft = inboundsFromSettings();
    }
    drawInboundCards();
    updateMappingFooter();
    const statuses = getState().outboundMonitor || {};
    for (const item of inboundDraft) {
      const node = document.querySelector(
        `[data-monitor="${CSS.escape(item.id)}"]`,
      );
      if (node)
        setText(
          node,
          item.monitorOutbound
            ? `Контроль выхода: ${statuses[item.id] || 'ожидание проверки'}`
            : '',
        );
    }
  }
  function drawInboundCards() {
    const key = JSON.stringify([
      inboundDraft,
      [...inboundExpanded],
      getState().profiles.map((p) => [p.id, p.name, p.type, p.enabled]),
      getState().settings.groups,
    ]);
    if (key === inboundRenderKey) {
      applyPanelOrder('inbounds');
      return;
    }
    inboundRenderKey = key;
    const list = $('inboundList');
    if (!inboundDraft.length) {
      list.innerHTML =
        '<div class="card hint">Входов пока нет. Добавьте TUN или SOCKS5.</div>';
      return;
    }
    const markup = panelOrderedItems(
      'inbounds',
      inboundDraft.map((v, i) => ({ ...v, _renderIndex: i })),
    )
      .map((v) => {
        const i = v._renderIndex;
        return `<div class="card inbound-card" data-inbound-id="${esc(v.id)}" data-index="${i}">
 <div class="inbound-heading"><div class="overview-icon ${v.type === 'tun' ? 'purple' : 'blue'}" aria-hidden="true">${endpointIcon(v.type)}</div><div class="inbound-heading-text"><div class="inbound-title-line"><h2 class="inbound-title">${esc(v.name || (v.type === 'tun' ? 'TUN' : 'SOCKS5'))}</h2><span class="inbound-type">${esc(inboundBadge(v))}</span></div><p class="inbound-endpoint-text">${esc(inboundEndpoint(v))}</p></div><label class="inbound-enabled switch-wrap"><input data-field="enabled" type="checkbox" role="switch" aria-label="Включить или выключить ${esc(v.name || inboundBadge(v))}" ${v.enabled ? 'checked' : ''}><span class="switch-track" aria-hidden="true"></span></label></div>
 <div class="inbound-compact-route"><label>Привязанный выход<select data-field="target">${targetOptions(v.target || 'direct')}</select></label></div>
 <div class="inbound-runtime hint">${inboundStatusUI.reserve(v.type, v.type === 'tun')}<span class="runtime-value" data-runtime="${esc(v.id)}">Состояние: проверяем…</span><span class="runtime-value" data-monitor="${esc(v.id)}"></span><span class="runtime-value" data-nat="${esc(v.id)}"></span></div>
 <div class="inbound-actions"><button class="small ghost inbound-expand" type="button">Изменить вход</button><button class="small ghost inbound-test" type="button">Проверить выход</button><button class="small danger inbound-delete" type="button">Удалить</button></div></div>`;
      })
      .join('');
    const template = document.createElement('template');
    template.innerHTML = markup;
    const old = new Map(
      [...list.querySelectorAll(':scope > .inbound-card')].map((card) => [
        card.dataset.inboundId,
        card,
      ]),
    );
    let index = 0;
    for (const candidate of [...template.content.children]) {
      const id = candidate.dataset.inboundId,
        previous = old.get(id),
        signature = candidate.innerHTML;
      let node = candidate;
      if (previous && previous._inboundMarkup === signature) {
        node = previous;
        node.dataset.index = candidate.dataset.index;
        old.delete(id);
      } else {
        candidate._inboundMarkup = signature;
        if (previous) {
          previous.replaceWith(candidate);
          old.delete(id);
        }
      }
      const current = list.children[index];
      if (current !== node) list.insertBefore(node, current || null);
      index++;
    }
    for (const node of old.values()) node.remove();
    while (list.children.length > index) list.lastElementChild.remove();
    applyPanelOrder('inbounds');
    addInboundHelp();
    if (liveRecent(liveCache.inbound))
      inboundStatusUI.paint(liveCache.inbound.data);
    updateTestLimitUI();
    inboundStatusUI.load();
  }
  function collectInboundCards() {
    document.querySelectorAll('#inboundList [data-index]').forEach((card) => {
      const v = inboundDraft[Number(card.dataset.index)];
      card.querySelectorAll('[data-field]').forEach((el) => {
        v[el.dataset.field] =
          el.type === 'checkbox'
            ? el.checked
            : el.type === 'number'
              ? Number(el.value)
              : el.value;
      });
    });
  }
  function addInbound(type) {
    collectInboundCards();
    const previousDirty = inboundDirty;
    const id =
      'in-' +
      Date.now().toString(36) +
      '-' +
      Math.random().toString(36).slice(2, 8);
    const usedNames = new Set(
      inboundDraft.filter((x) => x.type === 'tun').map((x) => x.interfaceName),
    );
    const usedPorts = new Set(
      inboundDraft.filter((x) => x.type === 'socks').map((x) => Number(x.port)),
    );
    let n = 0;
    while (usedNames.has(`tun${n}`)) n++;
    let port = 1080;
    while (port <= 65535 && usedPorts.has(port)) port++;
    const usedNetworks = new Set();
    for (const x of inboundDraft.filter((x) => x.type === 'tun'))
      for (const cidr of (x.address || '').split(/[ ,\s]+/)) {
        const m = cidr.match(/^(172)\.(31)\.(\d+)\.(\d+)\/(\d+)$/);
        if (m) {
          const ip =
            (172 * 16777216 +
              31 * 65536 +
              Number(m[3]) * 256 +
              Number(m[4])) >>>
            0;
          const bits = Number(m[5]);
          if (bits >= 0 && bits <= 32)
            usedNetworks.add(JSON.stringify([ip, bits]));
        }
      }
    let address = '';
    for (let i = 0; i < 16384; i++) {
      let third = 255 - Math.floor(i / 64),
        fourth = (i % 64) * 4 + 1,
        ip = (172 * 16777216 + 31 * 65536 + third * 256 + fourth) >>> 0;
      let collision = [...usedNetworks].some((x) => {
        const [other, bits] = JSON.parse(x),
          common = Math.min(bits, 30),
          mask = common === 0 ? 0 : (0xffffffff << (32 - common)) >>> 0;
        return (ip & mask) === (other & mask);
      });
      if (!collision) {
        address = `172.31.${third}.${fourth}/30`;
        break;
      }
    }
    if ((type === 'tun' && !address) || (type === 'socks' && port > 65535)) {
      toast('Нет свободного адреса или порта для нового входа', true);
      return;
    }
    inboundDraft.push(
      type === 'tun'
        ? {
            id,
            name: `TUN ${n + 1}`,
            type,
            enabled: false,
            target: 'direct',
            interfaceName: `tun${n}`,
            address,
            mtu: 1500,
            stack: 'gvisor',
            autoRoute: false,
            autoRedirect: false,
            strictRoute: false,
          }
        : {
            id,
            name: `SOCKS5 ${port}`,
            type,
            enabled: false,
            target: 'direct',
            listen: '127.0.0.1',
            port,
            username: '',
            password: '',
          },
    );
    inboundDirty = true;
    drawInboundCards();
    openInboundEditor(inboundDraft.length - 1, true, previousDirty);
  }
  let inboundEditor = null;
  function openInboundEditor(
    index,
    isNew = false,
    previousDirty = inboundDirty,
  ) {
    collectInboundCards();
    const v = inboundDraft[index];
    if (!v) return;
    inboundEditor = {
      index,
      id: v.id,
      isNew,
      priorDirty: previousDirty,
      previousFocus: document.activeElement,
      appInert: $('app').inert,
    };
    const fields = $('inboundEditorFields');
    $('inboundEditorTitle').textContent =
      (isNew ? 'Новый вход: ' : 'Параметры входа: ') +
      (v.type === 'tun' ? 'TUN' : 'SOCKS5');
    $('inboundEditorError').textContent = '';
    $('inboundEditorPending').classList.toggle('hidden', !previousDirty);
    fields.innerHTML = `<label>Название<input data-editor="name" value="${esc(v.name || '')}"></label>${v.type === 'tun' ? `<div class="grid2"><label>Имя интерфейса<input data-editor="interfaceName" value="${esc(v.interfaceName || '')}" placeholder="tun0"></label><label>Адреса CIDR<input data-editor="address" value="${esc(v.address || '')}" placeholder="172.31.250.1/30"></label><label>MTU<input data-editor="mtu" type="number" min="576" max="9000" value="${esc(v.mtu || 1500)}"></label><label>Сетевой стек<select data-editor="stack">${['gvisor', 'system', 'mixed'].map((x) => `<option value="${x}" ${x === (v.stack || 'gvisor') ? 'selected' : ''}>${x}</option>`).join('')}</select></label></div><p class="hint">При запуске ядро создаёт интерфейс. Используйте его имя в настройках маршрутизации.</p><label class="check"><input data-editor="blockUDP443" type="checkbox" ${v.blockUDP443 ? 'checked' : ''}> Блокировать UDP/443 на этом TUN</label><p class="hint">Блокирует любой UDP к порту 443, не только QUIC. Клиент может перейти на TCP, но это не гарантировано. Другие входы не затрагиваются; активные соединения при применении прервутся.</p>` : `<div class="grid2"><label>Адрес прослушивания<input data-editor="listen" value="${esc(v.listen || '')}" placeholder="127.0.0.1"></label><label>Порт<input data-editor="port" type="number" min="1" max="65535" value="${esc(v.port || 1080)}"></label><label>Логин (необязательно)<input data-editor="username" autocomplete="off" value="${esc(v.username || '')}"></label><label>Пароль (необязательно)<input data-editor="password" type="password" autocomplete="new-password" value="${esc(v.password || '')}"></label></div><p class="hint">Для авторизации укажите и логин, и пароль. 0.0.0.0 открывает SOCKS сети.</p><label class="check"><input data-editor="sniff" type="checkbox" ${v.sniff ? 'checked' : ''}> Определять домены из трафика</label><p class="hint">Попытка распознать HTTP Host, TLS SNI и другие протоколы для статистики. Не все домены доступны; возможны задержки и особенности совместимости.</p>`}`;
    fields.insertAdjacentHTML(
      'beforeend',
      `<label class="check"><input data-editor="monitorOutbound" type="checkbox" ${v.monitorOutbound ? 'checked' : ''}> Контролировать доступность выхода</label><p class="hint">${v.type === 'tun' ? 'После двух неудачных проверок выключает TUN, после двух успешных включает обратно. Изменения выполняются без перезапуска ядра.' : 'Показывает доступность привязанного выхода; порт SOCKS5 остаётся открытым. Если включено определение интерфейса Keenetic, управляет им для переключения mt-c.'} Работает с отдельным профилем или группой Fallback/URLTest; Direct и Block не поддерживаются. Для группы достаточно одного работающего участника. Проверка может отличаться от текущего выбора самой группы. Сбой тестовых сайтов может привести к неверному результату.</p>`,
    );
    if (v.type === 'socks')
      fields.insertAdjacentHTML(
        'beforeend',
        `<label class="check"><input data-editor="monitorAuto" type="checkbox" ${v.monitorAuto ? 'checked' : ''}> Автоматически определить интерфейс клиента Keenetic</label><label>Или укажите интерфейс вручную<input data-editor="monitorInterface" value="${esc(v.monitorInterface || '')}" placeholder="например, t2s0"></label><p class="hint">Автопоиск сопоставляет адрес и порт SOCKS5 и работает только при единственном совпадении. При отсутствии или неоднозначности совпадения интерфейс не переключается. При включённом контроле панель выключит его после двух ошибок и включит после двух успешных проверок. IPv6-адреса и маршруты могут не восстановиться; используйте только если IPv6 через него не нужен.</p>`,
      );
    if (v.type === 'socks') {
      const auto = fields.querySelector('[data-editor="monitorAuto"]'),
        manual = fields.querySelector('[data-editor="monitorInterface"]');
      auto.addEventListener('change', () => {
        if (auto.checked) manual.value = '';
      });
      manual.addEventListener('input', () => {
        if (manual.value) auto.checked = false;
      });
    }
    fields.insertAdjacentHTML(
      'beforeend',
      `<label>Ожидание сниффера<select data-editor="sniffTimeout">${[
        ['', 'По умолчанию ядра'],
        ['300ms', '300 мс'],
        ['500ms', '500 мс'],
        ['1s', '1 секунда'],
        ['2s', '2 секунды'],
      ]
        .map(
          ([value, label]) =>
            `<option value="${value}" ${(v.sniffTimeout || '') === value ? 'selected' : ''}>${label}</option>`,
        )
        .join(
          '',
        )}</select></label><p class="hint">Для TUN и включённого сниффера SOCKS5. Увеличение может помочь при медленной передаче, но способно задержать некоторые соединения. Не раскрывает домен при ECH.</p>`,
    );
    fields
      .querySelectorAll('[data-editor]')
      .forEach((el) => addFieldHelp(el, inboundHelp[el.dataset.editor]));
    $('app').inert = true;
    $('inboundModal').classList.remove('hidden');
    $('inboundModal').querySelector('.modal-card').scrollTop = 0;
    fields.querySelector('input')?.focus();
  }
  async function closeInboundEditor(saved = false) {
    if (!inboundEditor || (!saved && inboundEditor.saving)) return;
    if (
      !saved &&
      inboundEditor.dirty &&
      !(await confirmPanel('Отменить несохранённые изменения входа?', {
        title: 'Несохранённый вход',
        accept: 'Отменить изменения',
      }))
    )
      return;
    if (!inboundEditor) return;
    const e = inboundEditor;
    inboundEditor = null;
    $('inboundModal').classList.add('hidden');
    $('app').inert = e.appInert;
    if (e.isNew && !saved) {
      inboundDraft = inboundDraft.filter((x) => x.id !== e.id);
      inboundDirty = e.priorDirty;
      inboundRenderKey = '';
      drawInboundCards();
    }
    if (e.previousFocus?.isConnected) e.previousFocus.focus();
  }
  async function saveInboundEditor() {
    if (!inboundEditor || inboundEditor.saving) return;
    const editor = inboundEditor;
    const old = structuredClone(inboundDraft[editor.index]);
    const candidate = structuredClone(old);
    $('inboundEditorFields')
      .querySelectorAll('[data-editor]')
      .forEach((el) => {
        candidate[el.dataset.editor] =
          el.type === 'checkbox'
            ? el.checked
            : el.type === 'number'
              ? Number(el.value)
              : el.value;
      });
    const candidateList = structuredClone(inboundDraft);
    candidateList[editor.index] = candidate;
    const issues = inboundLocalIssues(candidateList).issues.filter(
      (x) => x.i === editor.index,
    );
    $('inboundEditorError').textContent = issues.map((x) => x.text).join(' ');
    $('inboundEditorFields')
      .querySelectorAll('[aria-invalid]')
      .forEach(clearFieldIssue);
    for (const issue of issues)
      showFieldIssue(
        $('inboundEditorFields').querySelector(`[data-editor="${issue.key}"]`),
        issue.text,
      );
    if (issues.length) return;
    inboundDraft[editor.index] = candidate;
    inboundDirty = true;
    editor.saving = true;
    $('inboundEditorSave').disabled = true;
    try {
      const ok = await saveMapping();
      if (ok) {
        closeInboundEditor(true);
      } else if (inboundEditor === editor) {
        inboundDraft[editor.index] = old;
        inboundDirty = editor.isNew || editor.priorDirty;
        if ($('mappingError').textContent)
          $('inboundEditorError').textContent = $('mappingError').textContent;
      }
    } finally {
      editor.saving = false;
      $('inboundEditorSave').disabled = false;
    }
  }
  function inboundLocalIssues(items) {
    const issues = [],
      warn = [],
      seenTun = new Map(),
      seenSocks = [];
    const add = (i, key, text) => issues.push({ i, key, text });
    items.forEach((v, i) => {
      if (!v.enabled) return;
      const label = v.name || v.id || 'Вход ' + (i + 1);
      const profile = getState().profiles.find((p) => p.id === v.target),
        group = (getState().settings.groups || []).find(
          (g) => 'group:' + g.id === v.target,
        );
      if (
        !['direct', 'block', ''].includes(v.target || '') &&
        !group &&
        (!profile || !profile.enabled)
      )
        add(
          i,
          'target',
          `«${label}»: исходящий профиль ${profile ? 'выключен' : 'не найден'}.`,
        );
      if (v.monitorAuto && v.monitorInterface)
        add(
          i,
          'monitorAuto',
          `«${label}»: выберите автопоиск или ручной интерфейс.`,
        );
      if (
        v.monitorInterface &&
        (v.type !== 'socks' || !/^t2s[0-9]{1,12}$/.test(v.monitorInterface))
      )
        add(i, 'monitorInterface', `«${label}»: укажите имя вида t2s0.`);
      if (
        v.monitorInterface &&
        items.some(
          (x, j) =>
            j !== i &&
            (x.monitorInterface === v.monitorInterface ||
              (x.type === 'tun' && x.interfaceName === v.monitorInterface)),
        )
      )
        add(
          i,
          'monitorInterface',
          `«${label}»: интерфейс уже назначен другому входу.`,
        );
      if (v.monitorOutbound && !group && (!profile || !profile.enabled))
        add(
          i,
          'monitorOutbound',
          `«${label}»: выберите включённый исходящий профиль или группу.`,
        );
      if (
        v.monitorOutbound &&
        group &&
        (!group.profiles?.length ||
          group.profiles.some(
            (id) => !getState().profiles.some((p) => p.id === id && p.enabled),
          ))
      )
        add(
          i,
          'monitorOutbound',
          `«${label}»: группа пуста или содержит недоступный профиль.`,
        );
      if (
        v.monitorOutbound &&
        v.type === 'tun' &&
        (v.autoRoute || v.autoRedirect || v.strictRoute)
      )
        add(
          i,
          'monitorOutbound',
          `«${label}»: контроль TUN с системными маршрутами пока не поддерживается.`,
        );
      if (
        v.monitorOutbound &&
        v.type === 'tun' &&
        String(v.address || '').includes(':')
      )
        add(
          i,
          'monitorOutbound',
          `«${label}»: контроль TUN с IPv6 пока не поддерживается.`,
        );
      if (v.type === 'socks') {
        const port = Number(v.port),
          host = (v.listen || '0.0.0.0').trim();
        if (!Number.isInteger(port) || port < 1 || port > 65535)
          add(i, 'port', `«${label}»: порт SOCKS должен быть от 1 до 65535.`);
        for (const prev of seenSocks) {
          if (
            port === prev.port &&
            (host === prev.host ||
              ['0.0.0.0', '::'].includes(host) ||
              ['0.0.0.0', '::'].includes(prev.host))
          )
            add(
              i,
              'port',
              `«${label}»: адрес или порт SOCKS конфликтует с другим входом.`,
            );
        }
        seenSocks.push({ port, host });
        if (!!v.username !== !!v.password)
          add(i, 'username', `«${label}»: укажите и логин, и пароль SOCKS.`);
        if (!v.username && !v.password && !['127.0.0.1', '::1'].includes(host))
          warn.push(
            `«${label}»: SOCKS может быть доступен по сети без авторизации.`,
          );
      }
      if (v.type === 'tun') {
        const name = (v.interfaceName || '').trim();
        if (!name) add(i, 'interfaceName', `«${label}»: укажите имя TUN.`);
        else if (seenTun.has(name))
          add(
            i,
            'interfaceName',
            `«${label}»: имя TUN уже используется другим входом.`,
          );
        else seenTun.set(name, i);
        if (!(v.address || '').trim())
          add(i, 'address', `«${label}»: укажите адрес TUN в формате CIDR.`);
        let mtu = Number(v.mtu) || 1500;
        if (!Number.isInteger(mtu) || mtu < 576 || mtu > 9000)
          add(i, 'mtu', `«${label}»: MTU должен быть от 576 до 9000.`);
        if (v.autoRedirect && !v.autoRoute)
          add(
            i,
            'autoRedirect',
            `«${label}»: auto_redirect требует auto_route.`,
          );
      }
    });
    return { issues, warn };
  }
  function showInboundIssues(issues) {
    document
      .querySelectorAll('#inboundList .validation-field')
      .forEach((x) => x.remove());
    document
      .querySelectorAll('#inboundList [aria-invalid]')
      .forEach((x) => x.removeAttribute('aria-invalid'));
    for (const issue of issues) {
      const card = document.querySelector(
        `#inboundList [data-index="${issue.i}"]`,
      );
      const el = card?.querySelector(`[data-field="${issue.key}"]`);
      if (el) showFieldIssue(el, issue.text);
    }
    $('mappingError').textContent = issues.map((x) => x.text).join(' ');
  }
  let mappingSaving = false;
  async function saveMapping() {
    if (mappingSaving) return;
    mappingSaving = true;
    const operationButton = $('saveMapping');
    if (operationButton) operationButton.disabled = true;
    try {
      collectInboundCards();
      const s = structuredClone(getState().settings);
      s.inbounds = structuredClone(inboundDraft);
      const result = inboundLocalIssues(inboundDraft);
      showInboundIssues(result.issues);
      if (result.issues.length) return;
      if (!(await confirmApply(result.warn))) return;
      const restoreLabel = busyLabel(operationButton, 'Сохранение…');
      try {
        const running = !!getState().core?.running;
        const saved = await api('/api/settings?apply=1&skipUnchanged=1', {
          method: 'POST',
          body: JSON.stringify(s),
        });
        inboundDirty = false;
        $('mappingError').textContent = '';
        await refresh();
        updateMappingFooter();
        toast(
          running
            ? saved.coreRestarted
              ? 'Настройки сохранены, ядро перезапущено'
              : 'Настройки сохранены без перезапуска ядра'
            : 'Настройки сохранены; ядро остановлено, они вступят в силу при запуске',
        );
        return true;
      } catch (e) {
        $('mappingError').textContent = e.message;
        toast(e.message, true);
      } finally {
        restoreLabel();
      }
    } finally {
      if (operationButton) operationButton.disabled = false;
      mappingSaving = false;
    }
  }

  function initInboundUI() {
    $('saveMapping').onclick = saveMapping;
    $('discardMapping').onclick = async () => {
      if (
        inboundDirty &&
        !(await confirmPanel('Отменить несохранённые изменения входов?'))
      )
        return;
      inboundDirty = false;
      $('mappingError').textContent = '';
      inboundRenderKey = '';
      document
        .querySelectorAll('#inboundList .inbound-card')
        .forEach((card) => {
          card._inboundMarkup = null;
        });
      renderInbounds();
      toast('Изменения привязок отменены');
    };
    $('inboundEditorFields').addEventListener('input', () => {
      if (inboundEditor) inboundEditor.dirty = true;
    });
    $('inboundEditorFields').addEventListener('change', () => {
      if (inboundEditor) inboundEditor.dirty = true;
    });
    $('inboundEditorClose').onclick = () => closeInboundEditor();
    $('inboundEditorSave').onclick = saveInboundEditor;
    $('inboundModal').onclick = (e) => {
      if (e.target === $('inboundModal')) closeInboundEditor();
    };
    $('inboundModal').addEventListener('keydown', (e) => {
      if (e.key === 'Escape' && !getOpenSelect()) {
        e.preventDefault();
        closeInboundEditor();
      }
    });
    $('addTun').onclick = () => addInbound('tun');
    $('addSocks').onclick = () => addInbound('socks');
    $('inboundList').addEventListener('input', (e) => {
      if (e.target.dataset.field !== 'enabled')
        inboundDirty = updateMappingFooter();
      const card = e.target.closest('[data-index]');
      if (
        card &&
        ['name', 'interfaceName', 'address', 'listen', 'port'].includes(
          e.target.dataset.field,
        )
      ) {
        collectInboundCards();
        const v = inboundDraft[Number(card.dataset.index)];
        card.querySelector('.inbound-title').textContent =
          v.name || (v.type === 'tun' ? 'TUN' : 'SOCKS5');
        card.querySelector('.inbound-endpoint-text').textContent =
          inboundEndpoint(v);
        card.querySelector('.inbound-type').textContent = inboundBadge(v);
      }
    });
    $('inboundList').addEventListener('change', async (e) => {
      if (e.target.dataset.field !== 'enabled') {
        inboundDirty = updateMappingFooter();
        return;
      }
      const card = e.target.closest('[data-index]');
      if (!card) return;
      const item = inboundDraft[Number(card.dataset.index)];
      const saved = inboundsFromSettings().find((x) => x.id === item.id);
      if (!saved) {
        inboundDirty = true;
        return;
      }
      if (inboundDirty) {
        e.target.checked = saved.enabled;
        toast(
          'Сначала сохраните или отмените несохранённые изменения входов',
          true,
        );
        return;
      }
      if (!(await confirmApply())) {
        e.target.checked = saved.enabled;
        return;
      }
      e.target.disabled = true;
      try {
        const result = await api('/api/inbound-action', {
          method: 'POST',
          body: JSON.stringify({
            id: item.id,
            action: 'set-enabled',
            enabled: e.target.checked,
          }),
        });
        await refresh();
        toast(
          result.running
            ? 'Состояние сохранено, ядро перезапущено'
            : 'Состояние сохранено; ядро остановлено',
        );
      } catch (err) {
        e.target.checked = saved.enabled;
        $('mappingError').textContent = err.message;
        if (/профиль.*(выключен|не найден)/i.test(err.message))
          showFieldIssue(
            card.querySelector('[data-field=target]'),
            err.message,
          );
        toast(err.message, true);
      } finally {
        e.target.disabled = false;
      }
    });
    $('inboundList').onclick = async (e) => {
      const card = e.target.closest('[data-index]');
      if (!card) return;
      const index = Number(card.dataset.index);
      if (e.target.closest('.inbound-expand')) {
        openInboundEditor(index, false);
        return;
      }
      if (e.target.closest('.inbound-delete')) {
        const item = inboundDraft[index],
          saved = inboundsFromSettings().find((x) => x.id === item.id);
        if (
          !(await confirmPanel(
            'Удалить этот inbound? При перезапуске соединения прервутся; настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть.',
            { title: 'Удаление входа', accept: 'Удалить', danger: true },
          ))
        )
          return;
        if (!saved) {
          collectInboundCards();
          inboundDraft.splice(index, 1);
          inboundDirty = true;
          drawInboundCards();
          return;
        }
        if (inboundDirty) {
          toast(
            'Сначала сохраните или отмените несохранённые изменения входов',
            true,
          );
          return;
        }
        const button = e.target.closest('.inbound-delete');
        button.disabled = true;
        try {
          const result = await api('/api/inbound-action', {
            method: 'POST',
            body: JSON.stringify({ id: item.id, action: 'delete' }),
          });
          await refresh();
          toast(
            result.running
              ? 'Удалено, ядро перезапущено'
              : 'Удалено; ядро остановлено',
          );
        } catch (err) {
          toast(err.message, true);
        } finally {
          button.disabled = false;
        }
      } else if (e.target.closest('.inbound-test')) {
        collectInboundCards();
        testInbound(inboundDraft[index].target);
      }
    };
  }
  return Object.freeze({
    init: initInboundUI,
    render: renderInbounds,
    fromSettings: inboundsFromSettings,
    badge: inboundBadge,
    isDraftDirty: () => inboundDirty,
    isEditorDirty: () => !!inboundEditor?.dirty,
    loadStatus: inboundStatusUI.load,
    paintStatus: inboundStatusUI.paint,
  });
}
const inboundUI = createInboundUI({
  $,
  addFieldHelp,
  addInboundHelp,
  api,
  apiLive,
  applyPanelOrder,
  busyLabel,
  clearFieldIssue,
  confirmApply,
  confirmPanel,
  endpointIcon,
  esc,
  getLiveGeneration: () => liveRuntime.generation(),
  getOpenSelect: () => panelSelectUI.getOpenSelect(),
  getState: () => state,
  inboundHelp,
  liveCache,
  liveReady,
  liveRecent,
  panelOrderedItems,
  refresh,
  setText,
  showFieldIssue,
  targetOptions,
  testInbound,
  toast,
  updateTestLimitUI,
});
// Service actions share one private in-flight guard.
function createServiceUI({
  $,
  api,
  busyLabel,
  confirmPanel,
  getState,
  refresh,
  toast,
}) {
  let serviceBusy = false;
  async function service(action) {
    if (serviceBusy) return;
    serviceBusy = true;
    const buttons = ['start', 'stop', 'restart', 'apply'].map((id) => $(id));
    try {
      if (
        ['stop', 'restart', 'apply'].includes(action) &&
        getState().core?.running &&
        !(await confirmPanel(
          getState().platform === 'ubuntu'
            ? action === 'stop'
              ? 'Ядро остановится и соединения прервутся. Продолжить?'
              : 'Ядро перезапустится и соединения прервутся. Продолжить?'
            : action === 'stop'
              ? 'Ядро остановится, соединения прервутся, TUN исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть. Продолжить?'
              : 'Ядро перезапустится, соединения прервутся, TUN временно исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть. Продолжить?',
        ))
      )
        return;
      buttons.forEach((b) => (b.disabled = true));
      const restore = busyLabel(
        $(action),
        action === 'stop' ? 'Остановка…' : 'Применение…',
      );
      try {
        await api('/api/service/' + action, { method: 'POST', body: '{}' });
        await refresh();
        toast('Готово');
      } finally {
        restore();
      }
    } catch (e) {
      toast(e.message, true);
      await refresh();
    } finally {
      buttons.forEach((b) => (b.disabled = false));
      serviceBusy = false;
    }
  }

  return Object.freeze({ run: service });
}
const serviceUI = createServiceUI({
  $,
  api,
  busyLabel,
  confirmPanel,
  getState: () => state,
  refresh,
  toast,
});
const service = serviceUI.run;
// Backup preview and restoration: bind approval to file, view, session and drafts.
function createRestoreUI({
  $,
  document,
  api,
  confirmPanel,
  refresh,
  getSession,
  hasUnsavedDraft,
  toast,
}) {
  let busy = false,
    applying = false,
    fileRevision = 0,
    viewRevision = 0;
  function updateFile() {
    const f = $('restoreFile').files[0];
    $('restoreFileName').textContent = f ? f.name : 'Файл не выбран';
    $('restoreFileName').title = f ? f.name : '';
    $('restoreBackup').disabled = busy || !f;
  }
  function init() {
    $('restoreFile').addEventListener('change', () => {
      fileRevision++;
      updateFile();
    });
    $('settingsDialog').addEventListener('close', () => {
      viewRevision++;
    });
    $('restoreBackup').onclick = run;
    updateFile();
  }
  async function run() {
    if (busy) return;
    const input = $('restoreFile'),
      f = input.files[0],
      result = $('restoreResult');
    if (!f) {
      result.textContent = 'Выберите файл копии.';
      return;
    }
    if (hasUnsavedDraft()) {
      result.textContent =
        'Сначала сохраните или отмените несохранённые изменения.';
      return;
    }
    if (f.size > 4 * 1024 * 1024) {
      result.textContent = 'Файл больше 4 МиБ.';
      return;
    }
    const session = getSession(),
      fileVersion = fileRevision,
      viewVersion = viewRevision;
    const viewCurrent = () =>
      session === getSession() &&
      viewVersion === viewRevision &&
      $('settingsDialog').open &&
      !!document.querySelector('.backup-card')?.open;
    const sameFile = () => fileVersion === fileRevision && input.files[0] === f;
    const acceptable = () => viewCurrent() && sameFile() && !hasUnsavedDraft();
    const stale = () => {
      if (viewCurrent())
        result.textContent = hasUnsavedDraft()
          ? 'Появились несохранённые изменения. Сохраните или отмените их и повторите проверку.'
          : 'Файл изменился. Повторите проверку перед восстановлением.';
    };
    busy = true;
    updateFile();
    try {
      const text = await f.text();
      if (!acceptable()) {
        stale();
        return;
      }
      const data = JSON.parse(text),
        preview = await api('/api/restore?preview=1', {
          method: 'POST',
          body: JSON.stringify(data),
        });
      if (!acceptable()) {
        stale();
        return;
      }
      result.textContent = `Проверено: профилей ${preview.profiles}, входов ${preview.inbounds}. Пароль панели, адрес панели и пути на этом устройстве не заменяются.`;
      if (
        !(await confirmPanel(
          `Заменить настройки, ${preview.profiles} профилей и ${preview.inbounds} входов? ${preview.running ? 'Ядро перезапустится, соединения прервутся, TUN временно исчезнут.' : 'Ядро останется остановленным.'} Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть. Пароль панели сохранится.`,
          {
            title: 'Восстановление копии',
            accept: 'Восстановить',
            danger: true,
          },
        ))
      )
        return;
      if (!acceptable()) {
        stale();
        return;
      }
      applying = true;
      const r = await api('/api/restore', {
        method: 'POST',
        body: JSON.stringify(data),
      });
      if (session !== getSession()) return;
      const unchanged = sameFile();
      if (unchanged) {
        input.value = '';
        fileRevision++;
        updateFile();
      }
      await refresh();
      const message = r.running
        ? 'Копия восстановлена, ядро перезапущено.'
        : 'Копия восстановлена; ядро остаётся остановленным.';
      if (viewCurrent())
        result.textContent =
          message +
          (!unchanged || input.files[0]
            ? ' Новый выбранный файл ещё не восстановлен.'
            : '');
      else toast(message);
    } catch (e) {
      if (viewCurrent())
        result.textContent = 'Не удалось восстановить: ' + e.message;
      else if (applying && session === getSession())
        toast('Не удалось восстановить: ' + e.message, true);
    } finally {
      applying = false;
      busy = false;
      updateFile();
    }
  }
  return Object.freeze({ init, isApplying: () => applying });
}
const restoreUI = createRestoreUI({
  $,
  document,
  api,
  confirmPanel,
  refresh,
  getSession: () => stateCoordinator.session(),
  hasUnsavedDraft: () =>
    inboundUI.isDraftDirty() ||
    inboundUI.isEditorDirty() ||
    profileEditorUI.isDirty() ||
    groupUI.isDirty() ||
    settingsUI.isDirty() ||
    settingsUI.isSaving(),
  toast,
});
let ubuntuConfigured = false;
function configureUbuntuUI() {
  if (ubuntuConfigured) return;
  ubuntuConfigured = true;
  $('addTun').classList.add('hidden');
  $('opkgWarning').classList.add('hidden');
  const update = document.querySelector('.update-card');
  update.querySelector('.update-title').textContent =
    'Обновление панели из DEB';
  update.querySelector('p.hint').textContent =
    'Выберите пакет octabox для Ubuntu amd64. Настройки и профили сохраняются. При установке панель и ядро остановятся, соединения прервутся.';
  $('downgradeOption').classList.add('hidden');
  $('allowDowngrade').checked = false;
  $('updateFile').accept = '.deb';
  $('updateFile').setAttribute('aria-label', 'Выбрать DEB');
  document.querySelector('label[for="updateFile"]').textContent = 'Выбрать DEB';
  update.querySelectorAll('p.hint')[
    update.querySelectorAll('p.hint').length - 1
  ].textContent =
    'Если панель не вернулась, проверьте по SSH /var/lib/octabox-update/install.log и systemctl status octabox. Сохраните резервную копию перед обновлением.';
  document
    .querySelector('#uninstallForm')
    .closest('details')
    .classList.add('hidden');
  $('uninstallTile').classList.add('hidden');
  $('certStore').querySelector('option[value=system]').textContent =
    'system — системное (Ubuntu)';
  $('certPath').placeholder = '/etc/ssl/certs/ca-certificates.crt';
}
// Shared in-place DOM reconciliation used by status, connections and clients.
function createDomSyncUI({ setHTML }) {
  // Moving an existing DOM node can blur its focused descendant. Restore it only
  // if focus fell back to the document, never if a handler intentionally moved it.
  function moveNodePreservingFocus(parent, node, before) {
    const active = document.activeElement,
      hadFocus = !!active && node.contains(active);
    let selection = null;
    if (hadFocus) {
      try {
        if (typeof active.selectionStart === 'number')
          selection = [
            active.selectionStart,
            active.selectionEnd,
            active.selectionDirection,
          ];
      } catch (_) {}
    }
    parent.insertBefore(node, before);
    if (
      hadFocus &&
      active.isConnected &&
      (document.activeElement === document.body || !document.activeElement)
    ) {
      try {
        active.focus({ preventScroll: true });
      } catch (_) {
        active.focus();
      }
      if (selection && document.activeElement === active) {
        try {
          active.setSelectionRange(...selection);
        } catch (_) {}
      }
    }
  }
  function syncMonitorNode(oldNode, newNode) {
    if (
      oldNode.nodeType !== newNode.nodeType ||
      (oldNode.nodeType === 1 && oldNode.tagName !== newNode.tagName)
    ) {
      oldNode.replaceWith(newNode);
      return;
    }
    if (oldNode.nodeType === 3) {
      if (oldNode.nodeValue !== newNode.nodeValue)
        oldNode.nodeValue = newNode.nodeValue;
      return;
    }
    if (oldNode.nodeType !== 1) return;
    const keepBusy = oldNode.matches(
      '[data-close-connection],[data-client-delete]',
    );
    for (const attr of [...oldNode.attributes])
      if (
        !newNode.hasAttribute(attr.name) &&
        !(
          keepBusy &&
          (attr.name === 'disabled' || attr.name === 'data-cache-disabled')
        )
      )
        oldNode.removeAttribute(attr.name);
    for (const attr of [...newNode.attributes])
      if (oldNode.getAttribute(attr.name) !== attr.value)
        oldNode.setAttribute(attr.name, attr.value);
    const before = [...oldNode.childNodes],
      after = [...newNode.childNodes];
    for (let i = 0; i < after.length; i++) {
      if (before[i]) syncMonitorNode(before[i], after[i]);
      else oldNode.appendChild(after[i]);
    }
    for (let i = after.length; i < before.length; i++) before[i].remove();
  }
  // Update small fragments in place; preserve selection, focus and browser layout where possible.
  function syncFragmentHTML(root, html) {
    if (root._lastStableHTML === html) return;
    const t = document.createElement('template');
    t.innerHTML = html;
    const before = [...root.childNodes],
      after = [...t.content.childNodes];
    for (let i = 0; i < after.length; i++) {
      if (before[i]) syncMonitorNode(before[i], after[i]);
      else root.appendChild(after[i]);
    }
    for (let i = after.length; i < before.length; i++) before[i].remove();
    root._lastStableHTML = html;
  }
  function syncClientCards(root, html) {
    if (root._lastStableHTML === html) return;
    const template = document.createElement('template');
    template.innerHTML = html;
    const next = [...template.content.children],
      keys = next.map((node) => node.dataset.clientId);
    if (keys.some((key) => !key) || new Set(keys).size !== keys.length) {
      setHTML(root, html);
      return;
    }
    const old = new Map(
      [...root.children]
        .filter((node) => node.dataset.clientId)
        .map((node) => [node.dataset.clientId, node]),
    );
    for (let i = 0; i < next.length; i++) {
      const key = keys[i],
        candidate = next[i];
      let node = old.get(key);
      if (node) {
        syncMonitorNode(node, candidate);
        old.delete(key);
      } else node = candidate;
      const current = root.children[i];
      if (current !== node)
        moveNodePreservingFocus(root, node, current || null);
    }
    for (const node of old.values()) node.remove();
    while (root.children.length > next.length) root.lastElementChild.remove();
    root._lastStableHTML = html;
  }
  return Object.freeze({
    moveNodePreservingFocus,
    syncMonitorNode,
    syncFragmentHTML,
    syncClientCards,
  });
}
const domSyncUI = createDomSyncUI({ setHTML });
const {
  moveNodePreservingFocus,
  syncMonitorNode,
  syncFragmentHTML,
  syncClientCards,
} = domSyncUI;
// The monitor owns its snapshot, timer and request generations.
function arrowSVG(cls) {
  if (window.matchMedia && matchMedia('(max-width:700px)').matches)
    return '<span class="' + cls + '" aria-hidden="true">→</span>';
  return (
    '<svg class="' +
    cls +
    '" width="1em" height="1em" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d="M2.5 10.85h14.4V7.7L21.5 12l-4.6 4.3v-3.15H2.5Z" fill="currentColor"/></svg>'
  );
}
function createMonitorUI({
  $,
  apiLive,
  esc,
  fmtTime,
  liveCache,
  liveReady,
  liveRecent,
  setHTML,
  setText,
  moveNodePreservingFocus,
  syncMonitorNode,
  syncFragmentHTML,
  panelOrderedItems,
  applyPanelOrder,
  getState,
  getLiveGeneration,
  getInboundUI,
  getOpenSelect,
  getLogUI,
}) {
  // Read-only connection monitor. Rates are deltas, not active probes.
  let monitorSnapshot = null,
    monitorPrevious = null,
    monitorInflight = false,
    monitorEpoch = 0,
    monitorPage = 0,
    monitorShowingCached = false,
    monitorFailed = false,
    monitorQuickTimer = null;
  const MONITOR_PAGE_SIZE = 50;
  function cancelMonitorQuick() {
    if (monitorQuickTimer !== null) {
      clearTimeout(monitorQuickTimer);
      monitorQuickTimer = null;
    }
  }
  // A single early follow-up gives the first speed reading two real samples.
  function scheduleMonitorQuick() {
    cancelMonitorQuick();
    if (!monitorVisible() || !$('tab-status').classList.contains('active'))
      return;
    const epoch = monitorEpoch,
      generation = getLiveGeneration();
    monitorQuickTimer = setTimeout(() => {
      monitorQuickTimer = null;
      if (
        epoch === monitorEpoch &&
        generation === getLiveGeneration() &&
        monitorVisible() &&
        $('tab-status').classList.contains('active')
      )
        loadMonitor();
    }, 550);
  }
  function monitorVisible() {
    return (
      !$('app').classList.contains('hidden') &&
      !document.hidden &&
      ($('tab-status').classList.contains('active') ||
        $('tab-connections').classList.contains('active'))
    );
  }
  function monitorBytes(n) {
    if (!Number.isFinite(n) || n < 0) return '—';
    const units = ['Б', 'КБ', 'МБ', 'ГБ', 'ТБ'];
    let i = 0;
    while (n >= 1000 && i < units.length - 1) {
      n /= 1000;
      i++;
    }
    return (
      (i ? n.toFixed(n < 10 ? 1 : 0) : Math.round(n).toString()).replace(
        '.',
        ',',
      ) +
      ' ' +
      units[i]
    );
  }
  let systemCache = null,
    systemInflight = false;
  async function loadSystem() {
    if (systemInflight || !liveReady()) return;
    systemInflight = true;
    try {
      const s = await apiLive('/api/system');
      if (s && liveReady()) {
        systemCache = s;
        renderSystemInfo();
      }
    } catch (e) {
      /* keep last values */
    } finally {
      systemInflight = false;
    }
  }
  setInterval(() => {
    if (liveReady() && $('tab-status')?.classList.contains('active'))
      loadSystem();
  }, 3000);
  function renderSystemInfo() {
    const sys = systemCache || getState()?.system,
      memEl = $('statusMem'),
      cpuEl = $('statusCpu'),
      memBar = $('statusMemBar'),
      cpuBar = $('statusCpuBar'),
      noteEl = $('statusSysNote');
    if (!memEl || !cpuEl) return;
    const setBar = (el, pct) => {
      if (el) el.style.width = Math.min(100, Math.max(0, pct || 0)) + '%';
    };
    if (!sys) {
      setText(memEl, '—');
      setText(cpuEl, '—');
      setBar(memBar, 0);
      setBar(cpuBar, 0);
      if (noteEl) setText(noteEl, '—');
      return;
    }
    let total = 0,
      free = 0,
      scope = '';
    if (sys.cgroupMemMax > 0) {
      total = sys.cgroupMemMax;
      free = Math.max(0, total - (sys.cgroupMemCurrent || 0));
      scope = 'контейнер';
    } else if (sys.memTotal > 0) {
      total = sys.memTotal;
      free = sys.memAvailable || 0;
    }
    setText(memEl, total > 0 ? monitorBytes(free) + ' свободно' : '—');
    setBar(memBar, total > 0 ? 100 * (1 - free / total) : 0);
    let cpuText = '—',
      cpuPct = 0;
    // Text and bar always show the same quantity. The load-average
    // fallback used to print load1 (e.g. "0,45") while the bar showed
    // load1/cores as a percent (~15% on 3 cores). Sub-10% values keep
    // one decimal so a <1% reading does not collapse to "0%".
    const formatCpuPct = (pct) => {
      if (pct < 10)
        return pct.toFixed(1).replace('.', ',').replace(',0', '') + '%';
      return Math.round(pct) + '%';
    };
    if (sys.cpuPercent != null && sys.cpuPercent >= 0) {
      cpuPct = sys.cpuPercent;
      cpuText = formatCpuPct(cpuPct);
    } else if (Number.isFinite(sys.load1)) {
      cpuPct =
        sys.cores > 0
          ? Math.min(100, Math.max(0, (100 * sys.load1) / sys.cores))
          : 0;
      cpuText = formatCpuPct(cpuPct);
    }
    setText(cpuEl, cpuText);
    setBar(cpuBar, cpuPct);
    if (noteEl) {
      const parts = [];
      if (total > 0)
        parts.push(
          scope
            ? 'Лимит контейнера ' + monitorBytes(total)
            : 'Всего ' + monitorBytes(total),
        );
      if (sys.cores > 0) {
        const n = sys.cores,
          word =
            n % 10 === 1 && n % 100 !== 11
              ? 'ядро'
              : n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 12 || n % 100 > 14)
                ? 'ядра'
                : 'ядер';
        parts.push(n + ' ' + word);
      }
      setText(noteEl, parts.length ? parts.join(' · ') : '—');
    }
  }
  function monitorRate(n) {
    if (!Number.isFinite(n) || n < 0) return '—';
    let b = n * 8;
    const units = ['бит/с', 'Кбит/с', 'Мбит/с', 'Гбит/с'];
    let i = 0;
    while (b >= 1000 && i < units.length - 1) {
      b /= 1000;
      i++;
    }
    return (
      (i ? b.toFixed(b < 10 ? 1 : 0) : Math.round(b).toString()).replace(
        '.',
        ',',
      ) +
      ' ' +
      units[i]
    );
  }
  function monitorDuration(start) {
    const seconds = Math.floor((Date.now() - new Date(start).getTime()) / 1000);
    if (!Number.isFinite(seconds) || seconds < 0) return 'время неизвестно';
    if (seconds < 60) return seconds + ' с назад';
    if (seconds < 3600) return Math.floor(seconds / 60) + ' мин назад';
    if (seconds < 86400) return Math.floor(seconds / 3600) + ' ч назад';
    return Math.floor(seconds / 86400) + ' дн назад';
  }
  // Keep numbers separate from their units and constant surrounding captions.
  function monitorParts(value) {
    const m = String(value).match(/^([0-9]+(?:,[0-9]+)?) (.+)$/);
    return m
      ? `<span>${esc(m[1])}</span> <span>${esc(m[2])}</span>`
      : esc(value);
  }
  function monitorDurationParts(start) {
    return monitorParts(monitorDuration(start));
  }

  function monitorMaps(s) {
    return {
      ins: new Map((s.inbounds || []).map((x) => [x.id, x])),
      outs: new Map((s.outbounds || []).map((x) => [x.id, x])),
    };
  }
  function monitorIn(c) {
    const v = String(c.metadata?.type || '');
    const i = v.indexOf('/');
    return i < 0 ? '' : v.slice(i + 1);
  }
  function monitorOut(c) {
    const chain = Array.isArray(c.chains) ? c.chains : [];
    return (
      chain.find((v) => v.startsWith('profile-')) ||
      chain.find((v) => v.startsWith('fallback-')) ||
      chain[0] ||
      ''
    );
  }
  function monitorEntity(id, map) {
    return map.get(id) || { id, name: id || 'Неизвестно', type: '' };
  }
  function monitorBadge(entity, isIn) {
    let type = String(entity.type || '').toLowerCase();
    if (type === 'socks') type = 'socks5';
    const cls =
      type === 'tun' || type === 'fallback'
        ? 'tun'
        : type === 'socks5' || type === 'urltest' || type === 'direct'
          ? 'socks'
          : '';
    return type
      ? `<span class="${isIn || cls ? 'profile-inbound ' + cls : 'outbound-protocol-badge'}">${esc(type.toUpperCase())}</span>`
      : '';
  }
  function monitorChain(c, maps) {
    const inp = monitorEntity(monitorIn(c), maps.ins),
      chain = Array.isArray(c.chains) ? c.chains : [];
    const tags = chain
      .slice()
      .reverse()
      .map((id) => monitorEntity(id, maps.outs));
    return `<div class="monitor-chain">${monitorBadge(inp, true)}<span class="monitor-chain-name">${esc(inp.name)}</span>${tags.length ? arrowSVG('monitor-arrow') : ''}${tags.map((v, i) => `${i ? arrowSVG('monitor-arrow') : ''}${monitorBadge(v, false)}<span class="monitor-chain-name">${esc(v.type === 'fallback' || v.type === 'urltest' ? 'Группа · ' + v.name : v.name)}</span>`).join('')}</div>`;
  }
  // Configuration is independent of the live connection snapshot.
  function renderSavedBindings() {
    const inputs = panelOrderedItems(
        'routes',
        getInboundUI()
          .fromSettings()
          .filter((v) => v.enabled),
      ),
      groups = getState().settings.groups || [],
      s = monitorSnapshot;
    const target = (id) => {
      if (!id || id === 'direct') return { name: 'Direct', type: 'direct' };
      if (id === 'block') return { name: 'Block', type: 'block' };
      if (id.startsWith('group:')) {
        const g = groups.find((x) => x.id === id.slice(6));
        return g
          ? {
              name: g.name,
              type: g.type === 'urltest' ? 'urltest' : 'fallback',
            }
          : { name: 'Группа не найдена', type: '' };
      }
      const p = (getState().profiles || []).find((x) => x.id === id);
      return p
        ? { name: p.name + (p.enabled ? '' : ' · выключен'), type: p.type }
        : { name: 'Выход не найден', type: '' };
    };
    const totals = new Map();
    if (s?.available)
      for (const c of s.connections || []) {
        const id = monitorIn(c),
          t = totals.get(id) || { count: 0, up: 0, down: 0 };
        t.count++;
        t.up += Number(c.upload) || 0;
        t.down += Number(c.download) || 0;
        totals.set(id, t);
      }
    const noun = (n) =>
      n % 10 === 1 && n % 100 !== 11
        ? 'соединение'
        : n % 10 >= 2 && n % 10 <= 4 && (n % 100 < 12 || n % 100 > 14)
          ? 'соединения'
          : 'соединений';
    const html =
      inputs
        .map((v) => {
          const t = target(v.target),
            total = totals.get(v.id) || { count: 0, up: 0, down: 0 },
            n = total.count,
            known =
              s?.available && (s.inbounds || []).some((x) => x.id === v.id);
          const count = !s?.available
            ? !s
              ? 'Загружаем данные…'
              : s?.reason === 'stopped'
                ? 'Ядро остановлено'
                : 'Данные недоступны'
            : !known
              ? 'Вход не найден в запущенном ядре'
              : `${s.truncated ? 'Не менее ' : ''}${n} ${noun(n)} · открыто`;
          const rate = known ? s?._rates?.in?.get(v.id) : null;
          const metrics = known
            ? `<span>Скорость: ≈ ↓ <span>${monitorParts(rate ? monitorRate(rate.down) : '—')}</span> · ↑ <span>${monitorParts(rate ? monitorRate(rate.up) : '—')}</span></span><span>Трафик открытых: ↓ <span>${monitorParts(monitorBytes(total.down))}</span> · ↑ <span>${monitorParts(monitorBytes(total.up))}</span>${s.truncated ? ' · частично' : ''}</span>`
            : '';
          return `<div class="route-row" data-route-id="${esc(v.id)}"><div class="route-path"><span class="route-end">${monitorBadge({ type: v.type }, true)} <strong>${esc(v.name || getInboundUI().badge(v))}</strong></span>${arrowSVG('route-arrow')}<span class="route-end">${monitorBadge(t, false)} <strong>${esc(t.name)}</strong></span></div><div class="route-stats"><span class="route-count">${known ? `${s.truncated ? 'Не менее ' : ''}<span>${n}</span> ${noun(n)} · открыто` : esc(count)}</span>${metrics}</div><button type="button" class="small ghost route-open" data-route-in="${esc(v.id)}">Соединения →</button></div>`;
        })
        .join('') || '<p class="hint">Нет включённых входов</p>';
    const root = $('bindingRoutes');
    if (root._routeHTML !== html) {
      const template = document.createElement('template');
      template.innerHTML = html;
      const next = [...template.content.children],
        existing = new Map(
          [...root.children].map((row) => [
            row.querySelector('[data-route-in]')?.dataset.routeIn,
            row,
          ]),
        );
      const keys = next.map(
        (row) => row.querySelector('[data-route-in]')?.dataset.routeIn,
      );
      if (keys.some((key) => !key) || new Set(keys).size !== keys.length) {
        root.innerHTML = html;
      } else {
        for (let i = 0; i < next.length; i++) {
          const key = keys[i],
            candidate = next[i];
          let node = existing.get(key);
          if (node) {
            syncMonitorNode(node, candidate);
            existing.delete(key);
          } else node = candidate;
          const current = root.children[i];
          if (current !== node)
            moveNodePreservingFocus(root, node, current || null);
        }
        for (const node of existing.values()) node.remove();
        while (root.children.length > next.length)
          root.lastElementChild.remove();
      }
      applyPanelOrder('routes');
      root._routeHTML = html;
    }
  }
  function renderLatestBinding(s) {
    const root = $('bindingLatest');
    if (!s || !s.available) {
      syncFragmentHTML(
        root,
        '<p class="hint">' +
          (!s
            ? 'Загружаем данные…'
            : s?.reason === 'stopped'
              ? 'Ядро остановлено'
              : 'Данные соединений недоступны') +
          '</p>',
      );
      return;
    }
    const items = s.connections || [];
    if (!items.length) {
      syncFragmentHTML(root, '<p class="hint">Нет активных соединений</p>');
      return;
    }
    const c = items.reduce((latest, item) => {
      const a = Date.parse(latest.start),
        b = Date.parse(item.start);
      return Number.isFinite(b) && (!Number.isFinite(a) || b > a)
        ? item
        : latest;
    });
    const m = c.metadata || {},
      maps = monitorMaps(s),
      host = m.host || m.destinationIP || 'Адрес недоступен',
      port = m.destinationPort ? ':' + m.destinationPort : '',
      address =
        !m.host && host.includes(':') && port
          ? '[' + host + ']' + port
          : host + port;
    syncFragmentHTML(
      root,
      `<div class="binding-latest-path">${monitorChain(c, maps)} ${!(Array.isArray(c.chains) && c.chains.length) ? arrowSVG('monitor-arrow') + '<span>Выход неизвестен</span>' : ''} ${arrowSVG('monitor-arrow')}<span class="binding-destination">${esc(address)}</span></div><p class="hint"><span>${monitorDurationParts(c.start)}</span> · Последнее из открытых соединений</p>`,
    );
  }
  function monitorItem(c, maps, details = false, rates = null) {
    const m = c.metadata || {},
      host = m.host || m.destinationIP || 'Адрес недоступен',
      port = m.destinationPort ? ':' + m.destinationPort : '',
      address =
        m.destinationIP && m.host
          ? `${m.destinationIP}${port}`
          : m.host
            ? port
            : '',
      rate = rates?.items?.get(c.id),
      network = String(m.network || '—').toUpperCase(),
      networkClass =
        network === 'TCP' ? 'tcp' : network === 'UDP' ? 'udp' : 'other';
    const ip = m.destinationIP || '',
      ipPort = ip
        ? (port && ip.includes(':') ? '[' + ip + ']' : ip) + port
        : port;
    const cc = String(c.countryCode || '').toUpperCase(),
      flag = /^[A-Z]{2}$/.test(cc)
        ? String.fromCodePoint(...[...cc].map((v) => 127397 + v.charCodeAt(0)))
        : '';
    const geo = flag
      ? `<span class="monitor-geo" title="${esc(c.countryName || cc)}" aria-label="Страна IP: ${esc(c.countryName || cc)}">${flag}</span>`
      : '';
    const sourceHtml =
      details && getState().platform !== 'ubuntu'
        ? `<span class="monitor-sub monitor-client">${
            c.clientLabel &&
            String(m.type || '')
              .toLowerCase()
              .startsWith('socks/')
              ? 'Группа SOCKS5: ' + esc(c.clientLabel) + ' · '
              : ''
          }Источник: ${
            c.clientLabel &&
            String(m.type || '')
              .toLowerCase()
              .startsWith('tun/')
              ? esc(c.clientLabel) + ' · '
              : ''
          }${esc(m.sourceIP || 'неизвестен')}</span>`
        : '';
    const destination = details
      ? `<div class="monitor-destination"><strong>${m.host ? '' : geo}${esc(m.host || ipPort || host)}</strong>${m.host && ipPort ? `<span class="monitor-sub monitor-ip">${geo}${esc(ipPort)}</span>` : ''}${sourceHtml}</div>`
      : `<div class="monitor-destination"><strong>${esc(host)}${m.host ? '' : esc(port)}</strong><span class="monitor-sub">${esc(address)} · ${esc(network)}</span></div>`;
    const networkHtml = details
      ? `<div class="monitor-network"><span class="network-badge ${networkClass}">${esc(network)}</span></div>`
      : '';
    const speed = details
      ? `<span class="monitor-speed">≈ ↓ <span>${monitorParts(rate ? monitorRate(rate.down) : '—')}</span> · ↑ <span>${monitorParts(rate ? monitorRate(rate.up) : '—')}</span></span>`
      : '';
    const close = details
      ? `<button type="button" class="monitor-close danger" data-close-connection="${esc(c.id || '')}" aria-label="Закрыть соединение ${esc(host)}" title="Закрыть соединение">×</button>`
      : '';
    return `<div class="monitor-item${details ? ' monitor-item-detailed' : ''}">${destination}${networkHtml}${monitorChain(c, maps)}<div class="monitor-amount"><span class="down">↓ <span>${monitorParts(monitorBytes(c.download))}</span></span> · <span class="up">↑ <span>${monitorParts(monitorBytes(c.upload))}</span></span>${speed}<span class="monitor-time">${monitorDurationParts(c.start)}</span></div>${close}</div>`;
  }

  // Reconcile individual connection rows so live counters do not replace buttons
  // or disturb focus on every poll. Fall back safely if IDs are missing/duplicated.
  function renderMonitorItems(root, items, maps, rates, empty) {
    if (!items.length) {
      setHTML(root, empty);
      return;
    }
    const keys = items.map((c) => (c.id ? String(c.id) : ''));
    if (keys.some((x) => !x) || new Set(keys).size !== keys.length) {
      setHTML(
        root,
        items.map((c) => monitorItem(c, maps, true, rates)).join(''),
      );
      return;
    }
    root._lastStableHTML = null;
    const old = new Map(
      [...root.children]
        .filter((e) => e.dataset.monitorKey)
        .map((e) => [e.dataset.monitorKey, e]),
    );
    for (let i = 0; i < items.length; i++) {
      const key = keys[i],
        t = document.createElement('template');
      t.innerHTML = monitorItem(items[i], maps, true, rates);
      const candidate = t.content.firstElementChild;
      candidate.dataset.monitorKey = key;
      let node = old.get(key);
      if (node) {
        syncMonitorNode(node, candidate);
        old.delete(key);
      } else node = candidate;
      const current = root.children[i];
      if (current !== node)
        moveNodePreservingFocus(root, node, current || null);
    }
    for (const node of old.values()) node.remove();
    while (root.children.length > items.length) root.lastElementChild.remove();
  }
  function monitorUpdateSelect(id, entries, prefix, isIn) {
    const sel = $(id),
      current = sel.value;
    if (getOpenSelect() && getOpenSelect().popup === sel._panelPopup) return;
    const present = entries.some((x) => x.id === current);
    let options =
      `<option value="">${prefix}</option>` +
      entries
        .map((e) => {
          const type = e.type === 'socks' ? 'socks5' : e.type || '';
          const group = ['fallback', 'urltest'].includes(type)
            ? ` data-outbound-group="${type}"`
            : '';
          const badge = isIn
            ? ` data-badge-accent="${type === 'tun' ? 'fallback' : 'urltest'}"`
            : '';
          return `<option value="${esc(e.id)}"${type ? ` data-outbound-name="${esc(e.name || e.id)}" data-outbound-type="${esc(type)}"${group}${badge}` : ''}>${esc(e.name || e.id)}${type ? ' [' + esc(type) + ']' : ''}</option>`;
        })
        .join('');
    if (current && !present)
      options += `<option value="${esc(current)}">${esc(current)} (нет в текущих данных)</option>`;
    if (sel._monitorOptions !== options) {
      sel.innerHTML = options;
      sel._monitorOptions = options;
      sel.value = current;
    }
  }
  function monitorRenderFilters(s) {
    monitorUpdateSelect('connectionIn', s.inbounds || [], 'Все входы', true);
    monitorUpdateSelect(
      'connectionOut',
      s.outbounds || [],
      'Все выходы',
      false,
    );
  }
  function monitorRenderRoutes(id, items, map, kind, rates) {
    if (!items.length) {
      $(id).innerHTML = '<p class="hint">Нет открытых соединений</p>';
      return;
    }
    const counts = new Map();
    for (const c of items) {
      let k = kind === 'in' ? monitorIn(c) : monitorOut(c);
      counts.set(k, (counts.get(k) || 0) + 1);
    }
    $(id).innerHTML = [...counts.entries()]
      .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
      .map(([key, count]) => {
        const e = monitorEntity(key, map),
          rate = rates?.[kind]?.get(key);
        return `<div class="status-route-item"><div class="status-route-name">${esc(e.name)} ${monitorBadge(e, kind === 'in')}</div><div class="status-route-values"><strong>${count} ${count === 1 ? 'соединение' : count % 10 >= 2 && count % 10 <= 4 && (count % 100 < 12 || count % 100 > 14) ? 'соединения' : 'соединений'}</strong><span>${rate ? '≈ ↓ ' + monitorRate(rate.down) + ' · ↑ ' + monitorRate(rate.up) : 'Скорость: —'}</span></div></div>`;
      })
      .join('');
  }
  function monitorRates(s, previous) {
    if (!previous || previous.coreId !== s.coreId) return null;
    const seconds = (performance.now() - previous.at) / 1000;
    if (
      seconds < 0.5 ||
      seconds > 30 ||
      s.uploadTotal < previous.uploadTotal ||
      s.downloadTotal < previous.downloadTotal
    )
      return null;
    const result = {
      up: (s.uploadTotal - previous.uploadTotal) / seconds,
      down: (s.downloadTotal - previous.downloadTotal) / seconds,
      in: new Map(),
      out: new Map(),
      items: new Map(),
    };
    for (const c of s.connections) {
      const p = previous.items.get(c.id);
      if (!p || c.upload < p.upload || c.download < p.download) continue;
      result.items.set(c.id, {
        up: (c.upload - p.upload) / seconds,
        down: (c.download - p.download) / seconds,
      });
      for (const [kind, key] of [
        ['in', monitorIn(c)],
        ['out', monitorOut(c)],
      ]) {
        const val = result[kind].get(key) || { up: 0, down: 0 };
        val.up += (c.upload - p.upload) / seconds;
        val.down += (c.download - p.download) / seconds;
        result[kind].set(key, val);
      }
    }
    return result;
  }
  function monitorDrawCore() {
    renderSystemInfo();
    const s = monitorSnapshot;
    $('statusCore')
      .closest('.status-metric')
      .classList.toggle(
        'is-running',
        !!(
          s?.available ||
          (s?.reason !== 'stopped' && getState().core?.running)
        ),
      );
    renderSavedBindings();
    renderLatestBinding(s);
    if (!s || !s.available) {
      const reason = !s
        ? 'Загружаем актуальные данные…'
        : s?.reason === 'stopped'
          ? 'Ядро остановлено.'
          : s?.reason === 'too_large'
            ? 'Слишком много данных для безопасной загрузки.'
            : 'Статистика временно недоступна.';
      if (!monitorShowingCached) setText($('monitorMessage'), s ? reason : '');
      setText($('connectionsMessage'), reason);
      for (const id of ['statusDown', 'statusUp']) syncFragmentHTML($(id), '—');
      setText($('statusConnections'), '—');
      for (const id of ['statusDownTotal', 'statusUpTotal']) {
        if (!$(id + 'Label').hidden) $(id + 'Label').hidden = true;
        syncFragmentHTML($(id + 'Value'), '—');
      }
      syncFragmentHTML($('statusNetwork'), '—');
      setText(
        $('statusCore'),
        s?.reason === 'stopped'
          ? 'Остановлено'
          : getState().core?.running
            ? 'Работает'
            : 'Остановлено',
      );
      setText(
        $('statusUptime'),
        getState().core?.running
          ? 'С ' + fmtTime(getState().core.startedAt)
          : '—',
      );
      for (const id of ['recentConnections', 'connectionList'])
        setHTML(
          $(id),
          '<p class="hint">' +
            (!s ? 'Загружаем данные…' : 'Нет данных') +
            '</p>',
        );
      setText($('connectionsCount'), '—');
      $('connectionPrev').disabled = true;
      $('connectionNext').disabled = true;
      setText($('connectionPage'), '');
      return;
    }
    const maps = monitorMaps(s),
      items = s.connections || [],
      rates = s._rates;
    setText($('statusCore'), 'Работает');
    setText($('statusUptime'), 'С ' + fmtTime(s.coreId));
    syncFragmentHTML(
      $('statusDown'),
      monitorParts(rates ? monitorRate(rates.down) : '—'),
    );
    syncFragmentHTML(
      $('statusUp'),
      monitorParts(rates ? monitorRate(rates.up) : '—'),
    );
    for (const [id, value] of [
      ['statusDownTotal', s.downloadTotal],
      ['statusUpTotal', s.uploadTotal],
    ]) {
      if ($(id + 'Label').hidden) $(id + 'Label').hidden = false;
      syncFragmentHTML($(id + 'Value'), monitorParts(monitorBytes(value)));
    }
    setText($('statusConnections'), s.count);
    const tcp = items.filter(
        (c) => String(c.metadata?.network).toLowerCase() === 'tcp',
      ).length,
      udp = items.filter(
        (c) => String(c.metadata?.network).toLowerCase() === 'udp',
      ).length;
    syncFragmentHTML(
      $('statusNetwork'),
      s.truncated
        ? 'Протоколы: частичный список'
        : `<span>${tcp}</span> TCP · <span>${udp}</span> UDP`,
    );
    if (!monitorShowingCached)
      setText(
        $('monitorMessage'),
        s.truncated
          ? `Показаны ${items.length} самых свежих из ${s.count} соединений; данные по соединениям неполные.`
          : $('tab-status').classList.contains('active')
            ? ''
            : rates
              ? 'Обновляется каждые 5 секунд, пока открыта страница.'
              : 'Скорость появится после следующего опроса.',
      );
    renderMonitorItems(
      $('recentConnections'),
      items.slice(0, 5),
      maps,
      rates,
      '<p class="hint">Нет открытых соединений</p>',
    );
    monitorRenderFilters(s);
    const q = $('connectionSearch').value.trim().toLocaleLowerCase(),
      net = $('connectionNetwork').value,
      inp = $('connectionIn').value,
      out = $('connectionOut').value;
    const filtered = items.filter((c) => {
      const m = c.metadata || {},
        chain = Array.isArray(c.chains) ? c.chains : [];
      const text = [
        m.host,
        m.destinationIP,
        m.destinationPort,
        monitorEntity(monitorIn(c), maps.ins).name,
        ...chain.map((v) => monitorEntity(v, maps.outs).name),
      ]
        .join(' ')
        .toLocaleLowerCase();
      return (
        (!q || text.includes(q)) &&
        (!net || String(m.network || '').toLowerCase() === net) &&
        (!inp || monitorIn(c) === inp) &&
        (!out || chain.includes(out))
      );
    });
    const sort = $('connectionSort').value;
    filtered.sort((a, b) => {
      if (sort === 'old') return new Date(a.start) - new Date(b.start);
      if (sort === 'traffic')
        return (
          (b.upload || 0) +
          (b.download || 0) -
          ((a.upload || 0) + (a.download || 0))
        );
      if (sort === 'speed') {
        const x = rates?.items?.get(a.id),
          y = rates?.items?.get(b.id);
        if (!x && !y) return 0;
        if (!x) return 1;
        if (!y) return -1;
        return y.up + y.down - (x.up + x.down);
      }
      return new Date(b.start) - new Date(a.start);
    });
    const pages = Math.max(1, Math.ceil(filtered.length / MONITOR_PAGE_SIZE));
    monitorPage = Math.min(monitorPage, pages - 1);
    const visible = filtered.slice(
      monitorPage * MONITOR_PAGE_SIZE,
      (monitorPage + 1) * MONITOR_PAGE_SIZE,
    );
    setText($('connectionsCount'), s.count);
    setText(
      $('connectionsMessage'),
      `Найдено: ${filtered.length}${s.truncated ? ' среди ' + items.length + ' самых свежих; список ограничен' : ''}`,
    );
    renderMonitorItems(
      $('connectionList'),
      visible,
      maps,
      rates,
      '<p class="hint">Соединений по этим условиям нет.</p>',
    );
    $('connectionPrev').disabled = monitorPage === 0;
    $('connectionNext').disabled = monitorPage >= pages - 1;
    setText($('connectionPage'), `Страница ${monitorPage + 1} из ${pages}`);
  }
  function monitorDraw() {
    monitorDrawCore();
    if (!monitorShowingCached) setText($('connectionsFreshness'), '');
    $('monitorMessage').classList.toggle(
      'monitor-cached',
      !!(monitorShowingCached && liveCache.monitor),
    );
    if (monitorShowingCached && liveCache.monitor) {
      const label =
        'Снимок на ' +
        new Date(liveCache.monitor.at).toLocaleTimeString('ru-RU') +
        '; данные могут устареть, ' +
        (monitorFailed ? 'не удалось обновить.' : 'обновляем…') +
        (monitorSnapshot?.truncated ? ' Список соединений неполный.' : '');
      setText($('monitorMessage'), label);
      setText($('connectionsFreshness'), label);
      document.querySelectorAll('[data-close-connection]').forEach((b) => {
        if (!b.disabled) {
          b.disabled = true;
          b.dataset.cacheDisabled = '1';
        }
      });
    } else
      document
        .querySelectorAll('[data-close-connection][data-cache-disabled]')
        .forEach((b) => {
          b.disabled = false;
          delete b.dataset.cacheDisabled;
        });
  }
  async function loadMonitor(initial = null) {
    if (!monitorVisible() || monitorInflight) return;
    monitorInflight = true;
    const epoch = monitorEpoch,
      generation = getLiveGeneration();
    try {
      const prefetched =
        initial && typeof initial.then === 'function' ? await initial : null;
      const s =
        prefetched && performance.now() - prefetched.started < 2000
          ? prefetched.data
          : await apiLive('/api/connections-status');
      if (
        epoch !== monitorEpoch ||
        generation !== getLiveGeneration() ||
        !monitorVisible()
      )
        return;
      if (
        !s.available &&
        s.reason === 'unavailable' &&
        liveCache.monitor?.data?.available &&
        (monitorSnapshot?.available || liveRecent(liveCache.monitor))
      ) {
        cancelMonitorQuick();
        monitorPrevious = null;
        monitorSnapshot = {
          ...(monitorSnapshot?.available
            ? monitorSnapshot
            : liveCache.monitor.data),
          _rates: null,
        };
        monitorFailed = true;
        monitorShowingCached = true;
        monitorDraw();
        return;
      }
      if (!s.available) {
        cancelMonitorQuick();
        monitorSnapshot = s;
        monitorPrevious = null;
      } else {
        const previous = monitorPrevious,
          elapsed = previous ? performance.now() - previous.at : Infinity;
        const tooSoon =
          previous &&
          previous.coreId === s.coreId &&
          elapsed >= 0 &&
          elapsed < 500 &&
          s.uploadTotal >= previous.uploadTotal &&
          s.downloadTotal >= previous.downloadTotal;
        s._rates = tooSoon
          ? monitorSnapshot?.coreId === s.coreId
            ? monitorSnapshot._rates
            : null
          : monitorRates(s, previous);
        if (!tooSoon)
          monitorPrevious = {
            coreId: s.coreId,
            at: performance.now(),
            uploadTotal: s.uploadTotal,
            downloadTotal: s.downloadTotal,
            items: new Map((s.connections || []).map((c) => [c.id, c])),
          };
        monitorSnapshot = s;
        if (s._rates) cancelMonitorQuick();
        else scheduleMonitorQuick();
      }
      monitorShowingCached = false;
      monitorFailed = false;
      liveCache.monitor = { data: monitorSnapshot, at: Date.now() };
      monitorDraw();
    } catch (e) {
      if (epoch === monitorEpoch && generation === getLiveGeneration()) {
        cancelMonitorQuick();
        monitorPrevious = null;
        if (
          liveCache.monitor?.data?.available &&
          (monitorSnapshot?.available || liveRecent(liveCache.monitor))
        ) {
          monitorSnapshot = {
            ...(monitorSnapshot?.available
              ? monitorSnapshot
              : liveCache.monitor.data),
            _rates: null,
          };
          monitorFailed = true;
          monitorShowingCached = true;
        } else {
          monitorSnapshot = { available: false, reason: 'unavailable' };
          monitorShowingCached = false;
          liveCache.monitor = null;
        }
        monitorDraw();
      }
    } finally {
      monitorInflight = false;
      if (
        (epoch !== monitorEpoch || generation !== getLiveGeneration()) &&
        monitorVisible()
      )
        loadMonitor();
    }
  }
  function resetMonitor() {
    cancelMonitorQuick();
    monitorEpoch++;
    monitorPrevious = null;
    monitorSnapshot = null;
    monitorShowingCached = false;
    monitorFailed = false;
    if (monitorVisible()) monitorDraw();
  }
  // Poll more frequently only on Status. Never overlap requests (loadMonitor guards in-flight work).
  setInterval(() => {
    if (
      monitorVisible() &&
      $('tab-status').classList.contains('active') &&
      monitorQuickTimer === null &&
      (!monitorPrevious || performance.now() - monitorPrevious.at >= 500)
    )
      loadMonitor();
  }, 1000);
  setInterval(() => {
    if (monitorVisible() && $('tab-connections').classList.contains('active'))
      loadMonitor();
  }, 5000);
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) resetMonitor();
    else if (monitorVisible()) {
      if (
        !monitorSnapshot &&
        liveRecent(liveCache.monitor) &&
        liveCache.monitor.data?.available
      ) {
        monitorSnapshot = { ...liveCache.monitor.data, _rates: null };
        monitorShowingCached = true;
        monitorDraw();
      } else if (!monitorSnapshot) monitorDraw();
      loadMonitor();
    } else if (
      liveReady() &&
      $('tab-diagnostics').classList.contains('active')
    ) {
      getLogUI().showSnapshot();
      getLogUI().load();
    }
  });

  return Object.freeze({
    monitorVisible,
    monitorBytes,
    renderSavedBindings,
    monitorDraw,
    loadMonitor,
    resetMonitor,
    isCached: () => monitorShowingCached,
    hasSnapshot: () => !!monitorSnapshot,
    getCloseTarget: (id) => {
      const c = monitorSnapshot?.connections?.find((x) => x.id === id),
        coreId = monitorSnapshot?.coreId;
      return c && coreId
        ? {
            coreId,
            host: c.metadata?.host || c.metadata?.destinationIP || 'соединение',
          }
        : null;
    },
    resetPage: () => {
      monitorPage = 0;
    },
    previousPage: () => {
      monitorPage = Math.max(0, monitorPage - 1);
    },
    nextPage: () => {
      monitorPage++;
    },
    invalidateSamples: () => {
      monitorEpoch++;
      monitorPrevious = null;
    },
    showCached: (entry) => {
      monitorSnapshot = { ...entry.data, _rates: null };
      monitorShowingCached = true;
      monitorDraw();
    },
  });
}
const monitorUI = createMonitorUI({
  $,
  apiLive,
  esc,
  fmtTime,
  liveCache,
  liveReady,
  liveRecent,
  setHTML,
  setText,
  moveNodePreservingFocus,
  syncMonitorNode,
  syncFragmentHTML,
  panelOrderedItems,
  applyPanelOrder,
  getState: () => state,
  getLiveGeneration: () => liveRuntime.generation(),
  getInboundUI: () => inboundUI,
  getOpenSelect: () => panelSelectUI.getOpenSelect(),
  getLogUI: () => logUI,
});
const {
  monitorVisible,
  monitorBytes,
  renderSavedBindings,
  monitorDraw,
  loadMonitor,
  resetMonitor,
} = monitorUI;
// Password fields get an eye toggle at the right edge: the input is wrapped
// in a relative span and a button flips password/text without submitting.
const passwordEyeSVG =
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>';
const passwordEyeOffSVG =
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/><line x1="1" y1="1" x2="23" y2="23"/></svg>';
function decoratePasswordInputs(root) {
  (root || document)
    .querySelectorAll('input[type="password"]:not([data-eye])')
    .forEach((input) => {
      input.dataset.eye = '1';
      const wrap = document.createElement('span');
      wrap.className = 'password-wrap';
      input.parentNode.insertBefore(wrap, input);
      wrap.appendChild(input);
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'password-eye';
      button.innerHTML = passwordEyeSVG;
      button.setAttribute('aria-label', 'Показать пароль');
      button.setAttribute('aria-pressed', 'false');
      button.addEventListener('click', () => {
        const show = input.type === 'password';
        input.type = show ? 'text' : 'password';
        button.innerHTML = show ? passwordEyeOffSVG : passwordEyeSVG;
        button.setAttribute('aria-pressed', String(show));
        button.setAttribute(
          'aria-label',
          show ? 'Скрыть пароль' : 'Показать пароль',
        );
      });
      wrap.appendChild(button);
    });
}
document.addEventListener('DOMContentLoaded', async () => {
  $('sessionPendingDismiss').onclick = () =>
    stateCoordinator.acknowledgeUncertain();
  initPanelDisplay();
  decoratePasswordInputs(document);
  geoUI.init();
  clientUI.init();
  subscriptionUI.init();
  panelSelectUI.install();
  $('groupsHelp').onclick = () => {
    switchTab('help');
    $('short-groups-help').open = true;
    $('short-groups-help').scrollIntoView({ block: 'center' });
  };
  let settingsTrigger = null;
  document.querySelector('.settings-tiles').onclick = (e) => {
    const button = e.target.closest('[data-settings-open]');
    if (!button) return;
    const key = button.dataset.settingsOpen,
      root = $('settingsDetails'),
      dialog = $('settingsDialog');
    const selectors = {
      geo: '.geo-settings',
      general: '.general-settings',
      web: '.web-settings',
      tls: '.tls-settings',
      password: '#changePasswordForm',
      backup: '.backup-card',
      update: '.update-card',
      uninstall: '#uninstallForm',
    };
    let panel = root.querySelector(selectors[key]);
    if (panel?.tagName !== 'DETAILS') panel = panel?.closest('details');
    if (!panel) return;
    if (key === 'geo') geoUI.refresh();
    settingsTrigger = button;
    $('settingsSaveFeedback').classList.add('hidden');
    root.querySelectorAll(':scope > details').forEach((d) => {
      d.open = d === panel;
      d.classList.toggle('settings-selected', d === panel);
    });
    $('settingsDialogTitle').textContent = button
      .closest('.settings-tile')
      .querySelector('h3').textContent;
    dialog.showModal();
    const target = panel;
    requestAnimationFrame(() => {
      target.scrollIntoView({ block: 'start' });
      $('closeSettingsDetails').focus({ preventScroll: true });
    });
  };
  const closeSettings = async () => {
    if (restoreUI.isApplying()) {
      toast('Дождитесь завершения восстановления', true);
      return;
    }
    if (settingsUI.isSaving()) return;
    if (
      settingsUI.isDirty() &&
      !(await confirmPanel('Закрыть окно и отменить несохранённые изменения?', {
        title: 'Несохранённые настройки',
        accept: 'Отменить изменения',
      }))
    )
      return;
    settingsUI.clearDirty();
    render();
    $('settingsDialog').close();
  };
  $('closeSettingsDetails').onclick = closeSettings;
  $('settingsDialog').addEventListener('cancel', (e) => {
    e.preventDefault();
    closeSettings();
  });
  $('settingsDialog').addEventListener('close', () => {
    if (settingsTrigger?.isConnected) settingsTrigger.focus();
  });
  $('settingsDialog').addEventListener('click', (e) => {
    if (e.target === $('settingsDialog')) closeSettings();
  });

  updateUI.init();
  confirmUI.init();
  document.querySelectorAll('nav button').forEach((b) => {
    if (b.dataset.tab) b.onclick = () => switchTab(b.dataset.tab);
    if (b.dataset.tab === 'diagnostics') {
      b.addEventListener('pointerenter', () => {
        if (liveReady() && !liveRecent(liveCache.log)) logUI.load();
      });
      b.addEventListener('focus', () => {
        if (liveReady() && !liveRecent(liveCache.log)) logUI.load();
      });
    }
  });
  $('bindingRoutes').onclick = (e) => {
    const button = e.target.closest('[data-route-in]');
    if (!button) return;
    const id = button.dataset.routeIn;
    for (const key of [
      'connectionSearch',
      'connectionNetwork',
      'connectionIn',
      'connectionOut',
    ])
      $(key).value = '';
    const select = $('connectionIn');
    if (!Array.from(select.options).some((o) => o.value === id)) {
      const v = inboundUI.fromSettings().find((x) => x.id === id),
        o = document.createElement('option');
      o.value = id;
      o.textContent = (v?.name || id) + ' (нет в текущих данных)';
      select.appendChild(o);
    }
    select.value = id;
    monitorUI.resetPage();
    switchTab('connections');
    monitorDraw();
  };
  $('showAllConnections').onclick = () => switchTab('connections');
  $('statusRefresh').onclick = loadMonitor;
  $('connectionsRefresh').onclick = loadMonitor;
  $('connectionSort').onchange = () => {
    monitorUI.resetPage();
    monitorDraw();
  };
  $('connectionList').onclick = async (e) => {
    const button = e.target.closest('[data-close-connection]');
    if (!button || button.disabled || monitorUI.isCached()) return;
    const id = button.dataset.closeConnection,
      target = monitorUI.getCloseTarget(id);
    if (!target) {
      toast('Обновите список соединений', true);
      return;
    }
    const { host, coreId } = target;
    button.disabled = true;
    try {
      if (
        !(await confirmPanel(
          'Закрыть соединение «' +
            host +
            '»? Передача прервётся; приложение может подключиться снова.',
          { title: 'Закрыть соединение', accept: 'Закрыть', danger: true },
        ))
      )
        return;
      await api('/api/connections/close', {
        method: 'POST',
        body: JSON.stringify({ confirm: true, id, coreId }),
      });
      monitorUI.invalidateSamples();
      await loadMonitor();
      toast('Команда закрытия отправлена');
    } catch (err) {
      toast(err.message, true);
      monitorUI.invalidateSamples();
      await loadMonitor();
    } finally {
      button.disabled = false;
    }
  };
  $('recentConnections').onclick = $('connectionList').onclick;
  $('connectionsCloseAll').onclick = async () => {
    const button = $('connectionsCloseAll');
    if (button.disabled || monitorUI.isCached()) {
      if (monitorUI.isCached()) toast('Дождитесь обновления соединений', true);
      return;
    }
    button.disabled = true;
    try {
      if (
        !(await confirmPanel(
          'Закрыть все соединения ядра, включая не отображённые из-за фильтров? Передачи и воспроизведение прервутся; приложения могут сразу подключиться снова. Сетевая подсистема ядра будет сброшена.',
          {
            title: 'Закрыть все соединения',
            accept: 'Закрыть все',
            danger: true,
          },
        ))
      )
        return;
      await api('/api/connections/close-all', {
        method: 'POST',
        body: JSON.stringify({ confirm: true }),
      });
      monitorUI.invalidateSamples();
      await loadMonitor();
      toast('Команда закрытия соединений выполнена');
    } catch (e) {
      toast(e.message, true);
      monitorUI.invalidateSamples();
      await loadMonitor();
    } finally {
      button.disabled = false;
    }
  };
  for (const id of [
    'connectionSearch',
    'connectionNetwork',
    'connectionIn',
    'connectionOut',
  ])
    $(id).addEventListener(
      id === 'connectionSearch' ? 'input' : 'change',
      () => {
        monitorUI.resetPage();
        monitorDraw();
      },
    );
  $('connectionReset').onclick = () => {
    for (const id of [
      'connectionSearch',
      'connectionNetwork',
      'connectionIn',
      'connectionOut',
    ])
      $(id).value = '';
    monitorUI.resetPage();
    monitorDraw();
  };
  $('connectionPrev').onclick = () => {
    monitorUI.previousPage();
    monitorDraw();
  };
  $('connectionNext').onclick = () => {
    monitorUI.nextPage();
    monitorDraw();
  };
  $('tab-help')
    .querySelectorAll('.jump a')
    .forEach((link) =>
      link.addEventListener('click', (e) => {
        e.preventDefault();
        const id = link.getAttribute('href').slice(1),
          target = document.getElementById(id);
        if (!target) return;
        target.open = true;
        target.scrollIntoView({
          behavior: matchMedia('(prefers-reduced-motion: reduce)').matches
            ? 'auto'
            : 'smooth',
          block: 'start',
        });
        target.querySelector('summary')?.focus();
      }),
    );
  let setupPending = false;
  $('setupForm').onsubmit = async (e) => {
    e.preventDefault();
    if (setupPending) return;
    const password = $('setupPassword').value,
      confirm = $('setupConfirm').value,
      n = new TextEncoder().encode(password).length,
      error = $('setupError');
    error.textContent = '';
    if (n < 8 || n > 72) {
      error.textContent = 'Пароль должен содержать от 8 до 72 байт.';
      return;
    }
    if (password !== confirm) {
      error.textContent = 'Пароли не совпадают.';
      return;
    }
    setupPending = true;
    const started = stateCoordinator.session(),
      controls = [$('setupSubmit'), $('setupPassword'), $('setupConfirm')];
    controls.forEach((c) => (c.disabled = true));
    try {
      try {
        await api('/api/setup', {
          method: 'POST',
          body: JSON.stringify({ password, confirm }),
        });
      } catch (err) {
        if (started !== stateCoordinator.session()) return;
        if (err.message.includes('уже установлен')) {
          showLogin();
          $('loginError').textContent = err.message;
        } else
          error.textContent =
            err.status && err.status < 500
              ? err.message
              : 'Результат установки пароля неизвестен. Проверьте соединение и обновите страницу: если появится вход, используйте заданный пароль.';
        return;
      }
      if (started !== stateCoordinator.session()) return;
      $('setupPassword').value = '';
      $('setupConfirm').value = '';
      try {
        await api('/api/login', {
          method: 'POST',
          body: JSON.stringify({ password }),
        });
      } catch (err) {
        if (started === stateCoordinator.session()) {
          showLogin();
          $('loginError').textContent =
            'Пароль создан. Войдите с новым паролем: ' + err.message;
        } else if (
          err.status === 401 &&
          stateCoordinator.session() === started + 1 &&
          !$('loginForm').classList.contains('hidden')
        )
          $('loginError').textContent =
            'Пароль создан. Войдите с новым паролем: ' + err.message;
        return;
      }
      if (started !== stateCoordinator.session()) return;
    } finally {
      setupPending = false;
      controls.forEach((c) => (c.disabled = false));
    }
    showApp();
    const session = stateCoordinator.session(),
      navigation = navigationRevision;
    try {
      await refresh();
    } catch (err) {
      if (session === stateCoordinator.session()) toast(err.message, true);
      return;
    }
    if (
      session !== stateCoordinator.session() ||
      $('app').classList.contains('hidden')
    )
      return;
    if (navigation === navigationRevision) switchTab('status');
  };
  let loginPending = false,
    logoutPending = false;
  $('loginForm').onsubmit = async (e) => {
    e.preventDefault();
    if (loginPending || logoutPending) return;
    loginPending = true;
    const button = $('loginForm').querySelector('button[type=submit]'),
      started = stateCoordinator.session();
    button.disabled = true;
    $('loginError').textContent = '';
    try {
      await api('/api/login', {
        method: 'POST',
        body: JSON.stringify({ password: $('password').value }),
      });
    } catch (err) {
      if (!$('login').classList.contains('hidden'))
        $('loginError').textContent = err.message;
      return;
    } finally {
      loginPending = false;
      button.disabled = false;
    }
    if (started !== stateCoordinator.session()) return;
    showApp();
    const session = stateCoordinator.session(),
      navigation = navigationRevision;
    try {
      await refresh();
    } catch (err) {
      if (session === stateCoordinator.session()) toast(err.message, true);
      return;
    }
    if (
      session !== stateCoordinator.session() ||
      $('app').classList.contains('hidden')
    )
      return;
    if (navigation === navigationRevision) switchTab('status');
    setTimeout(() => {
      if (
        session === stateCoordinator.session() &&
        liveReady() &&
        !liveRecent(liveCache.log)
      )
        logUI.load();
    }, 1000);
    updateUI.poll();
  };
  const logout = async () => {
    if (logoutPending) return;
    logoutPending = true;
    const session = stateCoordinator.session(),
      controller = new AbortController(),
      buttons = [$('logout'), $('mobileLogout'), $('navLogout')],
      loginButton = $('loginForm').querySelector('button[type=submit]');
    buttons.forEach((b) => (b.disabled = true));
    cancelPendingLogout = () => {
      loginButton.disabled = true;
      controller.abort();
    };
    try {
      await api('/api/logout', {
        method: 'POST',
        body: '{}',
        signal: controller.signal,
      });
      cancelPendingLogout = () => {};
      if (session !== stateCoordinator.session()) return;
      $('password').value = '';
      showLogin();
    } catch (err) {
      if (
        session === stateCoordinator.session() &&
        !$('app').classList.contains('hidden')
      )
        toast(
          'Не удалось подтвердить выход: ' +
            err.message +
            '. Проверьте соединение и повторите.',
          true,
        );
    } finally {
      cancelPendingLogout = () => {};
      logoutPending = false;
      buttons.forEach((b) => (b.disabled = false));
      if (!loginPending) loginButton.disabled = false;
    }
  };
  $('logout').onclick = logout;
  $('mobileLogout').onclick = logout;
  $('navLogout').onclick = logout;
  $('showImport').onclick = importUI.open;
  $('closeImport').onclick = importUI.close;
  $('importModal').onclick = (e) => {
    if (e.target === $('importModal')) $('closeImport').click();
  };
  $('importModal').addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      $('closeImport').click();
    }
  });
  document.querySelectorAll('.profile-filters button').forEach(
    (b) =>
      (b.onclick = () => {
        profileFilter = b.dataset.filter;
        document.querySelectorAll('.profile-filters button').forEach((x) => {
          x.classList.toggle('active', x === b);
          x.setAttribute('aria-pressed', String(x === b));
        });
        render();
      }),
  );
  $('import').onclick = importUI.run;
  for (const id of ['links', 'importName']) {
    const field = $(id);
    field.addEventListener('input', importUI.markEdit);
    field.addEventListener('change', importUI.markEdit);
  }
  $('showAdd').onclick = () => {
    $('addProfileModal').classList.remove('hidden');
    $('newProfileType').focus();
  };
  $('cancelAddProfile').onclick = () =>
    $('addProfileModal').classList.add('hidden');
  $('addProfileModal').onclick = (e) => {
    if (e.target === $('addProfileModal'))
      $('addProfileModal').classList.add('hidden');
  };
  $('addProfileForm').onsubmit = (e) => {
    e.preventDefault();
    const p = newManualProfile($('newProfileType').value);
    $('addProfileModal').classList.add('hidden');
    openEdit(p);
  };
  $('profiles').onclick = (e) => {
    const b = e.target.closest('button[data-act]');
    if (b) profileActions.run(b.dataset.act, b.dataset.id);
  };
  document.addEventListener('click', (e) => {
    const button = e.target.closest('[data-help-open]');
    if (!button) return;
    const root = button.closest('#profileHelpContent') || $('tab-help'),
      target = root.querySelector(
        button.dataset.helpOpen === 'transport'
          ? '.transport-guide'
          : '.common-guide',
      );
    if (!target) return;
    target.open = true;
    target.scrollIntoView({
      behavior: matchMedia('(prefers-reduced-motion: reduce)').matches
        ? 'auto'
        : 'smooth',
      block: 'start',
    });
    target.querySelector('summary')?.focus();
  });
  profileHelpUI.init();
  $('editForm').onsubmit = profileSaveUI.save;
  $('closeEdit').onclick = closeEdit;
  document.addEventListener(
    'invalid',
    (e) => {
      const input = e.target;
      if (input.form && input.matches('input,select,textarea')) {
        e.preventDefault();
        showFieldIssue(input, validationText(input));
        if (input.form.id === 'editForm')
          $('editError').textContent =
            'Проверьте выделенные поля. Изменения не сохранены.';
      }
    },
    true,
  );
  document.addEventListener('input', (e) => {
    if (e.target.form && e.target.form.id !== 'editForm')
      clearFieldIssue(e.target);
  });
  document.addEventListener('change', (e) => {
    if (e.target.form && e.target.form.id !== 'editForm')
      clearFieldIssue(e.target);
  });
  for (const id of ['links', 'editLink'])
    $(id).addEventListener('input', () => resizeLinkField($(id)));
  $('fillProfileButton').onclick = profileFillUI.fill;
  $('clearProfileLink').onclick = () => {
    $('editLink').value = '';
    resizeLinkField($('editLink'));
    $('fillProfileMessage').textContent = '';
    $('fillProfileMessage').className = 'hint';
    profileEditorUI.markLinkEdited();
    $('editLink').focus();
  };
  $('editForm').addEventListener('input', (e) => {
    if (e.target.id === 'editLink') {
      profileEditorUI.markLinkEdited();
      $('fillProfileMessage').textContent = '';
      return;
    }
    profileEditorUI.markFieldEdited();
    clearFieldIssue(e.target);
    $('editError').textContent = '';
    if (profileEditorUI.getDraft())
      updateProfileRisk(profileEditorUI.getDraft());
  });
  $('editForm').addEventListener('change', (e) => {
    if (e.target.id === 'editLink') {
      profileEditorUI.markLinkEdited();
      return;
    }
    profileEditorUI.markFieldEdited();
    clearFieldIssue(e.target);
    $('editError').textContent = '';
    if (profileEditorUI.getDraft())
      updateProfileRisk(profileEditorUI.getDraft());
  });
  $('editModal').onclick = (e) => {
    if (e.target === $('editModal')) closeEdit();
  };
  $('editModal').addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (panelSelectUI.getOpenSelect()) {
        panelSelectUI.getOpenSelect().close(true);
        return;
      }
      e.preventDefault();
      closeEdit();
    } else if (e.key === 'Tab') {
      const nodes = [
        ...$('editModal').querySelectorAll(
          'button:not([disabled]),input:not([disabled]):not([type=hidden]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])',
        ),
      ].filter((x) => x.getClientRects().length && !x.closest('[inert]'));
      if (!nodes.length) return;
      const first = nodes[0],
        last = nodes[nodes.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    }
  });
  groupUI.init();
  $('closeTest').onclick = closeTest;
  $('speedStart').onclick = runSpeedTest;
  $('speedClose').onclick = closeSpeedTest;
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !$('testModal').classList.contains('hidden'))
      closeTest();
    if (e.key === 'Escape' && !$('speedModal').classList.contains('hidden'))
      closeSpeedTest();
  });
  ['settingsForm', 'tlsSettingsForm', 'webSettingsForm'].forEach((id) => {
    const f = $(id);
    f.addEventListener('input', settingsUI.markDirty);
    f.addEventListener('change', settingsUI.markDirty);
    f.onsubmit = settingsUI.save;
  });
  $('uiFont').addEventListener('change', (e) =>
    window.applyUiFont?.(e.target.value),
  );
  let uninstallPending = false;
  $('uninstallForm').onsubmit = async (e) => {
    e.preventDefault();
    if (uninstallPending) return;
    const error = $('uninstallError'),
      confirmText = $('uninstallConfirm').value,
      password = $('uninstallPassword').value,
      session = stateCoordinator.session();
    error.textContent = '';
    if (confirmText !== 'УДАЛИТЬ') {
      error.textContent = 'Введите УДАЛИТЬ для подтверждения.';
      return;
    }
    uninstallPending = true;
    const button = $('uninstallSubmit'),
      controls = [$('uninstallPassword'), $('uninstallConfirm')];
    button.disabled = true;
    try {
      if (
        !(await confirmPanel(
          'Остановить ядро и полностью удалить octabox вместе с профилями, настройками и паролем?',
          { title: 'Полное удаление', accept: 'Удалить', danger: true },
        ))
      )
        return;
      if (session !== stateCoordinator.session()) return;
      if (
        !$('settingsDialog').open ||
        $('uninstallConfirm').value !== confirmText ||
        $('uninstallPassword').value !== password
      ) {
        error.textContent =
          'Данные изменились. Проверьте их и подтвердите удаление заново.';
        return;
      }
      controls.forEach((c) => (c.disabled = true));
      await api('/api/uninstall', {
        method: 'POST',
        body: JSON.stringify({ confirm: confirmText, password }),
      });
      if (
        $('uninstallPassword').value === password &&
        $('uninstallConfirm').value === confirmText
      ) {
        $('uninstallPassword').value = '';
        $('uninstallConfirm').value = '';
      }
      stateCoordinator.transition();
      confirmUI.finish(false);
      sessionViews.suspend();
      if ($('settingsDialog').open) $('settingsDialog').close();
      logUI.stop();
      $('app').classList.add('hidden');
      $('login').classList.add('hidden');
      $('uninstallStatus').classList.remove('hidden');
    } catch (err) {
      if (session === stateCoordinator.session()) {
        const message =
          err.status && err.status < 500
            ? err.message
            : 'Результат удаления неизвестен. Проверьте состояние панели и устройства, прежде чем повторять.';
        if ($('settingsDialog').open) error.textContent = message;
        else toast(message, true);
      }
    } finally {
      uninstallPending = false;
      button.disabled = false;
      controls.forEach((c) => (c.disabled = false));
    }
  };

  let passwordChangePending = false;
  $('changePasswordForm').onsubmit = async (e) => {
    e.preventDefault();
    if (passwordChangePending) return;
    const current = $('currentPassword').value,
      password = $('newPassword').value,
      confirm = $('confirmPassword').value,
      error = $('changePasswordError'),
      n = new TextEncoder().encode(password).length;
    error.textContent = '';
    if (n < 8 || n > 72) {
      error.textContent = 'Новый пароль должен содержать от 8 до 72 байт.';
      return;
    }
    if (password !== confirm) {
      error.textContent = 'Новые пароли не совпадают.';
      return;
    }
    const session = stateCoordinator.session(),
      controls = [
        $('currentPassword'),
        $('newPassword'),
        $('confirmPassword'),
        $('changePasswordSubmit'),
      ];
    passwordChangePending = true;
    controls.forEach((c) => (c.disabled = true));
    try {
      await api('/api/change-password', {
        method: 'POST',
        body: JSON.stringify({ current, password, confirm }),
      });
      if (
        $('currentPassword').value === current &&
        $('newPassword').value === password &&
        $('confirmPassword').value === confirm
      )
        $('changePasswordForm').reset();
      if (session === stateCoordinator.session()) $('password').value = '';
      showLogin();
      $('loginError').textContent = 'Пароль изменён. Войдите с новым паролем.';
    } catch (err) {
      if (session === stateCoordinator.session())
        error.textContent =
          err.status && err.status < 500
            ? err.message
            : 'Результат смены пароля неизвестен. Проверьте соединение и попробуйте войти с новым паролем.';
    } finally {
      passwordChangePending = false;
      controls.forEach((c) => (c.disabled = false));
    }
  };

  inboundUI.init();
  window.addEventListener('beforeunload', (e) => {
    if (
      inboundUI.isDraftDirty() ||
      inboundUI.isEditorDirty() ||
      profileEditorUI.isDirty() ||
      settingsUI.isDirty() ||
      groupUI.isDirty()
    ) {
      e.preventDefault();
      e.returnValue = '';
    }
  });
  $('start').onclick = () => service('start');
  $('stop').onclick = () => service('stop');
  $('restart').onclick = () => service('restart');
  $('apply').onclick = () => service('apply');
  $('logFilter').onchange = logUI.filter;
  $('logSearch').oninput = logUI.filter;
  $('reloadLogs').onclick = logUI.load;
  $('clearLogs').onclick = async () => {
    if (
      !(await confirmPanel(
        'Очистить текущий журнал и все его архивы? Новые записи могут появиться снова.',
        { title: 'Очистка журнала', accept: 'Очистить', danger: true },
      ))
    )
      return;
    const button = $('clearLogs');
    button.disabled = true;
    try {
      await api('/api/logs/clear', { method: 'POST', body: '{}' });
      logUI.clearText();
      $('logFreshness').textContent = 'Обновляем журнал…';
      await logUI.load();
      toast('Журнал очищен');
    } catch (e) {
      toast(e.message, true);
    } finally {
      button.disabled = false;
    }
  };
  $('autoLogs').onchange = logUI.start;
  restoreUI.init();
  $('showConfig').onclick = async () => {
    const b = $('showConfig'),
      box = $('configPreview');
    if (!box.classList.contains('hidden')) {
      box.classList.add('hidden');
      b.textContent = 'Показать итоговый config.json';
      b.setAttribute('aria-expanded', 'false');
      return;
    }
    const session = stateCoordinator.session();
    b.disabled = true;
    try {
      const c = await api('/api/config');
      if (session !== stateCoordinator.session()) return;
      box.textContent = JSON.stringify(c, null, 2);
      box.classList.remove('hidden');
      b.textContent = 'Скрыть итоговый config.json';
      b.setAttribute('aria-expanded', 'true');
    } catch (e) {
      if (session === stateCoordinator.session()) toast(e.message, true);
    } finally {
      if (session === stateCoordinator.session()) b.disabled = false;
    }
  };
  // Fetch the first live snapshot alongside state; never reuse a slow/stale result.
  const started = performance.now(),
    initialController = new AbortController(),
    initialTimeout = setTimeout(() => initialController.abort(), 2000);
  const initialMonitor = fetch('/api/connections-status', {
    cache: 'no-store',
    signal: initialController.signal,
  })
    .then(async (r) => (r.ok ? { data: await r.json(), started } : null))
    .catch(() => null)
    .finally(() => clearTimeout(initialTimeout));
  const bootstrapSession = stateCoordinator.session();
  try {
    const snapshot = await api('/api/state');
    if (bootstrapSession !== stateCoordinator.session()) return;
    state = snapshot;
    showApp();
    const session = stateCoordinator.session();
    render();
    warmLive();
    switchTab('status', initialMonitor);
    setTimeout(() => {
      if (
        session === stateCoordinator.session() &&
        liveReady() &&
        !liveRecent(liveCache.log)
      )
        logUI.load();
    }, 1000);
    updateUI.poll();
  } catch (e) {
    if (
      bootstrapSession !== stateCoordinator.session() &&
      !(
        e.status === 401 &&
        stateCoordinator.session() === bootstrapSession + 1 &&
        !$('loginForm').classList.contains('hidden')
      )
    )
      return;
    const session = stateCoordinator.session();
    try {
      const status = await api('/api/setup-status');
      if (session !== stateCoordinator.session()) return;
      if (status.platform === 'ubuntu') configureUbuntuUI();
      if (status.needsSetup) showSetup();
      else showLogin();
    } catch (err) {
      if (session !== stateCoordinator.session()) return;
      showLogin();
      $('loginError').textContent =
        'Не удалось проверить состояние панели: ' + err.message;
    }
  }
});
// Poll only a small authenticated runtime status. A difference triggers the
// existing serialized state refresh; failures never invent an on/off state.
function createCoreWatch({
  ready,
  session,
  getCore,
  fetchStatus,
  refresh,
  isRefreshing,
}) {
  let inflight = false;
  async function check() {
    if (inflight || !ready() || isRefreshing()) return;
    inflight = true;
    const epoch = session();
    try {
      const observed = await fetchStatus();
      if (
        epoch !== session() ||
        !ready() ||
        !observed ||
        typeof observed.running !== 'boolean'
      )
        return;
      const current = getCore();
      if (!current || typeof current.running !== 'boolean') return;
      if (
        observed.running !== current.running ||
        (observed.running &&
          (observed.pid !== current.pid ||
            observed.startedAt !== current.startedAt))
      ) {
        if (!isRefreshing()) await refresh();
      }
    } catch (_) {
      /* The last known state remains; retry on the next poll. */
    } finally {
      inflight = false;
    }
  }
  return Object.freeze({ check });
}
const coreWatch = createCoreWatch({
  ready: liveReady,
  session: () => stateCoordinator.session(),
  getCore: () => state.core,
  fetchStatus: () => apiLive('/api/core/status'),
  refresh,
  isRefreshing: () => stateCoordinator.isRefreshing(),
});
setInterval(() => coreWatch.check(), 3000);
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) coreWatch.check();
});
// Diagnostic log view owns its timer, displayed text and in-flight request.
function createLogUI({
  $,
  apiLive,
  getLiveGeneration,
  liveCache,
  liveReady,
  liveRecent,
}) {
  let logTimer = null;
  function startLogTimer() {
    stopLogTimer();
    if ($('autoLogs').checked)
      logTimer = setInterval(() => {
        if (liveReady() && $('tab-diagnostics').classList.contains('active'))
          loadLogs();
      }, 4000);
  }
  function stopLogTimer() {
    if (logTimer) clearInterval(logTimer);
    logTimer = null;
  }
  let logText = '';
  function updateLogText(value) {
    const el = $('logs');
    if (el.textContent === value) return;
    const top = el.scrollTop,
      left = el.scrollLeft,
      bottom = el.scrollHeight - el.clientHeight - top < 3,
      selection = window.getSelection();
    let offsets = null;
    if (
      selection &&
      selection.rangeCount &&
      el.contains(selection.anchorNode) &&
      el.contains(selection.focusNode)
    ) {
      const offset = (node, pos) => {
        const range = document.createRange();
        range.selectNodeContents(el);
        range.setEnd(node, pos);
        return range.toString().length;
      };
      offsets = [
        offset(selection.anchorNode, selection.anchorOffset),
        offset(selection.focusNode, selection.focusOffset),
      ];
    }
    el.textContent = value;
    if (offsets && el.firstChild && selection.setBaseAndExtent) {
      const n = el.firstChild,
        max = n.length;
      selection.setBaseAndExtent(
        n,
        Math.min(offsets[0], max),
        n,
        Math.min(offsets[1], max),
      );
    }
    el.scrollTop = bottom ? el.scrollHeight : top;
    el.scrollLeft = left;
  }
  function filterLogs() {
    const mode = $('logFilter').value,
      query = $('logSearch').value.toLocaleLowerCase();
    const lines = logText.split('\n').filter((line) => {
      const level =
        mode === 'all' ||
        (mode === 'warn'
          ? /\b(warn(?:ing)?|error|fatal|panic)\b/i
          : /\b(error|fatal|panic)\b/i
        ).test(line);
      return level && (!query || line.toLocaleLowerCase().includes(query));
    });
    updateLogText(
      lines.join('\n') || (logText ? '(нет совпадений)' : '(журнал пуст)'),
    );
  }
  let logInFlight = null;
  function showLogSnapshot() {
    const entry = liveCache.log;
    if (liveRecent(entry)) {
      logText = entry.data.log || '';
      filterLogs();
      $('logError').textContent = entry.data.logError
        ? 'Ошибка записи журнала: ' + entry.data.logError
        : '';
      $('logFreshness').textContent =
        'Снимок на ' +
        new Date(entry.at).toLocaleTimeString('ru-RU') +
        '; обновляем…';
    } else {
      logText = '';
      filterLogs();
      $('logError').textContent = '';
      $('logFreshness').textContent = 'Загружаем журнал…';
    }
  }
  async function loadLogs() {
    if (!liveReady()) return;
    if (logInFlight) return logInFlight;
    const generation = getLiveGeneration();
    const request = (async () => {
      try {
        const r = await apiLive('/api/logs?lines=300');
        if (generation !== getLiveGeneration() || !liveReady()) return;
        liveCache.log = { data: r, at: Date.now() };
        if ($('tab-diagnostics').classList.contains('active')) {
          logText = r.log || '';
          filterLogs();
          $('logError').textContent = r.logError
            ? 'Ошибка записи журнала: ' + r.logError
            : '';
          $('logFreshness').textContent =
            'Проверено в ' +
            new Date(liveCache.log.at).toLocaleTimeString('ru-RU');
        }
      } catch (e) {
        if (
          generation === getLiveGeneration() &&
          liveReady() &&
          $('tab-diagnostics').classList.contains('active')
        ) {
          $('logError').textContent = e.message;
          $('logFreshness').textContent = liveCache.log
            ? 'Не удалось обновить; показан снимок на ' +
              new Date(liveCache.log.at).toLocaleTimeString('ru-RU')
            : 'Не удалось загрузить журнал';
        }
      } finally {
        logInFlight = null;
        if (
          generation !== getLiveGeneration() &&
          liveReady() &&
          $('tab-diagnostics').classList.contains('active')
        )
          loadLogs();
      }
    })();
    logInFlight = request;
    return request;
  }

  function clearText() {
    logText = '';
    $('logs').textContent = '';
  }
  return Object.freeze({
    start: startLogTimer,
    stop: stopLogTimer,
    showSnapshot: showLogSnapshot,
    load: loadLogs,
    filter: filterLogs,
    clearText,
    updateText: updateLogText,
  });
}
const logUI = createLogUI({
  $,
  apiLive,
  getLiveGeneration: () => liveRuntime.generation(),
  liveCache,
  liveReady,
  liveRecent,
});
// Update workflow owns its polling and upload state; services are explicit.
function createUpdateUI({
  $,
  api,
  confirmPanel,
  getPlatform,
  getVersion,
  hasDirtyChanges,
  refresh,
  showLogin,
  toast,
}) {
  const updateReloadKey = 'sbx-update-reload-pending';
  function updateReloadMarker() {
    try {
      return sessionStorage.getItem(updateReloadKey) || '';
    } catch (e) {
      return '';
    }
  }
  function setUpdateReloadMarker(value) {
    try {
      if (value) sessionStorage.setItem(updateReloadKey, value);
      else sessionStorage.removeItem(updateReloadKey);
    } catch (e) {}
  }
  function reloadAfterUpdate() {
    if (updateReloadMarker() !== 'pending') return false;
    setUpdateReloadMarker('reloaded');
    location.reload();
    return true;
  }
  let preparedUpdate = null,
    updateBusy = false,
    updateUploading = false,
    updateInstalling = false,
    updatePollTimer = null,
    updatePollRequest = null,
    updatePollEpoch = 0,
    githubUpdate = null,
    preparedSource = 'file';
  function stopUpdatePoll() {
    clearTimeout(updatePollTimer);
    updatePollTimer = null;
    updatePollEpoch++;
    updatePollRequest = null;
  }
  function scheduleUpdatePoll() {
    if (updatePollTimer === null)
      updatePollTimer = setTimeout(() => {
        updatePollTimer = null;
        pollUpdate();
      }, 3000);
  }
  function showUpdateResult(status) {
    const messages = {
      starting: 'Установка запускается…',
      installing:
        (getPlatform() === 'ubuntu' ? 'Dpkg' : 'Opkg') +
        ' устанавливает пакет. Панель может временно отключиться.',
      succeeded:
        (getPlatform() === 'ubuntu' ? 'Dpkg' : 'Opkg') +
        ' сообщил об успешном завершении. Проверьте установленную и запущенную версию панели.',
      failed:
        (getPlatform() === 'ubuntu' ? 'Dpkg' : 'Opkg') +
        ' сообщил об ошибке. Проверьте журнал установки по SSH.',
      none: '',
    };
    if (messages[status] !== undefined)
      $('updateProgress').textContent = messages[status];
  }
  async function pollUpdate() {
    if ((updateUploading || preparedUpdate) && !updateInstalling) return;
    if (updatePollRequest) return updatePollRequest;
    clearTimeout(updatePollTimer);
    updatePollTimer = null;
    const epoch = updatePollEpoch;
    const run = async () => {
      let data;
      try {
        const controller = new AbortController(),
          timeout = setTimeout(() => controller.abort(), 8000);
        let r;
        try {
          r = await fetch('/api/update/status', {
            cache: 'no-store',
            signal: controller.signal,
          });
        } finally {
          clearTimeout(timeout);
        }
        if (epoch !== updatePollEpoch) return;
        if (r.status === 401) {
          if (updateInstalling && reloadAfterUpdate()) return;
          stopUpdatePoll();
          updateBusy = false;
          updateInstalling = false;
          preparedUpdate = null;
          $('updatePrepared').classList.add('hidden');
          showLogin();
          $('loginError').textContent =
            'Панель перезапущена. Войдите снова для проверки состояния обновления.';
          return;
        }
        if (!r.ok) throw new Error('HTTP ' + r.status);
        data = await r.json();
        if (
          !['starting', 'installing', 'succeeded', 'failed', 'none'].includes(
            data.status,
          )
        )
          throw new Error('неизвестное состояние');
      } catch (e) {
        if (epoch === updatePollEpoch) {
          $('updateProgress').textContent = updateInstalling
            ? 'Ожидаем ответ панели. Повторяем проверку состояния обновления…'
            : 'Не удалось получить состояние обновления. Повторяем запрос…';
          scheduleUpdatePoll();
        }
        return;
      }
      if (epoch !== updatePollEpoch) return;
      if (
        updateReloadMarker() === 'uncertain' &&
        ['succeeded', 'failed', 'none'].includes(data.status)
      ) {
        setUpdateReloadMarker('');
        updateBusy = false;
        updateInstalling = false;
        $('installUpdate').disabled = false;
        $('uploadUpdate').disabled = !$('updateFile').files.length;
        $('updateProgress').textContent =
          'Не удалось подтвердить запуск установки: показанное состояние может относиться к предыдущему обновлению. Проверьте установленную версию и журнал.';
        return;
      }
      if (
        updateReloadMarker() === 'uncertain' &&
        ['starting', 'installing'].includes(data.status)
      )
        setUpdateReloadMarker('pending');
      showUpdateResult(data.status);
      if (['starting', 'installing'].includes(data.status)) {
        updateBusy = true;
        updateInstalling = true;
        $('installUpdate').disabled = true;
        $('uploadUpdate').disabled = true;
        scheduleUpdatePoll();
        return;
      }
      if (
        data.status === 'succeeded' &&
        updateInstalling &&
        reloadAfterUpdate()
      )
        return;
      if (data.status === 'failed') {
        if (updateReloadMarker() === 'reloaded')
          toast(
            'Установка завершилась ошибкой. Проверьте журнал обновления в настройках.',
            true,
          );
        setUpdateReloadMarker('');
      }
      updateBusy = false;
      updateInstalling = false;
      $('installUpdate').disabled = false;
      $('uploadUpdate').disabled = !$('updateFile').files.length;
      if (data.status === 'succeeded') {
        if (updateReloadMarker() === 'reloaded')
          toast(
            'Установка завершена. Проверьте установленную и запущенную версию в настройках.',
          );
        setUpdateReloadMarker('');
        preparedUpdate = null;
        $('updatePrepared').classList.add('hidden');
        try {
          await refresh();
        } catch (e) {
          $('updateError').textContent =
            'Статус установки получен, но не удалось обновить сведения о версии. Проверьте статус панели позже.';
        }
      }
    };
    const request = run();
    updatePollRequest = request;
    try {
      return await request;
    } finally {
      if (epoch === updatePollEpoch && updatePollRequest === request)
        updatePollRequest = null;
    }
  }
  function uploadUpdateFile(file) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/update/upload');
      xhr.setRequestHeader('Content-Type', 'application/octet-stream');
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable)
          $('updateProgress').textContent =
            `Загрузка: ${Math.floor((e.loaded / e.total) * 100)}%`;
      };
      xhr.onerror = () => reject(new Error('Не удалось загрузить файл'));
      xhr.onabort = () => reject(new Error('Загрузка прервана'));
      xhr.onload = () => {
        let data = {};
        try {
          data = JSON.parse(xhr.responseText);
        } catch (e) {}
        if (xhr.status === 401) showLogin();
        if (xhr.status < 200 || xhr.status >= 300)
          reject(new Error(data.error || `HTTP ${xhr.status}`));
        else resolve(data);
      };
      xhr.send(file);
    });
  }
  function downloadGitHubUpdateFile() {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/update/github');
      xhr.setRequestHeader('Content-Type', 'application/json');
      xhr.onprogress = (e) => {
        if (e.lengthComputable)
          $('updateProgress').textContent =
            `Скачивание с GitHub: ${Math.floor((e.loaded / e.total) * 100)}%`;
      };
      xhr.onerror = () =>
        reject(new Error('Не удалось скачать пакет с GitHub'));
      xhr.onabort = () => reject(new Error('Скачивание прервано'));
      xhr.onload = () => {
        let data = {};
        try {
          data = JSON.parse(xhr.responseText);
        } catch (e) {}
        if (xhr.status === 401) showLogin();
        if (xhr.status < 200 || xhr.status >= 300)
          reject(new Error(data.error || `HTTP ${xhr.status}`));
        else resolve(data);
      };
      xhr.send('{}');
    });
  }
  function setupUpdateUI() {
    $('updateFile').onchange = () => {
      $('allowDowngrade').checked = false;
      const f = $('updateFile').files[0];
      $('updateFileName').textContent = f?.name || 'Файл не выбран';
      $('uploadUpdate').disabled = !f;
      preparedUpdate = null;
      $('updatePrepared').classList.add('hidden');
      $('updateError').textContent = '';
    };
    $('uploadUpdate').onclick = async () => {
      if (updateBusy) return;
      const f = $('updateFile').files[0];
      if (!f) return;
      if (f.size > 100 * 1024 * 1024) {
        $('updateError').textContent = 'Файл больше 100 МиБ';
        return;
      }
      updateBusy = true;
      updateUploading = true;
      stopUpdatePoll();
      $('uploadUpdate').disabled = true;
      $('updateError').textContent = '';
      $('updatePrepared').classList.add('hidden');
      try {
        preparedUpdate = await uploadUpdateFile(f);
        preparedSource = 'file';
        $('updateDetails').textContent =
          `Текущая версия панели: ${getVersion() || 'неизвестна'} · Пакет: octabox ${preparedUpdate.version} · ${preparedUpdate.architecture} · ${(preparedUpdate.size / 1048576).toFixed(1)} МиБ · SHA-256: ${preparedUpdate.sha256}`;
        $('updateProgress').textContent =
          'Пакет загружен и проверен по формату. Подлинность не подтверждена.';
        $('updatePrepared').classList.remove('hidden');
      } catch (e) {
        $('updateError').textContent = e.message;
        $('updateProgress').textContent = '';
      } finally {
        updateBusy = false;
        updateUploading = false;
        $('uploadUpdate').disabled = false;
      }
    };
    $('installUpdate').onclick = async () => {
      if (updateBusy || !preparedUpdate) return;
      const allowDowngrade =
        getPlatform() !== 'ubuntu' && $('allowDowngrade').checked;
      const expected = $('updateExpectedHash').value.trim().toLowerCase(),
        password = $('updatePassword').value;
      if (expected && !/^[a-f0-9]{64}$/.test(expected)) {
        $('updateError').textContent =
          'SHA-256 должен содержать 64 шестнадцатеричных символа.';
        return;
      }
      if (expected && expected !== preparedUpdate.sha256) {
        $('updateError').textContent =
          'SHA-256 не совпадает: установка отменена.';
        return;
      }
      if (!password) {
        $('updateError').textContent = 'Введите пароль панели';
        return;
      }
      if (hasDirtyChanges()) {
        $('updateError').textContent =
          'Сначала сохраните или отмените несохранённые изменения.';
        return;
      }
      const message = allowDowngrade
        ? 'Разрешить установку более старой версии ' +
          preparedUpdate.version +
          '? Сначала скачайте резервную копию и подготовьте восстановление по SSH. Старый пакет может не поддерживать текущие настройки и содержать уязвимости; данные могут быть потеряны. Пакет выполнит скрипты от root, служба и соединения прервутся.'
        : 'Установить ' +
          (preparedSource === 'github'
            ? 'скачанный с GitHub '
            : 'загруженный ') +
          (getPlatform() === 'ubuntu' ? 'DEB' : 'IPK') +
          '? Пакет выполнит скрипты от root. Панель и ядро остановятся, соединения прервутся; настройки сторонних программ не изменятся. Несохранённые изменения в открытой панели могут быть потеряны при автоматическом обновлении страницы.';
      if (
        !(await confirmPanel(message, {
          title: allowDowngrade
            ? 'Установка старой версии'
            : 'Обновление панели',
          accept: allowDowngrade ? 'Разрешить и установить' : 'Установить',
          danger: true,
        }))
      )
        return;
      stopUpdatePoll();
      updateInstalling = true;
      updateBusy = true;
      $('installUpdate').disabled = true;
      $('uploadUpdate').disabled = true;
      $('updateError').textContent = '';
      setUpdateReloadMarker('uncertain');
      try {
        await api('/api/update/install', {
          method: 'POST',
          body: JSON.stringify({
            confirm: true,
            password,
            sha256: preparedUpdate.sha256,
            allowDowngrade,
            confirmDowngrade: allowDowngrade,
          }),
        });
        $('updatePassword').value = '';
        setUpdateReloadMarker('pending');
        showUpdateResult('starting');
        scheduleUpdatePoll();
      } catch (e) {
        $('updatePassword').value = '';
        if (e.status || e.message === 'unauthorized') {
          setUpdateReloadMarker('');
          $('updateError').textContent = e.message;
          updateBusy = false;
          updateInstalling = false;
          $('installUpdate').disabled = false;
          $('uploadUpdate').disabled = false;
        } else {
          $('updateProgress').textContent =
            'Ответ на запуск не получен. Проверяем состояние установки…';
          scheduleUpdatePoll();
        }
      }
    };
    $('checkGitHubUpdate').onclick = async () => {
      if (updateBusy) return;
      updateBusy = true;
      const btn = $('checkGitHubUpdate');
      btn.disabled = true;
      $('updateError').textContent = '';
      try {
        githubUpdate = await api('/api/update/github/status?refresh=1');
        const info = $('githubUpdateInfo');
        if (!githubUpdate.assetAvailable) {
          info.textContent = `В последнем релизе (${githubUpdate.latestVersion}) нет пакета для этой платформы.`;
          $('downloadGitHubUpdate').classList.add('hidden');
        } else if (githubUpdate.updateAvailable) {
          const size = githubUpdate.assetSize
            ? ` · ${(githubUpdate.assetSize / 1048576).toFixed(1)} МиБ`
            : '';
          info.textContent = `Доступна версия ${githubUpdate.latestVersion} (текущая ${getVersion() || githubUpdate.currentVersion}) · ${githubUpdate.assetName}${size}`;
          $('downloadGitHubUpdate').classList.remove('hidden');
        } else {
          info.textContent = `Установлена актуальная версия ${getVersion() || githubUpdate.currentVersion}.`;
          $('downloadGitHubUpdate').classList.add('hidden');
        }
      } catch (e) {
        $('updateError').textContent = e.message;
        githubUpdate = null;
        $('downloadGitHubUpdate').classList.add('hidden');
      } finally {
        updateBusy = false;
        btn.disabled = false;
      }
    };
    $('downloadGitHubUpdate').onclick = async () => {
      if (updateBusy || !githubUpdate?.updateAvailable) return;
      updateBusy = true;
      updateUploading = true;
      stopUpdatePoll();
      const btn = $('downloadGitHubUpdate');
      btn.disabled = true;
      $('checkGitHubUpdate').disabled = true;
      $('updateError').textContent = '';
      $('updatePrepared').classList.add('hidden');
      $('githubUpdateInfo').textContent = 'Скачиваем пакет с GitHub…';
      $('updateProgress').textContent = 'Скачивание с GitHub…';
      try {
        preparedUpdate = await downloadGitHubUpdateFile();
        preparedSource = 'github';
        $('updateDetails').textContent =
          `Текущая версия панели: ${getVersion() || 'неизвестна'} · Пакет с GitHub: octabox ${preparedUpdate.version} · ${preparedUpdate.architecture} · ${(preparedUpdate.size / 1048576).toFixed(1)} МиБ · SHA-256: ${preparedUpdate.sha256}`;
        $('updateProgress').textContent =
          'Пакет скачан с GitHub и сверен по SHA256SUMS.txt из релиза.';
        $('updatePrepared').classList.remove('hidden');
        $('githubUpdateInfo').textContent =
          `Пакет версии ${preparedUpdate.version} готов к установке ниже.`;
      } catch (e) {
        $('updateError').textContent = e.message;
        $('updateProgress').textContent = '';
        $('githubUpdateInfo').textContent =
          'Не удалось скачать пакет с GitHub. Проверьте сеть и попробуйте ещё раз.';
      } finally {
        updateBusy = false;
        updateUploading = false;
        btn.disabled = false;
        $('checkGitHubUpdate').disabled = false;
      }
    };
    $('tab-settings')
      .querySelector('.update-card')
      .addEventListener('toggle', (e) => {
        if (e.target.open) pollUpdate();
      });
  }

  return Object.freeze({ init: setupUpdateUI, poll: pollUpdate });
}
const updateUI = createUpdateUI({
  $,
  api,
  confirmPanel,
  getPlatform: () => state.platform,
  getVersion: () => state.version,
  hasDirtyChanges: () =>
    inboundUI.isDraftDirty() ||
    inboundUI.isEditorDirty() ||
    profileEditorUI.isDirty() ||
    settingsUI.isDirty() ||
    groupUI.isDirty(),
  refresh,
  showLogin,
  toast,
});
// Groups own their editor and request state; panel services are explicit.
function createGroupsUI({
  $,
  api,
  apiLive,
  applyPanelOrder,
  busyLabel,
  confirmApply,
  confirmPanel,
  esc,
  getInboundDirty,
  getLiveGeneration,
  getOpenSelect,
  getProfileDirty,
  getSettingsDirty,
  getState,
  hasPendingConfirmation,
  inboundBadge,
  inboundsFromSettings,
  invalidateLive,
  liveCache,
  liveReady,
  liveRecent,
  loadInboundStatus,
  panelOrderedItems,
  refresh,
  setText,
  toast,
  warmLive,
}) {
  const groupGaugeSVG =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m12 14 4-4"/><path d="M3.3 19a10 10 0 1 1 17.4 0"/></svg>';
  const groupNextSVG =
    '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.34-5.66M20 3v5h-5"/></svg>';
  let groupDraft = null,
    groupDirty = false,
    groupSaving = false,
    groupListKey = '',
    groupPreviousFocus = null,
    groupAppWasInert = false;
  function groupById(id) {
    return (getState().settings.groups || []).find((g) => g.id === id);
  }
  function renderGroups(rebuildEditor = true) {
    const list = $('groupList'),
      editor = $('groupEditor');
    if (!list || !editor) return;
    const groups = panelOrderedItems(
        'groups',
        getState().settings.groups || [],
      ),
      listKey = JSON.stringify([
        groups,
        getState().profiles.map((p) => [p.id, p.name, p.type, p.enabled]),
        inboundsFromSettings().map((i) => [i.target, i.name, i.enabled]),
      ]);
    if (listKey !== groupListKey) {
      groupListKey = listKey;
      const markup = groups.length
        ? groups
            .map((g) => {
              const assigned = inboundsFromSettings().filter(
                (i) => i.target === 'group:' + g.id,
              );
              return `<div class="group-card" data-group-id="${esc(g.id)}" data-group-type="${g.type === 'urltest' ? 'urltest' : 'fallback'}"><div class="group-card-identity"><div class="group-card-icon ${g.type === 'urltest' ? 'group-icon-blue' : ''}" aria-hidden="true">${g.type === 'urltest' ? groupGaugeSVG : groupNextSVG}</div><div class="group-card-title"><h3>${esc(g.name)} <span class="tag ${g.type === 'urltest' ? 'group-tag-urltest' : ''}">${g.type === 'urltest' ? 'URLTEST' : 'FALLBACK'}</span></h3><p class="group-card-description">${g.type === 'urltest' ? 'Выбор по результатам проверки' : 'Перебор по приоритету'}</p><div class="hint group-runtime-status"><span class="group-runtime-reserve" aria-hidden="true">Фиолетовый — последний использованный; до первого соединения — первый в списке</span><span class="group-runtime-reserve" aria-hidden="true">Группа не используется работающим ядром</span><span class="group-runtime-value">Проверяем состояние…</span></div></div></div><div class="group-card-details"><span class="group-card-label">${g.type === 'urltest' ? 'Участники' : 'Порядок участников'}</span><div class="group-card-members" aria-label="Профили группы">${g.profiles
                .map((id, i) => {
                  const p = getState().profiles.find((p) => p.id === id);
                  return `${i ? `${g.type === 'urltest' ? '<span class="group-member-arrow" aria-hidden="true">·</span>' : arrowSVG('group-member-arrow')}` : ''}<span class="group-outbound" data-member-id="${esc(id)}"><span class="group-outbound-name">${esc(p?.name || 'Профиль не найден')}</span>${p?.type ? `<span class="outbound-protocol-badge">${esc(p.type)}</span>` : ''}${p && !p.enabled ? '<span class="outbound-option-disabled">(выкл)</span>' : ''}</span>`;
                })
                .join(
                  '',
                )}</div><p class="group-card-assigned">${assigned.length ? 'Входы: ' + assigned.map((i) => esc(i.name || inboundBadge(i)) + (i.enabled ? '' : ' (выкл)')).join(', ') : 'Нет привязанных входов'}</p></div><div class="row"><button type="button" class="small ghost" data-group-edit="${esc(g.id)}">Изменить</button><button type="button" class="small danger" data-group-delete="${esc(g.id)}">Удалить</button></div></div>`;
            })
            .join('')
        : '<p class="hint">Групп пока нет. Создайте группу и выберите её во входе.</p>';
      const fragment = document.createElement('template');
      fragment.innerHTML = markup;
      const old = new Map(
        [...list.querySelectorAll(':scope > .group-card')].map((card) => [
          card.dataset.groupId,
          card,
        ]),
      );
      let index = 0;
      for (const candidate of [...fragment.content.children]) {
        let node = candidate;
        const key = candidate.dataset.groupId;
        if (key !== undefined) {
          const previous = old.get(key),
            signature = candidate.outerHTML;
          if (previous && previous._groupMarkup === signature) {
            node = previous;
            old.delete(key);
          } else {
            candidate._groupMarkup = signature;
            if (previous) {
              previous.replaceWith(candidate);
              old.delete(key);
            }
          }
        }
        const current = list.children[index];
        if (current !== node) list.insertBefore(node, current || null);
        index++;
      }
      for (const node of old.values()) node.remove();
      while (list.children.length > index) list.lastElementChild.remove();
      if (liveRecent(liveCache.group)) paintGroupStatus(liveCache.group.data);
    }

    applyPanelOrder('groups');
    if ($('tab-groups').classList.contains('active')) loadGroupStatus();
    if (!rebuildEditor && groupDraft && $('groupMembers')) {
      renderGroupMembers();
      return;
    }
    if (!rebuildEditor && !groupDraft && !$('groupName')) return;
    if (!groupDraft) {
      editor.innerHTML =
        '<h2>Редактор группы</h2><p class="hint">Выберите группу или создайте новую.</p>';
      return;
    }
    const g = groupDraft,
      available = getState().profiles.filter(
        (p) => p.enabled && !g.profiles.includes(p.id),
      );
    editor.innerHTML = `<div class="group-modal-heading"><h2 id="groupModalTitle">${g.isNew ? 'Новая группа' : 'Редактирование группы'}</h2><button type="button" class="ghost group-modal-close" id="groupClose" aria-label="Закрыть редактор группы">×</button></div><label class="group-editor-label">Название<input id="groupName" maxlength="100" value="${esc(g.name)}" placeholder="Основное подключение"></label><label class="group-editor-label">Тип группы<select id="groupType"><option value="fallback" ${g.type !== 'urltest' ? 'selected' : ''}>Fallback — по приоритету</option><option value="urltest" ${g.type === 'urltest' ? 'selected' : ''}>URLTest — по задержке</option></select></label>${g.type === 'urltest' ? `<label class="group-editor-label">URL проверки<input id="groupURL" value="${esc(g.url || '')}" placeholder="https://www.gstatic.com/generate_204"></label><p class="hint">Пусто — Google gstatic по умолчанию ядра. Используйте надёжный HTTP(S)-адрес. Проверяется ответ, а не его статус; результат зависит от сайта.</p><label class="group-editor-label">Интервал проверки<input id="groupInterval" value="${esc(g.interval || '')}" placeholder="3m"></label><p class="hint">Пусто — 3 минуты. Допустимо от 10s до 30m. Ядро проверяет участников при запуске и периодически, пока группа используется; при простое проверки приостанавливаются.</p><label class="group-editor-label">Допуск задержки, мс<input id="groupTolerance" type="number" min="1" max="65535" step="1" value="${esc(g.tolerance || '')}" placeholder="50"></label><p class="hint">Пусто — 50 мс. Группа не переключается только из-за небольшой разницы задержек; допустимо от 1 до 65535 мс.</p><label class="group-editor-label">Время простоя<input id="groupIdleTimeout" value="${esc(g.idleTimeout || '')}" placeholder="30m"></label><p class="hint">Пусто — 30 минут. После простоя проверки приостанавливаются. От 10s до 24h; не меньше интервала проверки.</p><label class="check group-interrupt"><input id="groupInterrupt" type="checkbox" ${g.interruptExistConnections ? 'checked' : ''}> Прерывать существующие соединения при переключении</label><p class="hint">Выключено по умолчанию. При включении активные соединения могут оборваться, приложениям потребуется переподключиться.</p>` : `<label class="group-editor-label">Время исключения после ошибки<input id="groupTimeout" value="${esc(g.blacklistTimeout || '')}" placeholder="1m"></label><p class="hint">Пусто — 1 минута по умолчанию ядра; например 30s или 2m. Это не кулдаун кнопки проверки.</p>`}<h3 class="group-order-heading">Порядок профилей</h3><p class="hint">${g.type === 'urltest' ? 'URLTest выбирает по задержке, а не по приоритету; проверка не подтверждает работу пользовательского UDP.' : 'Первый — приоритетный. Только включённые профили.'}</p><div id="groupMembers"></div><div class="group-add-line"><label>Добавить профиль<select id="groupProfile"></select></label></div><p class="hint group-add-hint">Выберите профиль — он сразу добавится в группу.</p><div class="group-warning">Ядро перезапустится, только если изменится его рабочая конфигурация. Тогда соединения прервутся. Сбой уже установленного соединения может не вызвать переключение.</div><p id="groupError" class="error" role="alert"></p><div class="row"><button type="button" id="groupSave">Сохранить и применить</button><button type="button" class="ghost" id="groupCancel">Отмена</button></div>`;
    renderGroupMembers();
  }
  function renderGroupMembers() {
    if (!groupDraft || !$('groupMembers') || !$('groupProfile')) return;
    const g = groupDraft,
      profiles = new Map(getState().profiles.map((p) => [p.id, p]));
    const members =
      g.profiles
        .map((id, i) => {
          const memberName = profiles.get(id)?.name || 'Не найден';
          return `<div class="group-member"><span class="group-index">${i + 1}</span><strong>${esc(memberName)}</strong><button type="button" class="small ghost" data-group-move="${i}" data-dir="-1" aria-label="Переместить «${esc(memberName)}» выше" ${i === 0 ? 'disabled' : ''}>↑</button><button type="button" class="small ghost" data-group-move="${i}" data-dir="1" aria-label="Переместить «${esc(memberName)}» ниже" ${i === g.profiles.length - 1 ? 'disabled' : ''}>↓</button><button type="button" class="small danger" data-group-remove="${i}" aria-label="Убрать «${esc(memberName)}» из группы">×</button></div>`;
        })
        .join('') || '<p class="hint">Добавьте хотя бы один профиль.</p>';
    const root = $('groupMembers');
    if (root._content !== members) {
      root.innerHTML = members;
      root._content = members;
    }
    const available = getState().profiles.filter(
      (p) => p.enabled && !g.profiles.includes(p.id),
    );
    const options =
      '<option value="">Выберите профиль</option>' +
      available
        .map(
          (p) =>
            `<option value="${esc(p.id)}" data-outbound-name="${esc(p.name)}" data-outbound-type="${esc(p.type)}">${esc(p.name)} [${esc(p.type)}]</option>`,
        )
        .join('');
    const select = $('groupProfile');
    if (select._content !== options) {
      const current = select.value;
      if (getOpenSelect() && getOpenSelect().popup === select._panelPopup)
        getOpenSelect().close();
      select.innerHTML = options;
      select._content = options;
      select.value = available.some((p) => p.id === current) ? current : '';
    }
  }
  let groupStatusRequest = false,
    groupStatusEpoch = 0;
  function paintGroupStatus(data) {
    for (const card of $('groupList').querySelectorAll('[data-group-id]')) {
      const item = data && data[card.dataset.groupId],
        selected = item?.state === 'selected' && item.profileId;
      for (const badge of card.querySelectorAll('[data-member-id]')) {
        const active = !!selected && badge.dataset.memberId === selected;
        if (badge.classList.contains('group-outbound-active') !== active)
          badge.classList.toggle('group-outbound-active', active);
      }
      const label = card.querySelector('.group-runtime-value');
      let text;
      if (data === undefined) text = 'Проверяем состояние…';
      else if (item?.state === 'selected' && selected)
        text =
          card.dataset.groupType === 'urltest'
            ? 'Фиолетовый — выбран ядром для TCP'
            : 'Фиолетовый — последний использованный; до первого соединения — первый в списке';
      else if (item?.state === 'waiting') text = 'Профиль пока не выбран';
      else if (item?.state === 'inactive')
        text = 'Группа не используется работающим ядром';
      else text = 'Статус недоступен';
      setText(label, text);
    }
  }
  async function loadGroupStatus() {
    if (groupStatusRequest || !liveReady()) return;
    groupStatusRequest = true;
    const generation = getLiveGeneration();
    try {
      const data = await apiLive('/api/group-status');
      if (generation === getLiveGeneration() && liveReady()) {
        liveCache.group = { data, at: Date.now() };
        if ($('tab-groups').classList.contains('active')) {
          paintGroupStatus(data);
          setText($('groupFreshness'), '');
        }
      }
    } catch (e) {
      if (generation === getLiveGeneration()) {
        if (liveReady() && $('tab-groups').classList.contains('active')) {
          if (liveCache.group) {
            setText(
              $('groupFreshness'),
              'Не удалось обновить · снимок на ' +
                new Date(liveCache.group.at).toLocaleTimeString('ru-RU'),
            );
          } else {
            paintGroupStatus(null);
            setText($('groupFreshness'), 'Состояние недоступно');
          }
        }
      }
    } finally {
      groupStatusRequest = false;
      if (
        generation !== getLiveGeneration() &&
        liveReady() &&
        $('tab-groups').classList.contains('active')
      )
        loadGroupStatus();
    }
  }
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) {
      invalidateLive();
      groupStatusEpoch++;
    } else if (liveReady()) {
      warmLive();
      if ($('tab-groups')?.classList.contains('active')) loadGroupStatus();
      if ($('tab-mapping')?.classList.contains('active')) loadInboundStatus();
    }
  });
  setInterval(() => {
    if (!liveReady()) return;
    if ($('tab-groups')?.classList.contains('active')) loadGroupStatus();
    else if (
      (getState().settings.groups || []).length &&
      !liveRecent(liveCache.group)
    )
      loadGroupStatus();
    if (
      !$('tab-mapping')?.classList.contains('active') &&
      inboundsFromSettings().length &&
      !liveRecent(liveCache.inbound)
    )
      loadInboundStatus();
  }, 5000);
  function syncGroupDraft() {
    if (!groupDraft) return;
    groupDraft.name = $('groupName').value;
    const timeout = $('groupTimeout'),
      url = $('groupURL'),
      interval = $('groupInterval'),
      tolerance = $('groupTolerance'),
      idle = $('groupIdleTimeout'),
      interrupt = $('groupInterrupt');
    if (timeout) groupDraft.blacklistTimeout = timeout.value.trim();
    if (url) groupDraft.url = url.value.trim();
    if (interval) groupDraft.interval = interval.value.trim();
    if (tolerance)
      groupDraft.tolerance =
        tolerance.value === '' ? 0 : Number(tolerance.value);
    if (idle) groupDraft.idleTimeout = idle.value.trim();
    if (interrupt) groupDraft.interruptExistConnections = interrupt.checked;
  }
  function openGroupModal() {
    groupPreviousFocus = document.activeElement;
    groupAppWasInert = $('app').inert;
    $('app').inert = true;
    $('groupModal').classList.remove('hidden');
    $('groupModal').querySelector('.modal-card').scrollTop = 0;
    $('groupName')?.focus();
  }
  function finishGroupModal() {
    const modal = $('groupModal');
    if (modal.classList.contains('hidden')) return;
    modal.classList.add('hidden');
    $('app').inert = groupAppWasInert;
    groupDraft = null;
    groupDirty = false;
    if (getOpenSelect()) getOpenSelect().close();
    const focus = groupPreviousFocus;
    groupPreviousFocus = null;
    if (focus?.isConnected && !focus.disabled) focus.focus();
    else $('groupNew')?.focus();
  }
  async function closeGroupModal() {
    if (
      groupSaving ||
      hasPendingConfirmation() ||
      $('groupModal').classList.contains('hidden')
    )
      return;
    const changed =
      groupDraft &&
      (!groupDraft.isNew
        ? groupDirty
        : groupDraft.name.trim() || groupDraft.profiles.length);
    if (
      changed &&
      !(await confirmPanel('Отменить несохранённые изменения группы?', {
        title: 'Несохранённая группа',
        accept: 'Отменить изменения',
      }))
    )
      return;
    if (groupSaving || $('groupModal').classList.contains('hidden')) return;
    finishGroupModal();
    renderGroups();
  }

  async function persistGroups(groups) {
    if (groupSaving) return false;
    if (getInboundDirty() || getProfileDirty() || getSettingsDirty()) {
      toast('Сначала сохраните или отмените изменения в других разделах', true);
      return false;
    }
    if (!(await confirmApply())) return false;
    groupSaving = true;
    const editor = $('groupEditor'),
      saveButton = $('groupSave'),
      restoreLabel = busyLabel(saveButton, 'Сохранение…');
    if (saveButton) saveButton.disabled = true;
    editor.inert = true;
    try {
      const savedGroupId = groupDraft?.id,
        wasOpen = !$('groupModal').classList.contains('hidden');
      const s = structuredClone(getState().settings);
      s.groups = groups;
      const result = await api('/api/settings?apply=1&skipUnchanged=1', {
        method: 'POST',
        body: JSON.stringify(s),
      });
      groupDirty = false;
      finishGroupModal();
      groupDraft = null;
      await refresh();
      if (wasOpen)
        (
          document.querySelector(
            `[data-group-edit="${CSS.escape(savedGroupId)}"]`,
          ) || $('groupNew')
        ).focus();
      toast(
        result.coreRestarted
          ? 'Сохранено, ядро перезапущено'
          : getState().core?.running
            ? 'Сохранено без перезапуска ядра'
            : 'Сохранено; ядро остановлено',
      );
      return true;
    } catch (e) {
      const el = $('groupError');
      if (el) el.textContent = e.message;
      toast(e.message, true);
      return false;
    } finally {
      restoreLabel();
      if (saveButton?.isConnected) saveButton.disabled = false;
      editor.inert = false;
      groupSaving = false;
    }
  }
  function setupGroupsUI() {
    $('groupModal').onclick = (e) => {
      if (e.target === $('groupModal')) closeGroupModal();
    };
    $('groupModal').addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        if (getOpenSelect()) {
          getOpenSelect().close(true);
          return;
        }
        closeGroupModal();
        return;
      }
      if (e.key === 'Tab') {
        const nodes = [
          ...$('groupModal').querySelectorAll(
            'button:not([disabled]),input:not([disabled]):not([type=hidden]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])',
          ),
        ].filter((x) => x.getClientRects().length && !x.closest('[inert]'));
        if (!nodes.length) return;
        const first = nodes[0],
          last = nodes[nodes.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    });
    $('groupNew').onclick = async () => {
      if (groupSaving) return;
      groupDraft = {
        id: 'g' + crypto.getRandomValues(new Uint32Array(4)).join(''),
        name: '',
        profiles: [],
        blacklistTimeout: '',
        isNew: true,
      };
      groupDirty = true;
      renderGroups();
      openGroupModal();
    };
    $('groupList').onclick = async (e) => {
      if (groupSaving) return;
      const edit = e.target.closest('[data-group-edit]'),
        del = e.target.closest('[data-group-delete]');
      if (edit) {
        groupDraft = structuredClone(groupById(edit.dataset.groupEdit));
        groupDirty = false;
        renderGroups();
        openGroupModal();
      } else if (del) {
        const id = del.dataset.groupDelete,
          g = groupById(id);
        if (!g) return;
        if (inboundsFromSettings().some((i) => i.target === 'group:' + id)) {
          toast('Группа используется входом. Сначала измените привязку.', true);
          return;
        }
        if (
          !(await confirmPanel(`Удалить группу «${g.name}»?`, {
            title: 'Удаление группы',
            accept: 'Удалить',
            danger: true,
          }))
        )
          return;
        await persistGroups(
          (getState().settings.groups || []).filter((x) => x.id !== id),
        );
      }
    };
    $('groupEditor').oninput = (e) => {
      if (
        groupDraft &&
        [
          'groupName',
          'groupTimeout',
          'groupURL',
          'groupInterval',
          'groupTolerance',
          'groupIdleTimeout',
          'groupInterrupt',
        ].includes(e.target.id)
      ) {
        syncGroupDraft();
        groupDirty = true;
      }
    };
    $('groupEditor').onchange = (e) => {
      if (groupDraft && e.target.id === 'groupInterrupt') {
        syncGroupDraft();
        groupDirty = true;
        return;
      }
      if (groupDraft && e.target.id === 'groupProfile') {
        const id = e.target.value;
        if (
          id &&
          !groupDraft.profiles.includes(id) &&
          getState().profiles.some((p) => p.id === id && p.enabled)
        ) {
          syncGroupDraft();
          groupDraft.profiles.push(id);
          groupDirty = true;
          renderGroupMembers();
          $('groupError').textContent = '';
        }
        return;
      }
      if (groupDraft && e.target.id === 'groupType') {
        syncGroupDraft();
        groupDraft.type = e.target.value;
        if (groupDraft.type === 'urltest') {
          groupDraft.blacklistTimeout = '';
          if (!groupDraft.url)
            groupDraft.url =
              getState().settings.testUrl ||
              'https://cp.cloudflare.com/generate_204';
        } else {
          groupDraft.url = '';
          groupDraft.interval = '';
          groupDraft.tolerance = 0;
          groupDraft.idleTimeout = '';
          groupDraft.interruptExistConnections = false;
        }
        groupDirty = true;
        renderGroups();
      }
    };
    $('groupEditor').onclick = async (e) => {
      if (!groupDraft || groupSaving) return;
      const move = e.target.closest('[data-group-move]'),
        remove = e.target.closest('[data-group-remove]');
      if (move) {
        syncGroupDraft();
        const i = Number(move.dataset.groupMove),
          j = i + Number(move.dataset.dir);
        if (j >= 0 && j < groupDraft.profiles.length) {
          [groupDraft.profiles[i], groupDraft.profiles[j]] = [
            groupDraft.profiles[j],
            groupDraft.profiles[i],
          ];
          groupDirty = true;
          renderGroupMembers();
          const button = $('groupMembers').querySelector(
            `[data-group-move="${j}"][data-dir="${move.dataset.dir}"]`,
          );
          if (button && !button.disabled) button.focus();
          else
            $('groupMembers')
              .querySelector(`[data-group-move="${j}"]:not(:disabled)`)
              ?.focus();
        }
      } else if (remove) {
        syncGroupDraft();
        groupDraft.profiles.splice(Number(remove.dataset.groupRemove), 1);
        groupDirty = true;
        renderGroupMembers();
        $('groupProfile')
          ?.closest('.panel-select')
          ?.querySelector('.panel-select-button')
          ?.focus();
      } else if (
        e.target.id === 'groupCancel' ||
        e.target.id === 'groupClose'
      ) {
        await closeGroupModal();
      } else if (e.target.id === 'groupSave') {
        syncGroupDraft();
        const g = structuredClone(groupDraft);
        delete g.isNew;
        g.name = g.name.trim();
        if (
          g.type === 'urltest' &&
          g.tolerance !== undefined &&
          (!Number.isInteger(g.tolerance) ||
            g.tolerance < 0 ||
            g.tolerance > 65535 ||
            ($('groupTolerance')?.value !== '' && g.tolerance === 0))
        ) {
          $('groupError').textContent =
            'Допуск задержки: целое число от 1 до 65535 мс либо пустое поле.';
          return;
        }
        if (!g.name || !g.profiles.length) {
          $('groupError').textContent =
            'Укажите название и добавьте хотя бы один профиль.';
          return;
        }
        const groups = (getState().settings.groups || []).filter(
          (x) => x.id !== g.id,
        );
        groups.push(g);
        await persistGroups(groups);
      }
    };
  }

  return Object.freeze({
    render: renderGroups,
    init: setupGroupsUI,
    loadStatus: loadGroupStatus,
    paintStatus: paintGroupStatus,
    invalidateEpoch: () => {
      groupStatusEpoch++;
    },
    isDirty: () => groupDirty,
  });
}
const groupUI = createGroupsUI({
  $,
  api,
  apiLive,
  applyPanelOrder,
  busyLabel,
  confirmApply,
  confirmPanel,
  esc,
  getInboundDirty: () => inboundUI.isDraftDirty(),
  getLiveGeneration: () => liveRuntime.generation(),
  getOpenSelect: () => panelSelectUI.getOpenSelect(),
  getProfileDirty: () => profileEditorUI.isDirty(),
  getSettingsDirty: () => settingsUI.isDirty(),
  getState: () => state,
  hasPendingConfirmation: () => confirmUI.isPending(),
  inboundBadge: inboundUI.badge,
  inboundsFromSettings: inboundUI.fromSettings,
  invalidateLive,
  liveCache,
  liveReady,
  liveRecent,
  loadInboundStatus: inboundUI.loadStatus,
  panelOrderedItems,
  refresh,
  setText,
  toast,
  warmLive,
});
// Presentation order is separate from routing configuration and core order.
// Routes span every saved inbound (the backend validates the full list),
// while only enabled rows are rendered on the status page.
function createPanelDisplayUI({
  $,
  document,
  api,
  getState,
  getInbound,
  getProfileFilter,
  moveNodePreservingFocus,
  switchTab,
  toast,
}) {
  const panelSorting = {
    profiles: null,
    inbounds: null,
    groups: null,
    subscriptions: null,
    routes: null,
  };
  const panelSaveChains = {},
    panelChromeCache = new WeakMap();
  function panelItems(kind) {
    return kind === 'profiles'
      ? getState().profiles
      : kind === 'inbounds' || kind === 'routes'
        ? getInbound().fromSettings()
        : kind === 'groups'
          ? getState().settings.groups || []
          : getState().settings.subscriptions || [];
  }
  function panelKey(kind) {
    return {
      profiles: 'profileOrder',
      inbounds: 'inboundOrder',
      groups: 'groupOrder',
      subscriptions: 'subscriptionOrder',
      routes: 'routeOrder',
    }[kind];
  }
  function panelOrderedIds(items, saved) {
    const ids = items.map((x) => x.id),
      set = new Set(ids),
      out = [];
    for (const id of saved || [])
      if (set.has(id) && !out.includes(id)) out.push(id);
    for (const id of ids) if (!out.includes(id)) out.push(id);
    return out;
  }
  function panelOrderedItems(kind, items) {
    const order =
        panelSorting[kind]?.order ||
        panelOrderedIds(
          panelItems(kind),
          getState().settings?.panelDisplay?.[panelKey(kind)],
        ),
      rank = new Map(order.map((id, i) => [id, i]));
    return [...items].sort(
      (a, b) => (rank.get(a.id) ?? Infinity) - (rank.get(b.id) ?? Infinity),
    );
  }
  function panelList(kind) {
    return $(
      {
        profiles: 'profiles',
        inbounds: 'inboundList',
        groups: 'groupList',
        subscriptions: 'subscriptionList',
        routes: 'bindingRoutes',
      }[kind],
    );
  }
  function panelId(kind, node) {
    return node.dataset[
      {
        profiles: 'profileKey',
        inbounds: 'inboundId',
        groups: 'groupId',
        subscriptions: 'subscriptionId',
        routes: 'routeId',
      }[kind]
    ];
  }
  function applyPanelOrder(kind) {
    const list = panelList(kind),
      pref = getState().settings?.panelDisplay || {},
      sort = panelSorting[kind],
      order =
        sort?.order || panelOrderedIds(panelItems(kind), pref[panelKey(kind)]);
    const kids = [...list.children],
      cards = kids.filter((n) => panelId(kind, n)),
      map = new Map(cards.map((n) => [panelId(kind, n), n])),
      desired = [];
    for (const id of order) {
      const c = map.get(id);
      if (c) desired.push(c);
    }
    if (desired.length < cards.length) {
      const have = new Set(desired);
      for (const c of cards) if (!have.has(c)) desired.push(c);
    }
    const sameSeq =
      desired.length === cards.length &&
      desired.every((c, i) => cards[i] === c);
    if (!sameSeq && desired.length) {
      const active = document.activeElement,
        hadFocus = !!active && desired.some((c) => c.contains(active));
      let selection = null;
      if (hadFocus) {
        try {
          if (typeof active.selectionStart === 'number')
            selection = [
              active.selectionStart,
              active.selectionEnd,
              active.selectionDirection,
            ];
        } catch (_) {}
      }
      const dset = new Set(desired),
        anchor = kids.find((n) => !dset.has(n)) || null,
        frag = document.createDocumentFragment();
      for (const c of desired) frag.appendChild(c);
      if (anchor) list.insertBefore(frag, anchor);
      else list.appendChild(frag);
      if (
        hadFocus &&
        active.isConnected &&
        (document.activeElement === document.body || !document.activeElement)
      ) {
        try {
          active.focus({ preventScroll: true });
        } catch (_) {
          active.focus();
        }
        if (selection && document.activeElement === active) {
          try {
            active.setSelectionRange(...selection);
          } catch (_) {}
        }
      }
    }
    for (const card of cards) {
      const id = panelId(kind, card);
      card.draggable = !!sort;
      const ti = sort ? 0 : -1;
      if (card.tabIndex !== ti) card.tabIndex = ti;
      card.classList.toggle('sort-chosen', !!sort && sort.selected === id);
      card.classList.toggle('sort-dragging', !!sort && sort.drag === id);
      let cached = panelChromeCache.get(card);
      if (
        !cached ||
        (cached.focus.length && !card.contains(cached.focus[0])) ||
        (cached.nameEl && !card.contains(cached.nameEl))
      ) {
        const nameEl = card.querySelector('h3,h4,strong');
        cached = {
          focus: [
            ...card.querySelectorAll('button,input,select,textarea,a[href]'),
          ],
          nameEl,
          name: nameEl?.textContent?.trim() || '',
        };
        panelChromeCache.set(card, cached);
      }
      for (const el of cached.focus) {
        if (sort) {
          if (el.dataset.sortTabIndex === undefined)
            el.dataset.sortTabIndex = el.tabIndex;
          if (el.tabIndex !== -1) el.tabIndex = -1;
        } else if (el.dataset.sortTabIndex !== undefined) {
          const v = +el.dataset.sortTabIndex;
          if (el.tabIndex !== v) el.tabIndex = v;
          delete el.dataset.sortTabIndex;
        } else if (el.hasAttribute('tabindex')) el.removeAttribute('tabindex');
      }
      if (sort) {
        if (card.getAttribute('role') !== 'button')
          card.setAttribute('role', 'button');
        const label = `Сортировка: ${cached.name || id}. Enter или пробел — выбрать карточку, затем на второй карточке — поменять местами.`;
        if (card.getAttribute('aria-label') !== label)
          card.setAttribute('aria-label', label);
      } else {
        if (card.hasAttribute('role')) card.removeAttribute('role');
        if (card.hasAttribute('aria-label')) card.removeAttribute('aria-label');
      }
    }
  }
  function applyConnectionDisplay() {
    const hide = !!getState().settings?.panelDisplay?.hideConnections;
    $('displayConnections').checked = !hide;
    document
      .querySelector('[data-tab="connections"]')
      .classList.toggle('hidden', hide);
    $('recentConnectionsCard').classList.toggle('hidden', hide);
    if (hide && $('tab-connections').classList.contains('active'))
      switchTab('status');
  }
  async function savePanelField(field, value) {
    await api('/api/panel-display', {
      method: 'POST',
      body: JSON.stringify({ [field]: value }),
    });
    getState().settings.panelDisplay = {
      ...(getState().settings.panelDisplay || {}),
      [field]: value,
    };
  }
  function initPanelDisplay() {
    $('displayConnections').onchange = async function () {
      const box = this,
        old = !!getState().settings?.panelDisplay?.hideConnections;
      box.disabled = true;
      try {
        await savePanelField('hideConnections', !box.checked);
        applyConnectionDisplay();
      } catch (e) {
        box.checked = !old;
        toast(e.message, true);
      } finally {
        box.disabled = false;
      }
    };
    for (const kind of [
      'profiles',
      'inbounds',
      'groups',
      'subscriptions',
      'routes',
    ]) {
      const suffix = {
          profiles: 'Profiles',
          inbounds: 'Inbounds',
          groups: 'Groups',
          subscriptions: 'Subscriptions',
          routes: 'Routes',
        }[kind],
        button = $('sort' + suffix),
        help = $('sort' + suffix + 'Help'),
        list = panelList(kind),
        section = list.closest('section');
      button.onclick = async () => {
        let sort = panelSorting[kind];
        if (!sort) {
          if (kind === 'profiles' && getProfileFilter() !== 'all') {
            toast('Для изменения порядка выберите фильтр «Все»', true);
            return;
          }
          if (kind === 'inbounds' && getInbound().isDraftDirty()) {
            toast('Сначала сохраните или отмените изменения входов', true);
            return;
          }
          sort = panelSorting[kind] = {
            order: panelOrderedIds(
              panelItems(kind),
              getState().settings?.panelDisplay?.[panelKey(kind)],
            ),
            selected: null,
            drag: null,
            revision: 0,
          };
          button.textContent = 'Готово';
          help.classList.remove('hidden');
          section.classList.add('sorting-cards');
          applyPanelOrder(kind);
          return;
        }
        const order = [...sort.order],
          field = panelKey(kind),
          prev = getState().settings?.panelDisplay?.[field];
        getState().settings.panelDisplay = {
          ...(getState().settings.panelDisplay || {}),
          [field]: order,
        };
        panelSorting[kind] = null;
        button.textContent = 'Изменить порядок';
        help.classList.add('hidden');
        section.classList.remove('sorting-cards');
        applyPanelOrder(kind);
        const chain = (panelSaveChains[kind] || Promise.resolve()).then(() =>
          savePanelField(field, order),
        );
        panelSaveChains[kind] = chain.catch(() => {});
        chain
          .then(() => {
            const cur = panelSorting[kind];
            if (
              cur &&
              cur !== sort &&
              JSON.stringify(cur.order) !== JSON.stringify(order)
            )
              toast('Порядок сохранён. Новые изменения ещё не сохранены.');
            else if (!cur) toast('Порядок сохранён');
          })
          .catch((e) => {
            const pd = getState().settings?.panelDisplay || {};
            if (JSON.stringify(pd[field]) === JSON.stringify(order)) {
              const next = { ...pd };
              if (prev === undefined) delete next[field];
              else next[field] = prev;
              getState().settings.panelDisplay = next;
            }
            toast(e.message, true);
            if (!panelSorting[kind]) {
              panelSorting[kind] = sort;
              button.textContent = 'Готово';
              help.classList.remove('hidden');
              section.classList.add('sorting-cards');
            }
            applyPanelOrder(kind);
          });
      };
      function cardAt(target) {
        const card = target.closest(
          {
            profiles: '.profile',
            inbounds: '.inbound-card',
            groups: '.group-card',
            subscriptions: '.subscription-card',
            routes: '.route-row',
          }[kind],
        );
        return card && card.parentElement === list ? card : null;
      }
      function choose(e) {
        const sort = panelSorting[kind],
          card = cardAt(e.target);
        if (!sort || !card) return;
        e.preventDefault();
        e.stopImmediatePropagation();
        sort.revision++;
        const id = panelId(kind, card);
        if (!sort.selected) {
          sort.selected = id;
          card.classList.add('sort-chosen');
        } else {
          const a = sort.order.indexOf(sort.selected),
            b = sort.order.indexOf(id);
          if (a >= 0 && b >= 0)
            [sort.order[a], sort.order[b]] = [sort.order[b], sort.order[a]];
          sort.selected = null;
          list
            .querySelectorAll('.sort-chosen')
            .forEach((c) => c.classList.remove('sort-chosen'));
          applyPanelOrder(kind);
        }
      }
      list.addEventListener('click', choose, true);
      list.addEventListener(
        'keydown',
        (e) => {
          if (e.key === 'Enter' || e.key === ' ') choose(e);
        },
        true,
      );
      list.addEventListener('dragstart', (e) => {
        const sort = panelSorting[kind],
          card = cardAt(e.target);
        if (!sort || !card) return;
        sort.revision++;
        sort.drag = panelId(kind, card);
        card.classList.add('sort-dragging');
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/plain', 'sbx-card');
      });
      list.addEventListener('dragover', (e) => {
        const sort = panelSorting[kind],
          card = cardAt(e.target);
        if (sort?.drag && card) e.preventDefault();
      });
      list.addEventListener('drop', (e) => {
        const sort = panelSorting[kind],
          card = cardAt(e.target);
        if (!sort?.drag || !card) return;
        e.preventDefault();
        const id = panelId(kind, card),
          from = sort.order.indexOf(sort.drag),
          targetBefore = sort.order.indexOf(id);
        if (from < 0 || targetBefore < 0 || id === sort.drag) return;
        sort.order.splice(from, 1);
        const target = sort.order.indexOf(id);
        sort.order.splice(target + (from < targetBefore ? 1 : 0), 0, sort.drag);
        applyPanelOrder(kind);
      });
      list.addEventListener('dragend', () => {
        const sort = panelSorting[kind];
        if (sort) sort.drag = null;
        list
          .querySelectorAll('.sort-dragging')
          .forEach((c) => c.classList.remove('sort-dragging'));
      });
    }
  }

  return Object.freeze({
    panelOrderedIds,
    panelOrderedItems,
    applyPanelOrder,
    applyConnectionDisplay,
    savePanelField,
    initPanelDisplay,
  });
}
const panelDisplayUI = createPanelDisplayUI({
  $,
  document,
  api,
  getState: () => state,
  getInbound: () => inboundUI,
  getProfileFilter: () => profileFilter,
  moveNodePreservingFocus,
  switchTab,
  toast,
});
function panelOrderedItems(...args) {
  return panelDisplayUI.panelOrderedItems(...args);
}
function applyPanelOrder(...args) {
  return panelDisplayUI.applyPanelOrder(...args);
}
function applyConnectionDisplay(...args) {
  return panelDisplayUI.applyConnectionDisplay(...args);
}
function savePanelField(...args) {
  return panelDisplayUI.savePanelField(...args);
}
function initPanelDisplay(...args) {
  return panelDisplayUI.initPanelDisplay(...args);
}
// The country-database panel owns its timer and receives panel services.
function createGeoUI({
  $,
  api,
  apiLive,
  fmtTime,
  savePanelField,
  setText,
  toast,
}) {
  let geoStatusTimer = null;
  async function refreshGeoStatus() {
    clearTimeout(geoStatusTimer);
    try {
      const g = await apiLive('/api/geo-country');
      const box = $('geoAuto');
      if (!box.disabled) box.checked = !!g.autoUpdate;
      const status = g.updating
        ? 'Загружаем базу…'
        : g.available
          ? 'База установлена · ' +
            (g.size / 1000000).toFixed(1).replace('.', ',') +
            ' МБ · обновлена ' +
            fmtTime(g.lastSuccess)
          : 'База не установлена';
      setText(
        $('geoStatusText'),
        status + (g.error ? ' · Ошибка: ' + g.error : ''),
      );
      $('geoUpdate').disabled = !!g.updating;
    } catch (e) {
      setText($('geoStatusText'), 'Не удалось получить состояние базы');
    }
    if (
      !document.hidden &&
      $('settingsDialog').open &&
      document.querySelector('.geo-settings').open
    )
      geoStatusTimer = setTimeout(refreshGeoStatus, 3000);
  }
  function initGeoControls() {
    document.addEventListener('visibilitychange', () => {
      if (
        !document.hidden &&
        $('settingsDialog').open &&
        document.querySelector('.geo-settings')?.open
      )
        refreshGeoStatus();
    });
    $('geoUpdate').onclick = async () => {
      const b = $('geoUpdate');
      b.disabled = true;
      try {
        await api('/api/geo-country/update', { method: 'POST', body: '{}' });
        await refreshGeoStatus();
      } catch (e) {
        toast(e.message, true);
        b.disabled = false;
      }
    };
    $('geoAuto').onchange = async function () {
      const box = this,
        enabled = box.checked;
      box.disabled = true;
      try {
        await savePanelField('geoAutoDisabled', !enabled);
      } catch (e) {
        box.checked = !enabled;
        toast(e.message, true);
      } finally {
        box.disabled = false;
      }
    };
  }

  return Object.freeze({ init: initGeoControls, refresh: refreshGeoStatus });
}
const geoUI = createGeoUI({
  $,
  api,
  apiLive,
  fmtTime,
  savePanelField,
  setText,
  toast,
});
// The client section owns its state; panel services are passed explicitly.
function createClientsUI({
  $,
  api,
  apiLive,
  confirmPanel,
  esc,
  fmtTime,
  liveReady,
  monitorBytes,
  setText,
  syncClientCards,
  syncFragmentHTML,
  toast,
  getPlatform,
  getLiveGeneration,
}) {
  let clientsData = null,
    clientsFilter = 'all',
    clientsSorting = null,
    clientsSaveChain = null,
    clientsSavePending = 0,
    clientsSaveSeq = 0,
    clientDetailID = '',
    clientEditingID = '',
    clientsLoading = false,
    clientPointer = null,
    clientFocus = null,
    clientsEpoch = 0,
    clientSession = 0,
    nameDialogEpoch = 0,
    networksDialogEpoch = 0,
    nameRevision = 0,
    networksRevision = 0,
    nameSaving = false,
    networksSaving = false;
  const clientIcon = `<svg viewBox="0 0 24 24"><circle cx="9" cy="8" r="3"/><path d="M3 19v-1a6 6 0 0 1 12 0v1M16 5a3 3 0 0 1 0 6M18 14a5 5 0 0 1 3 5"/></svg>`;
  const socksIcon = `<svg viewBox="0 0 24 24"><rect x="4" y="4" width="16" height="16" rx="3"/><path d="M8 9h8M8 13h8M8 17h4"/></svg>`;
  const editIcon = `<svg viewBox="0 0 24 24"><path d="M4 20h4L19 9l-4-4L4 16v4zM13.5 6.5l4 4"/></svg>`;
  const deleteClientIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 7h16M9 7V4h6v3M7 7l1 13h8l1-13M10 11v5M14 11v5"/></svg>`;
  const dragIcon = `<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="9" cy="5" r="1.4"/><circle cx="15" cy="5" r="1.4"/><circle cx="9" cy="12" r="1.4"/><circle cx="15" cy="12" r="1.4"/><circle cx="9" cy="19" r="1.4"/><circle cx="15" cy="19" r="1.4"/></svg>`;
  function clientTime(t) {
    return t ? fmtTime(t * 1000) : '—';
  }
  function clientTitle(c) {
    return (
      c.name ||
      (c.kind === 'socks'
        ? 'SOCKS5 · ' + (c.inboundName || c.address)
        : 'Без имени')
    );
  }
  function clientAddress(c) {
    return (
      (c.kind === 'socks' ? 'Вход SOCKS5 · ' : 'TUN · ') + (c.address || '—')
    );
  }
  function renderClients() {
    if (!clientsData) return;
    const all = clientsData.clients || [],
      active = clientsData.available,
      q = $('clientSearch').value.trim().toLocaleLowerCase();
    let items = all.filter(
      (c) =>
        (clientsFilter === 'all' || c.kind === clientsFilter) &&
        [c.name, c.address, c.inboundName]
          .join(' ')
          .toLocaleLowerCase()
          .includes(q),
    );
    if (clientsSorting) {
      const rank = new Map(clientsSorting.order.map((id, i) => [id, i]));
      items.sort((a, b) => (rank.get(a.id) ?? 1e9) - (rank.get(b.id) ?? 1e9));
    }
    $('clientTunCount').textContent = all.filter(
      (c) => c.kind === 'tun',
    ).length;
    $('clientSocksCount').textContent = all.filter(
      (c) => c.kind === 'socks',
    ).length;
    $('clientOpenCount').textContent = active
      ? all.reduce((n, c) => n + c.count, 0)
      : '—';
    $('clientCount').textContent = items.length;
    const warnings = [];
    if (!active)
      warnings.push(
        clientsData.reason === 'stopped'
          ? 'Ядро остановлено — текущие соединения недоступны.'
          : 'Текущие соединения временно недоступны.',
      );
    if (clientsData.truncated)
      warnings.push('Список соединений ограничен: счётчики неполные.');
    if (clientsData.limitReached)
      warnings.push('Достигнут предел списка клиентов.');
    if (clientsData.error) warnings.push(clientsData.error);
    setText($('clientStatus'), warnings.join(' '));
    const html = items
      .map(
        (c) =>
          `<article class="client-card${clientsSorting ? ' sorting' : ''}" data-client-id="${esc(c.id)}" ${clientsSorting ? `tabindex="0" role="button" aria-label="Сортировка клиента ${esc(clientTitle(c))}. Enter или пробел — выбрать карточку, затем на второй карточке — поменять местами"` : ''}><div class="client-identity"><span class="client-card-icon ${c.kind === 'socks' ? 'socks' : ''}">${c.kind === 'socks' ? socksIcon : clientIcon}</span><div><div class="client-name">${esc(clientTitle(c))}</div><div class="client-address">${esc(clientAddress(c))}</div></div></div><div class="client-seen-meta"><div class="client-meta-label">Последняя активность</div><div class="client-meta-value ${active && c.count ? 'active' : ''}">${active && c.count ? 'Сейчас' : esc(clientTime(c.lastSeen))}</div></div><div class="client-connections-meta"><div class="client-meta-label">Открыто соединений</div><div class="client-meta-value">${active ? c.count : '—'}</div></div><div class="client-action">${clientsSorting ? `<button type="button" tabindex="-1" class="client-drag" aria-label="Перетащить ${esc(clientTitle(c))}" title="Перетащить">${dragIcon}</button>` : `<button type="button" class="ghost small" data-client-detail="${esc(c.id)}">Подробнее</button><button type="button" class="ghost client-name-button" data-client-edit="${esc(c.id)}" aria-label="Изменить имя ${esc(clientTitle(c))}" title="Изменить имя">${editIcon}</button><button type="button" class="ghost client-name-button client-delete-button" data-client-delete="${esc(c.id)}" aria-label="Удалить ${esc(clientTitle(c))}" title="Удалить">${deleteClientIcon}</button>`}</div></article>`,
      )
      .join('');
    syncClientCards(
      $('clientList'),
      html ||
        '<div class="card"><p class="hint">' +
          (all.length
            ? 'Ничего не найдено.'
            : 'Клиенты появятся после того, как будут замечены в соединениях SBX.') +
          '</p></div>',
    );
  }
  async function loadClients() {
    if (
      clientsLoading ||
      clientsSorting ||
      clientsSavePending ||
      !liveReady() ||
      getPlatform() === 'ubuntu' ||
      !$('tab-clients').classList.contains('active')
    )
      return;
    clientsLoading = true;
    const epoch = clientsEpoch,
      generation = getLiveGeneration();
    try {
      const suffix = clientDetailID
        ? '?id=' + encodeURIComponent(clientDetailID)
        : '';
      const data = await apiLive('/api/clients' + suffix);
      if (
        epoch !== clientsEpoch ||
        generation !== getLiveGeneration() ||
        !liveReady() ||
        getPlatform() === 'ubuntu' ||
        !$('tab-clients').classList.contains('active') ||
        clientsSorting ||
        clientsSavePending
      )
        return;
      clientsData = data;
      renderClients();
      if (clientDetailID) renderClientDetail();
    } catch (e) {
      if (
        epoch === clientsEpoch &&
        generation === getLiveGeneration() &&
        liveReady() &&
        $('tab-clients').classList.contains('active')
      )
        setText($('clientStatus'), 'Не удалось получить данные клиентов.');
    } finally {
      clientsLoading = false;
      if (
        generation !== getLiveGeneration() &&
        liveReady() &&
        $('tab-clients').classList.contains('active')
      )
        loadClients();
    }
  }
  function renderClientDetail() {
    const c = clientsData?.clients?.find((x) => x.id === clientDetailID);
    if (!c) {
      $('clientDetailStatus').textContent = 'Клиент больше не найден.';
      return;
    }
    setText($('clientDetailName'), clientTitle(c));
    setText($('clientDetailAddress'), clientAddress(c));
    setText(
      $('clientDetailSeen'),
      clientsData.available && c.count ? 'Сейчас' : clientTime(c.lastSeen),
    );
    setText($('clientDetailFirst'), clientTime(c.firstSeen));
    setText($('clientDetailCount'), clientsData.available ? c.count : '—');
    const list = clientsData.connections || [];
    setText(
      $('clientDetailStatus'),
      !clientsData.available
        ? 'Текущие соединения недоступны.'
        : clientsData.detailTruncated
          ? 'Показаны первые 200 соединений.'
          : list.length
            ? ''
            : 'Нет открытых соединений.',
    );
    syncFragmentHTML(
      $('clientDetailConnections'),
      list
        .map((x) => {
          let m = x.metadata || {},
            host = m.host || m.destinationIP || 'Адрес неизвестен',
            port = m.destinationPort ? ':' + m.destinationPort : '';
          return `<div class="client-detail-connection"><strong>${esc(host)}${esc(port)}</strong> · ${esc(String(m.network || '—').toUpperCase())} · ↓ ${monitorBytes(x.download)} · ↑ ${monitorBytes(x.upload)}</div>`;
        })
        .join(''),
    );
  }
  async function deleteSavedClient(button) {
    const id = button.dataset.clientDelete,
      c = clientsData?.clients?.find((x) => x.id === id),
      session = clientSession;
    if (!c || button.disabled) return;
    button.disabled = true;
    try {
      const label = clientTitle(c);
      const message =
        'Удалить «' +
        label +
        '» из списка? Будут удалены сохранённые имя и время активности. Соединения не прервутся. Если клиент снова будет замечен, он появится в списке снова; активный клиент может появиться сразу.' +
        (c.kind === 'socks'
          ? ' Это запись всего входа SOCKS5, а не отдельного устройства.'
          : '');
      if (
        !(await confirmPanel(message, {
          title: 'Удалить клиента',
          accept: 'Удалить',
          danger: true,
        }))
      )
        return;
      if (
        session !== clientSession ||
        !clientsData?.clients?.some((x) => x.id === id)
      )
        return;
      await api('/api/clients/delete', {
        method: 'POST',
        body: JSON.stringify({ id, confirm: true }),
      });
      if (session !== clientSession) return;
      clientsEpoch++;
      await loadClients();
      if (session === clientSession)
        toast('Клиент удалён из списка; активный клиент может появиться снова');
    } catch (err) {
      if (session === clientSession) toast(err.message, true);
    } finally {
      if (button.isConnected) button.disabled = false;
    }
  }
  function initClientsUI() {
    $('clientNetworksOpen').onclick = () => {
      if (clientsSorting) {
        toast('Сначала завершите изменение порядка', true);
        return;
      }
      if (!clientsData) {
        toast('Дождитесь данных клиентов', true);
        return;
      }
      networksDialogEpoch++;
      $('clientNetworksInput').value = (clientsData.clientNetworks || []).join(
        '\n',
      );
      $('clientNetworksError').textContent = '';
      $('clientNetworksDialog').showModal();
      $('clientNetworksInput').focus();
    };
    $('clientNetworksCancel').onclick = () => $('clientNetworksDialog').close();
    $('clientNetworksInput').addEventListener(
      'input',
      () => networksRevision++,
    );
    $('clientNetworksInput').addEventListener(
      'change',
      () => networksRevision++,
    );
    $('clientNetworksForm').onsubmit = async (e) => {
      e.preventDefault();
      if (networksSaving) return;
      networksSaving = true;
      const b = $('clientNetworksSave'),
        session = clientSession,
        dialog = networksDialogEpoch,
        revision = networksRevision,
        value = $('clientNetworksInput').value;
      b.disabled = true;
      const current = () =>
        $('clientNetworksDialog').open &&
        session === clientSession &&
        dialog === networksDialogEpoch;
      try {
        const networks = value.split(/[\s,;]+/).filter(Boolean);
        await api('/api/panel-display', {
          method: 'POST',
          body: JSON.stringify({ clientNetworks: networks }),
        });
        if (session !== clientSession) return;
        clientsEpoch++;
        if (current()) {
          if (
            revision === networksRevision &&
            $('clientNetworksInput').value === value
          )
            $('clientNetworksDialog').close();
          else
            $('clientNetworksError').textContent =
              'Отправленные сети сохранены. Новые изменения ещё не сохранены.';
        }
        await loadClients();
        if (!current()) toast('Сети клиентов сохранены');
      } catch (err) {
        if (current()) $('clientNetworksError').textContent = err.message;
        else if (session === clientSession) toast(err.message, true);
      } finally {
        b.disabled = false;
        networksSaving = false;
      }
    };
    document.querySelectorAll('[data-client-filter]').forEach(
      (b) =>
        (b.onclick = () => {
          clientsFilter = b.dataset.clientFilter;
          document
            .querySelectorAll('[data-client-filter]')
            .forEach((x) => x.classList.toggle('active', x === b));
          renderClients();
        }),
    );
    $('clientSearch').addEventListener('input', renderClients);
    $('clientBack').onclick = () => {
      clientDetailID = '';
      $('clientDetail').classList.add('hidden');
      $('clientsOverview').classList.remove('hidden');
      loadClients();
    };
    $('clientList').onclick = (e) => {
      if (clientsSorting) {
        const card = e.target.closest('.client-card');
        if (!card || (e.target.closest('.client-drag') && e.target !== card))
          return;
        const id = card.dataset.clientId;
        clientsSorting.revision++;
        if (!clientsSorting.selected) {
          clientsSorting.selected = id;
          card.classList.add('sort-chosen');
        } else {
          const prevId = clientsSorting.selected,
            a = clientsSorting.order.indexOf(prevId),
            b = clientsSorting.order.indexOf(id);
          clientsSorting.selected = '';
          if (a >= 0 && b >= 0) {
            [clientsSorting.order[a], clientsSorting.order[b]] = [
              clientsSorting.order[b],
              clientsSorting.order[a],
            ];
            const other = [...$('clientList').children].find(
              (x) => x.dataset.clientId === prevId,
            );
            if (other) {
              other.classList.remove('sort-chosen');
              if (other !== card) {
                const parent = card.parentElement,
                  n1 = other.nextSibling,
                  n2 = card.nextSibling;
                if (n1 === card) parent.insertBefore(card, other);
                else if (n2 === other) parent.insertBefore(other, card);
                else {
                  parent.insertBefore(card, n1);
                  parent.insertBefore(other, n2);
                }
                try {
                  other.focus({ preventScroll: true });
                } catch (_) {}
              }
            }
          }
        }
        return;
      }
      const del = e.target.closest('[data-client-delete]'),
        d = e.target.closest('[data-client-detail]'),
        ed = e.target.closest('[data-client-edit]');
      if (del) {
        deleteSavedClient(del);
        return;
      }
      if (d) {
        clientDetailID = d.dataset.clientDetail;
        $('clientsOverview').classList.add('hidden');
        $('clientDetail').classList.remove('hidden');
        loadClients();
      } else if (ed) {
        const c = clientsData.clients.find(
          (x) => x.id === ed.dataset.clientEdit,
        );
        if (!c) return;
        clientFocus = ed;
        clientEditingID = c.id;
        nameDialogEpoch++;
        $('clientNameAddress').textContent = clientAddress(c);
        $('clientNameInput').value = c.name || '';
        $('clientNameError').textContent = '';
        $('clientNameDialog').showModal();
        $('clientNameInput').focus();
      }
    };
    $('clientNameCancel').onclick = () => $('clientNameDialog').close();
    $('clientNameDialog').addEventListener('close', () => {
      if (clientFocus?.isConnected) clientFocus.focus();
    });
    $('clientNameInput').addEventListener('input', () => nameRevision++);
    $('clientNameInput').addEventListener('change', () => nameRevision++);
    $('clientNameForm').onsubmit = async (e) => {
      e.preventDefault();
      if (nameSaving) return;
      nameSaving = true;
      const button = $('clientNameSave'),
        session = clientSession,
        dialog = nameDialogEpoch,
        revision = nameRevision,
        id = clientEditingID,
        name = $('clientNameInput').value;
      button.disabled = true;
      const current = () =>
        $('clientNameDialog').open &&
        session === clientSession &&
        dialog === nameDialogEpoch &&
        clientEditingID === id;
      try {
        await api('/api/clients', {
          method: 'POST',
          body: JSON.stringify({ id, name }),
        });
        if (session !== clientSession) return;
        if (current()) {
          if (revision === nameRevision && $('clientNameInput').value === name)
            $('clientNameDialog').close();
          else
            $('clientNameError').textContent =
              'Отправленное имя сохранено. Новые изменения ещё не сохранены.';
        }
        await loadClients();
        if (!current()) toast('Имя сохранено');
      } catch (err) {
        if (current()) $('clientNameError').textContent = err.message;
        else if (session === clientSession) toast(err.message, true);
      } finally {
        button.disabled = false;
        nameSaving = false;
      }
    };
    $('sortClients').onclick = async () => {
      if (!clientsSorting) {
        if (!clientsData) {
          toast('Дождитесь данных клиентов', true);
          return;
        }
        if (clientsFilter !== 'all' || $('clientSearch').value.trim()) {
          toast('Для изменения порядка выберите «Все» и очистите поиск', true);
          return;
        }
        clientsSorting = {
          order: (clientsData?.clients || []).map((x) => x.id),
          selected: '',
          revision: 0,
        };
        $('sortClients').textContent = 'Готово';
        $('sortClientsHelp').classList.remove('hidden');
        $('clientSearch').disabled = true;
        document
          .querySelectorAll('[data-client-filter]')
          .forEach((x) => (x.disabled = true));
        renderClients();
        return;
      }
      const b = $('sortClients'),
        sort = clientsSorting,
        session = clientSession,
        order = [...sort.order];
      clientsSorting = null;
      b.textContent = 'Изменить порядок';
      $('sortClientsHelp').classList.add('hidden');
      $('clientSearch').disabled = false;
      document
        .querySelectorAll('[data-client-filter]')
        .forEach((x) => (x.disabled = false));
      if (clientsData?.clients) {
        const rank = new Map(order.map((id, i) => [id, i]));
        clientsData.clients.sort(
          (x, y) => (rank.get(x.id) ?? 1e9) - (rank.get(y.id) ?? 1e9),
        );
      }
      renderClients();
      const saveToken = ++clientsSaveSeq;
      clientsSavePending = saveToken;
      const chain = (clientsSaveChain || Promise.resolve()).then(() =>
        api('/api/clients', {
          method: 'POST',
          body: JSON.stringify({ order }),
        }),
      );
      clientsSaveChain = chain.catch(() => {});
      chain
        .then(() => {
          if (clientsSavePending === saveToken) clientsSavePending = 0;
          if (session !== clientSession) return;
          const cur = clientsSorting;
          if (
            cur &&
            cur !== sort &&
            JSON.stringify(cur.order) !== JSON.stringify(order)
          )
            toast('Порядок сохранён. Новые изменения ещё не сохранены.');
          else if (!cur) {
            toast('Порядок сохранён');
            loadClients();
          }
        })
        .catch((e) => {
          if (clientsSavePending === saveToken) clientsSavePending = 0;
          if (session !== clientSession) return;
          toast(e.message, true);
          if (!clientsSorting) {
            clientsSorting = sort;
            b.textContent = 'Готово';
            $('sortClientsHelp').classList.remove('hidden');
            $('clientSearch').disabled = true;
            document
              .querySelectorAll('[data-client-filter]')
              .forEach((x) => (x.disabled = true));
          }
          renderClients();
        });
    };
    const list = $('clientList');
    list.addEventListener('pointerdown', (e) => {
      const h = e.target.closest('.client-drag');
      if (!clientsSorting || !h || e.button !== 0) return;
      const card = h.closest('.client-card');
      clientsSorting.revision++;
      clientPointer = {
        pointer: e.pointerId,
        key: card.dataset.clientId,
        card,
        target: null,
      };
      h.setPointerCapture(e.pointerId);
      card.classList.add('dragging');
      e.preventDefault();
    });
    list.addEventListener('pointermove', (e) => {
      if (!clientPointer || e.pointerId !== clientPointer.pointer) return;
      e.preventDefault();
      clientPointer.lastEvent = { x: e.clientX, y: e.clientY };
      if (clientPointer.raf) return;
      clientPointer.raf = requestAnimationFrame(() => {
        const p = clientPointer;
        if (!p) return;
        p.raf = 0;
        const ev = p.lastEvent;
        if (!ev) return;
        if (ev.y < 60) window.scrollBy(0, -14);
        else if (ev.y > innerHeight - 60) window.scrollBy(0, 14);
        const el = document.elementFromPoint(ev.x, ev.y),
          target = el && el.closest('.client-card'),
          nt = target && target !== p.card ? target : null;
        if (nt !== p.target) {
          if (p.target) p.target.classList.remove('drag-over');
          p.target = nt;
          if (nt) nt.classList.add('drag-over');
        }
      });
    });
    list.addEventListener('pointerup', (e) => {
      if (!clientPointer || e.pointerId !== clientPointer.pointer) return;
      let d = clientPointer;
      clientPointer = null;
      d.card.classList.remove('dragging');
      if (d.target) d.target.classList.remove('drag-over');
      if (d.target && clientsSorting) {
        const from = clientsSorting.order.indexOf(d.key),
          to = clientsSorting.order.indexOf(d.target.dataset.clientId);
        if (from >= 0 && to >= 0 && from !== to) {
          const [item] = clientsSorting.order.splice(from, 1);
          clientsSorting.order.splice(to, 0, item);
          d.card.parentElement.insertBefore(
            d.card,
            from < to ? d.target.nextSibling : d.target,
          );
          try {
            d.card
              .querySelector('.client-drag')
              ?.focus({ preventScroll: true });
          } catch (_) {}
        }
      }
    });
    list.addEventListener('pointercancel', () => {
      if (clientPointer?.card) {
        clientPointer.card.classList.remove('dragging');
        if (clientPointer.target)
          clientPointer.target.classList.remove('drag-over');
      }
      clientPointer = null;
    });
    list.addEventListener('keydown', (e) => {
      if (
        clientsSorting &&
        (e.key === 'Enter' || e.key === ' ') &&
        !e.target.closest('.client-drag')
      ) {
        e.preventDefault();
        e.target.click();
      }
    });
  }
  setInterval(() => {
    if (liveReady() && $('tab-clients')?.classList.contains('active'))
      loadClients();
  }, 5000);

  function resetSession() {
    clientsEpoch++;
    clientSession++;
    nameDialogEpoch++;
    networksDialogEpoch++;
    clientsData = null;
    clientsSorting = null;
    clientDetailID = '';
    clientEditingID = '';
    clientPointer = null;
    clientFocus = null;
    clientsFilter = 'all';
    for (const id of ['clientNetworksDialog', 'clientNameDialog'])
      if ($(id).open) $(id).close();
    for (const id of ['clientSearch', 'clientNameInput', 'clientNetworksInput'])
      $(id).value = '';
    for (const id of [
      'clientList',
      'clientStatus',
      'clientDetailName',
      'clientDetailAddress',
      'clientDetailStatus',
      'clientDetailSeen',
      'clientDetailFirst',
      'clientDetailCount',
      'clientDetailConnections',
      'clientNameAddress',
      'clientNetworksError',
      'clientNameError',
    ])
      $(id).textContent = '';
    $('clientList')._lastStableHTML = null;
    $('clientDetailConnections')._lastStableHTML = null;
    for (const id of ['clientTunCount', 'clientSocksCount', 'clientCount'])
      $(id).textContent = '0';
    $('clientOpenCount').textContent = '—';
    $('clientDetail').classList.add('hidden');
    $('clientsOverview').classList.remove('hidden');
    $('sortClients').textContent = 'Изменить порядок';
    $('sortClientsHelp').classList.add('hidden');
    $('clientSearch').disabled = false;
    document.querySelectorAll('[data-client-filter]').forEach((b) => {
      b.disabled = false;
      b.classList.toggle('active', b.dataset.clientFilter === 'all');
    });
  }
  return Object.freeze({
    load: loadClients,
    init: initClientsUI,
    resetSession,
  });
}
// No snapshot of panel state: platform is read at the moment it is needed.
const clientUI = createClientsUI({
  $,
  api,
  apiLive,
  confirmPanel,
  esc,
  fmtTime,
  liveReady,
  monitorBytes,
  setText,
  syncClientCards,
  syncFragmentHTML,
  toast,
  getPlatform: () => state.platform,
  getLiveGeneration: () => liveRuntime.generation(),
});
// Subscription management owns its busy flags, preview tokens and focus state.
function createSubscriptionsUI({
  $,
  api,
  applyPanelOrder,
  busyLabel,
  confirmPanel,
  esc,
  fmtTime,
  panelOrderedItems,
  refresh,
  setHTML,
  toast,
  getState,
  getSession,
}) {
  // Manual subscription management. A preview token binds the confirmed plan to the current snapshot.
  let subscriptionToken = '',
    subscriptionCleanupToken = '',
    subscriptionEditing = '',
    subscriptionPreviousFocus = null,
    subscriptionAppInert = false,
    subscriptionBusy = false,
    subscriptionRevision = 0,
    subscriptionTokenSession = null,
    subscriptionCleanupTokenSession = null,
    subscriptionFormInitial = '';
  function renderSubscriptions() {
    const list = $('subscriptionList');
    if (!list) return;
    const subs = panelOrderedItems(
      'subscriptions',
      getState().settings.subscriptions || [],
    );
    $('subscriptionCount').textContent = subs.length;
    if (!subs.length) {
      setHTML(
        list,
        '<div class="card hint">Подписок пока нет. Добавьте HTTPS-ссылку от провайдера.</div>',
      );
      return;
    }
    list._lastStableHTML = null;
    const markup = subs
      .map((s) => {
        const profiles = getState().profiles.filter(
            (p) => p.subscriptionId === s.id,
          ),
          missing = profiles.filter((p) => p.subscriptionMissing).length;
        return `<article class="card subscription-card" data-subscription-id="${esc(s.id)}"><div class="subscription-head"><div class="subscription-icon"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 6v5h-5M4 18v-5h5"/><path d="M5.5 9a7 7 0 0 1 11.8-2L20 11M4 13l2.7 4a7 7 0 0 0 11.8-2"/></svg></div><div class="subscription-title"><h2>${esc(s.name)}</h2><p>HTTPS-подписка · обновление вручную</p></div></div><div class="subscription-details"><div class="subscription-detail"><span>ПРОФИЛИ</span><strong>${profiles.length}</strong></div><div class="subscription-detail"><span>ОБНОВЛЕНО</span><strong>${esc(fmtTime(s.updatedAt))}</strong></div><div class="subscription-detail"><span>СОСТОЯНИЕ</span><strong>${missing ? 'Не найдено в подписке: ' + missing : 'Профили сохранены'}</strong></div></div><div class="row subscription-actions"><button type="button" data-sub-action="update" data-sub-id="${esc(s.id)}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/></svg>Обновить</button>${missing ? `<button type="button" class="ghost" data-sub-action="cleanup" data-sub-id="${esc(s.id)}">Удалить отсутствующие</button>` : ''}<button type="button" class="ghost" data-sub-action="edit" data-sub-id="${esc(s.id)}">Изменить</button><button type="button" class="danger" data-sub-action="delete" data-sub-id="${esc(s.id)}">Удалить</button></div></article>`;
      })
      .join('');
    const template = document.createElement('template');
    template.innerHTML = markup;
    const old = new Map(
      [...list.querySelectorAll(':scope > .subscription-card')].map((card) => [
        card.dataset.subscriptionId,
        card,
      ]),
    );
    let index = 0;
    for (const candidate of [...template.content.children]) {
      const id = candidate.dataset.subscriptionId,
        previous = old.get(id),
        signature = candidate.innerHTML;
      let node = candidate;
      if (previous && previous._subscriptionMarkup === signature) {
        node = previous;
        old.delete(id);
      } else {
        candidate._subscriptionMarkup = signature;
        if (previous) {
          previous.replaceWith(candidate);
          old.delete(id);
        }
      }
      const current = list.children[index];
      if (current !== node) list.insertBefore(node, current || null);
      index++;
    }
    for (const node of old.values()) node.remove();
    while (list.children.length > index) list.lastElementChild.remove();
    applyPanelOrder('subscriptions');
  }
  function showSubscriptionModal(id) {
    if (
      [
        'subscriptionEditModal',
        'subscriptionPreviewModal',
        'subscriptionCleanupModal',
      ].every((name) => $(name).classList.contains('hidden'))
    ) {
      subscriptionPreviousFocus = document.activeElement;
      subscriptionAppInert = $('app').inert;
      $('app').inert = true;
    }
    for (const name of [
      'subscriptionEditModal',
      'subscriptionPreviewModal',
      'subscriptionCleanupModal',
    ])
      $(name).classList.toggle('hidden', name !== id);
    $(id).querySelector('.modal-card').scrollTop = 0;
    $(id).querySelector('input,button')?.focus();
  }
  async function closeSubscriptionModal(force = false) {
    if (subscriptionBusy && force !== true) {
      toast('Дождитесь завершения операции', true);
      return;
    }
    if (
      force !== true &&
      !$('subscriptionEditModal').classList.contains('hidden') &&
      subscriptionFormInitial &&
      JSON.stringify([
        $('subscriptionName').value,
        $('subscriptionURL').value,
      ]) !== subscriptionFormInitial &&
      !(await confirmPanel('Отменить несохранённые изменения подписки?', {
        title: 'Несохранённая подписка',
        accept: 'Отменить изменения',
      }))
    )
      return;
    for (const id of [
      'subscriptionEditModal',
      'subscriptionPreviewModal',
      'subscriptionCleanupModal',
    ])
      $(id).classList.add('hidden');
    $('app').inert = subscriptionAppInert;
    subscriptionToken = '';
    subscriptionCleanupToken = '';
    subscriptionTokenSession = null;
    subscriptionCleanupTokenSession = null;
    if (subscriptionPreviousFocus?.isConnected)
      subscriptionPreviousFocus.focus();
    subscriptionPreviousFocus = null;
  }
  function subscriptionFormOpen(sub) {
    subscriptionEditing = sub?.id || '';
    $('subscriptionEditTitle').textContent = sub
      ? 'Изменить подписку'
      : 'Добавить подписку';
    $('subscriptionName').value = sub?.name || '';
    $('subscriptionURL').value = sub?.url || '';
    $('subscriptionEditNote').textContent = sub
      ? 'Изменение адреса может повлиять на сопоставление профилей. Новые данные загрузятся при следующем обновлении.'
      : 'Сначала покажем, что найдено. Подписка и профили не добавятся до подтверждения.';
    $('subscriptionEditSubmit').textContent = sub
      ? 'Сохранить'
      : 'Проверить подписку';
    subscriptionFormInitial = JSON.stringify([
      $('subscriptionName').value,
      $('subscriptionURL').value,
    ]);
    $('subscriptionEditError').textContent = '';
    showSubscriptionModal('subscriptionEditModal');
  }
  async function subscriptionPreview(payload) {
    if (subscriptionBusy) return;
    subscriptionBusy = true;
    const session = getSession(),
      revision = subscriptionRevision,
      editVisible = !$('subscriptionEditModal').classList.contains('hidden'),
      btn = editVisible
        ? $('subscriptionEditSubmit')
        : document.querySelector(
            `[data-sub-action="update"][data-sub-id="${CSS.escape(payload.id || '')}"]`,
          ),
      restore = busyLabel(btn, 'Загрузка…');
    if (btn) btn.disabled = true;
    try {
      const data = await api('/api/subscriptions/preview', {
        method: 'POST',
        body: JSON.stringify(payload),
      });
      if (
        session !== getSession() ||
        (editVisible &&
          (revision !== subscriptionRevision ||
            $('subscriptionName').value.trim() !== payload.name ||
            $('subscriptionURL').value.trim() !== payload.url))
      ) {
        if (editVisible)
          $('subscriptionEditError').textContent =
            'Данные или сеанс изменились. Повторите проверку подписки.';
        else toast('Сеанс изменился. Повторите проверку подписки.', true);
        return;
      }
      subscriptionToken = data.token;
      subscriptionTokenSession = session;
      $('subscriptionPreviewTitle').textContent = payload.id
        ? 'Обновление подписки'
        : 'Предварительная проверка';
      $('subscriptionPreviewName').textContent = data.name;
      $('subscriptionPreviewError').textContent = data.error || '';
      $('subscriptionApply').disabled = !data.token;
      const labels = {
          add: 'Добавить',
          change: 'Изменён',
          same: 'Без изменений',
          missing: 'Не найден',
          ambiguous: 'Неоднозначно',
          conflict: 'Изменён вручную',
          unsupported: 'Не поддерживается',
          invalid: 'Ошибка параметров',
        },
        counts = {};
      for (const item of data.items)
        counts[item.action] = (counts[item.action] || 0) + 1;
      $('subscriptionSummary').innerHTML = Object.entries(counts)
        .map(([k, v]) => `<span>${esc(labels[k] || k)}: ${v}</span>`)
        .join('');
      $('subscriptionItems').innerHTML = data.items
        .map(
          (item) =>
            `<div class="subscription-item"><div><strong>${esc(item.name)}</strong><small>${esc(item.type || '')}${item.detail ? ' · ' + esc(item.detail) : ''}</small></div><span class="sub-state ${['missing', 'ambiguous', 'conflict', 'unsupported', 'invalid'].includes(item.action) ? 'warn' : ''}">${esc(labels[item.action] || item.action)}</span></div>`,
        )
        .join('');
      showSubscriptionModal('subscriptionPreviewModal');
    } catch (e) {
      if (
        session !== getSession() ||
        (editVisible && revision !== subscriptionRevision)
      ) {
        if (editVisible)
          $('subscriptionEditError').textContent =
            'Данные или сеанс изменились. Повторите проверку подписки.';
      } else if (editVisible)
        $('subscriptionEditError').textContent = e.message;
      else toast(e.message, true);
    } finally {
      restore();
      if (btn) btn.disabled = false;
      subscriptionBusy = false;
    }
  }
  async function previewSubscriptionCleanup(id, button) {
    if (subscriptionBusy) return;
    subscriptionBusy = true;
    const session = getSession(),
      restore = busyLabel(button, 'Проверка…');
    button.disabled = true;
    try {
      const data = await api('/api/subscriptions/cleanup-preview', {
        method: 'POST',
        body: JSON.stringify({ id }),
      });
      if (session !== getSession()) {
        toast('Сеанс изменился. Повторите проверку.', true);
        return;
      }
      subscriptionCleanupToken = data.token || '';
      subscriptionCleanupTokenSession = session;
      const candidates = data.candidates || [],
        blocked = data.blocked || [];
      $('subscriptionCleanupSummary').innerHTML =
        `<span>Можно удалить: ${candidates.length}</span><span>Останутся: ${blocked.length}</span>`;
      $('subscriptionCleanupItems').innerHTML =
        [
          ...candidates.map(
            (p) =>
              `<div class="subscription-item"><div><strong>${esc(p.name)}</strong><small>Не найден в подписке</small></div><span class="sub-state">Удалить</span></div>`,
          ),
          ...blocked.map(
            (p) =>
              `<div class="subscription-item"><div><strong>${esc(p.name)}</strong><small>${esc(p.reason)}</small></div><span class="sub-state warn">Останется</span></div>`,
          ),
        ].join('') ||
        '<p class="hint">После повторной проверки подходящих выходов нет. Обновите подписку, чтобы актуализировать список.</p>';
      $('subscriptionCleanupError').textContent = '';
      $('subscriptionCleanupApply').disabled = !subscriptionCleanupToken;
      $('subscriptionCleanupApply').dataset.count = candidates.length;
      showSubscriptionModal('subscriptionCleanupModal');
    } catch (err) {
      toast(err.message, true);
    } finally {
      restore();
      button.disabled = false;
      subscriptionBusy = false;
    }
  }
  function initSubscriptions() {
    $('subscriptionAdd').onclick = () => subscriptionFormOpen(null);
    for (const id of ['subscriptionName', 'subscriptionURL'])
      for (const event of ['input', 'change'])
        $(id).addEventListener(event, () => {
          subscriptionRevision++;
        });
    $('subscriptionForm').onsubmit = async (e) => {
      e.preventDefault();
      if (subscriptionBusy) return;
      const name = $('subscriptionName').value.trim(),
        url = $('subscriptionURL').value.trim();
      if (subscriptionEditing) {
        subscriptionBusy = true;
        const b = $('subscriptionEditSubmit'),
          restore = busyLabel(b, 'Сохранение…'),
          session = getSession(),
          revision = subscriptionRevision,
          id = subscriptionEditing;
        b.disabled = true;
        try {
          await api('/api/subscriptions/edit', {
            method: 'POST',
            body: JSON.stringify({ id, name, url }),
          });
          const sameSession = session === getSession(),
            unchanged =
              sameSession &&
              revision === subscriptionRevision &&
              subscriptionEditing === id &&
              $('subscriptionName').value.trim() === name &&
              $('subscriptionURL').value.trim() === url;
          if (unchanged) closeSubscriptionModal(true);
          else
            $('subscriptionEditError').textContent = sameSession
              ? 'Отправленная версия сохранена. Новые изменения ещё не сохранены.'
              : 'Предыдущая версия сохранена после смены сеанса. Проверьте текущие данные перед сохранением.';
          if (sameSession) {
            await refresh();
            toast(
              unchanged
                ? 'Подписка сохранена'
                : 'Отправленная версия сохранена. Новые изменения ещё не сохранены.',
            );
          }
        } catch (err) {
          $('subscriptionEditError').textContent =
            session === getSession()
              ? err.message
              : 'Запрос завершился после смены сеанса. Проверьте данные и повторите сохранение при необходимости.';
        } finally {
          restore();
          b.disabled = false;
          subscriptionBusy = false;
        }
      } else await subscriptionPreview({ name, url });
    };
    $('subscriptionList').onclick = async (e) => {
      const b = e.target.closest('[data-sub-action]');
      if (!b || subscriptionBusy) return;
      const sub = (getState().settings.subscriptions || []).find(
        (x) => x.id === b.dataset.subId,
      );
      if (!sub) return;
      if (b.dataset.subAction === 'edit') subscriptionFormOpen(sub);
      else if (b.dataset.subAction === 'update')
        await subscriptionPreview({ id: sub.id });
      else if (b.dataset.subAction === 'cleanup')
        await previewSubscriptionCleanup(sub.id, b);
      else if (b.dataset.subAction === 'delete') {
        if (
          !(await confirmPanel(
            `Удалить подписку «${sub.name}»? Её профили останутся обычными выходами, а привязки не изменятся.`,
            { title: 'Удалить подписку?', accept: 'Удалить', danger: true },
          ))
        )
          return;
        subscriptionBusy = true;
        try {
          await api('/api/subscriptions/delete', {
            method: 'POST',
            body: JSON.stringify({ id: sub.id }),
          });
          await refresh();
          toast('Подписка удалена, профили сохранены');
        } catch (err) {
          toast(err.message, true);
        } finally {
          subscriptionBusy = false;
        }
      }
    };
    $('subscriptionCleanupApply').onclick = async () => {
      if (subscriptionBusy || !subscriptionCleanupToken) return;
      if (subscriptionCleanupTokenSession !== getSession()) {
        subscriptionCleanupToken = '';
        $('subscriptionCleanupApply').disabled = true;
        $('subscriptionCleanupError').textContent =
          'Сеанс изменился. Повторите проверку.';
        return;
      }
      const count = $('subscriptionCleanupApply').dataset.count;
      if (
        !(await confirmPanel(
          `Удалить отсутствующие выходы: ${count}? Список показан в предыдущем окне. Если активная конфигурация изменится, ядро может перезапуститься.`,
          { title: 'Подтвердить удаление', accept: 'Удалить', danger: true },
        ))
      )
        return;
      if (subscriptionCleanupTokenSession !== getSession()) {
        subscriptionCleanupToken = '';
        $('subscriptionCleanupApply').disabled = true;
        $('subscriptionCleanupError').textContent =
          'Сеанс изменился. Повторите проверку.';
        return;
      }
      subscriptionBusy = true;
      const b = $('subscriptionCleanupApply'),
        restore = busyLabel(b, 'Удаление…');
      b.disabled = true;
      try {
        const data = await api('/api/subscriptions/cleanup-apply', {
          method: 'POST',
          body: JSON.stringify({ token: subscriptionCleanupToken }),
        });
        closeSubscriptionModal(true);
        await refresh();
        toast(
          `Удалено выходов: ${data.removed}${data.restarted ? ' · ядро перезапущено' : ''}`,
        );
      } catch (err) {
        subscriptionCleanupToken = '';
        $('subscriptionCleanupError').textContent =
          err.message + ' Повторите проверку.';
      } finally {
        restore();
        b.disabled = !subscriptionCleanupToken;
        subscriptionBusy = false;
      }
    };
    $('subscriptionApply').onclick = async () => {
      if (subscriptionBusy || !subscriptionToken) return;
      if (subscriptionTokenSession !== getSession()) {
        subscriptionToken = '';
        $('subscriptionApply').disabled = true;
        $('subscriptionPreviewError').textContent =
          'Сеанс изменился. Повторите проверку подписки.';
        return;
      }
      subscriptionBusy = true;
      const b = $('subscriptionApply'),
        restore = busyLabel(b, 'Применение…');
      b.disabled = true;
      try {
        const result = await api('/api/subscriptions/apply', {
          method: 'POST',
          body: JSON.stringify({ token: subscriptionToken }),
        });
        closeSubscriptionModal(true);
        await refresh();
        toast(
          result.restarted
            ? 'Подписка обновлена, ядро перезапущено'
            : 'Подписка обновлена',
        );
      } catch (e) {
        subscriptionToken = '';
        $('subscriptionPreviewError').textContent =
          e.message + ' Повторите проверку.';
      } finally {
        restore();
        b.disabled = !subscriptionToken;
        subscriptionBusy = false;
      }
    };
    document
      .querySelectorAll('[data-sub-close]')
      .forEach((b) => (b.onclick = closeSubscriptionModal));
    for (const id of [
      'subscriptionEditModal',
      'subscriptionPreviewModal',
      'subscriptionCleanupModal',
    ]) {
      const modal = $(id);
      modal.onclick = (e) => {
        if (e.target === modal) closeSubscriptionModal();
      };
      modal.addEventListener('keydown', (e) => {
        if (e.key === 'Escape') {
          e.preventDefault();
          closeSubscriptionModal();
        } else if (e.key === 'Tab') {
          const focus = [
            ...modal.querySelectorAll(
              'button:not([disabled]),input:not([disabled])',
            ),
          ].filter((x) => x.getClientRects().length);
          if (focus.length) {
            if (e.shiftKey && document.activeElement === focus[0]) {
              e.preventDefault();
              focus.at(-1).focus();
            } else if (!e.shiftKey && document.activeElement === focus.at(-1)) {
              e.preventDefault();
              focus[0].focus();
            }
          }
        }
      });
    }
  }

  return Object.freeze({
    init: initSubscriptions,
    render: renderSubscriptions,
  });
}
const subscriptionUI = createSubscriptionsUI({
  $,
  api,
  applyPanelOrder,
  busyLabel,
  confirmPanel,
  esc,
  fmtTime,
  panelOrderedItems,
  refresh,
  setHTML,
  toast,
  getState: () => state,
  getSession: () => stateCoordinator.session(),
});
