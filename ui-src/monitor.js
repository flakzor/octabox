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
