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
