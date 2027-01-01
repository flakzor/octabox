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
