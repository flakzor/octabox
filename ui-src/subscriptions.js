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
