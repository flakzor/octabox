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
