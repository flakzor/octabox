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
