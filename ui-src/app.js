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
