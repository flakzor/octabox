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
