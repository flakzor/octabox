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
