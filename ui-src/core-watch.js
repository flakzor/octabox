// Poll only a small authenticated runtime status. A difference triggers the
// existing serialized state refresh; failures never invent an on/off state.
function createCoreWatch({
  ready,
  session,
  getCore,
  fetchStatus,
  refresh,
  isRefreshing,
}) {
  let inflight = false;
  async function check() {
    if (inflight || !ready() || isRefreshing()) return;
    inflight = true;
    const epoch = session();
    try {
      const observed = await fetchStatus();
      if (
        epoch !== session() ||
        !ready() ||
        !observed ||
        typeof observed.running !== 'boolean'
      )
        return;
      const current = getCore();
      if (!current || typeof current.running !== 'boolean') return;
      if (
        observed.running !== current.running ||
        (observed.running &&
          (observed.pid !== current.pid ||
            observed.startedAt !== current.startedAt))
      ) {
        if (!isRefreshing()) await refresh();
      }
    } catch (_) {
      /* The last known state remains; retry on the next poll. */
    } finally {
      inflight = false;
    }
  }
  return Object.freeze({ check });
}
const coreWatch = createCoreWatch({
  ready: liveReady,
  session: () => stateCoordinator.session(),
  getCore: () => state.core,
  fetchStatus: () => apiLive('/api/core/status'),
  refresh,
  isRefreshing: () => stateCoordinator.isRefreshing(),
});
setInterval(() => coreWatch.check(), 3000);
document.addEventListener('visibilitychange', () => {
  if (!document.hidden) coreWatch.check();
});
