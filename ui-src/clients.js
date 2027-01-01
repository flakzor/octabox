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
