// Reject or retry snapshots invalidated by another refresh, mutation or session change.
function createStateCoordinator({
  api,
  apply,
  onError,
  onPendingChange = () => {},
  onForeignDone = () => {},
}) {
  let revision = 0,
    sessionEpoch = 0,
    latestRequest = 0,
    activeTicket = 0,
    activeSession = 0,
    waiters = [],
    uncertain = false;
  const pendingBySession = new Map();
  function pendingCurrent() {
    return pendingBySession.get(sessionEpoch) || 0;
  }
  function foreignPending() {
    let n = 0;
    for (const [session, count] of pendingBySession)
      if (session !== sessionEpoch) n += count;
    return n;
  }
  function report() {
    onPendingChange({ foreign: foreignPending(), uncertain });
  }
  function wake() {
    const current = waiters;
    waiters = [];
    for (const resolve of current) resolve();
  }
  function invalidate() {
    revision++;
  }
  function transition() {
    sessionEpoch++;
    invalidate();
    wake();
    report();
  }
  function beginMutation() {
    const session = sessionEpoch;
    pendingBySession.set(session, (pendingBySession.get(session) || 0) + 1);
    invalidate();
    report();
    return session;
  }
  function endMutation(session, transportFailed = false) {
    const count = pendingBySession.get(session) || 0;
    if (!count) throw Error('Unbalanced mutation lifecycle');
    if (count === 1) pendingBySession.delete(session);
    else pendingBySession.set(session, count - 1);
    const foreign = session !== sessionEpoch;
    if (foreign && transportFailed) uncertain = true;
    invalidate();
    if (!pendingCurrent()) wake();
    report();
    if (foreign) onForeignDone();
  }
  function acknowledgeUncertain() {
    uncertain = false;
    report();
  }
  async function refresh() {
    const ticket = ++latestRequest,
      session = sessionEpoch;
    activeTicket = ticket;
    activeSession = session;
    const current = () => ticket === latestRequest && session === sessionEpoch;
    try {
      while (current()) {
        if (pendingCurrent()) {
          await new Promise((resolve) => waiters.push(resolve));
          continue;
        }
        const started = revision;
        try {
          const snapshot = await api('/api/state');
          if (!current()) return;
          if (started !== revision || pendingCurrent()) continue;
          apply(snapshot);
          return;
        } catch (error) {
          if (!current()) return;
          if (started !== revision || pendingCurrent()) continue;
          onError(error);
          return;
        }
      }
    } finally {
      if (activeTicket === ticket) activeTicket = 0;
    }
  }
  return Object.freeze({
    invalidate,
    transition,
    beginMutation,
    endMutation,
    acknowledgeUncertain,
    refresh,
    isRefreshing: () => !!activeTicket && activeSession === sessionEpoch,
    session: () => sessionEpoch,
  });
}
const stateCoordinator = createStateCoordinator({
  api,
  apply: (snapshot) => {
    state = snapshot;
    invalidateLive();
    render();
    warmLive();
  },
  onError: (error) => {
    if (error.message !== 'unauthorized') toast(error.message, true);
  },
  onPendingChange: ({ foreign, uncertain }) => {
    const box = $('sessionPendingNotice'),
      text = $('sessionPendingText'),
      dismiss = $('sessionPendingDismiss');
    const message = foreign
      ? uncertain
        ? 'Запрос предыдущего сеанса ещё выполняется; результат другого запроса неизвестен. Проверьте изменения перед повтором.'
        : 'Запрос предыдущего сеанса ещё выполняется. Данные могут измениться; дождитесь результата перед повтором действия.'
      : 'Связь с запросом предыдущего сеанса прервалась. Его результат неизвестен: проверьте изменения перед повтором.';
    setText(text, message);
    box.classList.toggle('hidden', !foreign && !uncertain);
    dismiss.classList.toggle('hidden', !uncertain);
  },
  onForeignDone: () => {
    queueMicrotask(() => {
      if (liveReady() && !stateCoordinator.isRefreshing()) refresh();
    });
  },
});
