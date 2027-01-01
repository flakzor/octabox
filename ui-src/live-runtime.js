// Memory-only live snapshots and generation; exposed facade has fixed keys.
function createLiveRuntime({
  document,
  $,
  getState,
  getMonitor,
  getGroups,
  getInbound,
}) {
  let generation = 0;
  const entries = { group: null, inbound: null, monitor: null, log: null },
    cache = {};
  for (const key of Object.keys(entries))
    Object.defineProperty(cache, key, {
      enumerable: true,
      get: () => entries[key],
      set: (value) => {
        entries[key] = value;
      },
    });
  Object.freeze(cache);
  function invalidate() {
    generation++;
    for (const key of Object.keys(entries)) entries[key] = null;
    const monitor = getMonitor();
    if (monitor.isCached()) monitor.resetMonitor();
  }
  function ready() {
    return !document.hidden && !$('app').classList.contains('hidden');
  }
  function recent(entry) {
    return entry && Date.now() - entry.at < 15000;
  }
  function stamp(entry) {
    return (
      ' · снимок на ' +
      new Date(entry.at).toLocaleTimeString('ru-RU') +
      '; обновляем'
    );
  }
  function warm() {
    if (!ready()) return;
    if ((getState().settings.groups || []).length) getGroups().loadStatus();
    if (getInbound().fromSettings().length) getInbound().loadStatus();
  }
  return Object.freeze({
    cache,
    generation: () => generation,
    invalidate,
    ready,
    recent,
    stamp,
    warm,
  });
}
const liveRuntime = createLiveRuntime({
  document,
  $,
  getState: () => state,
  getMonitor: () => monitorUI,
  getGroups: () => groupUI,
  getInbound: () => inboundUI,
});
const liveCache = liveRuntime.cache;
function invalidateLive() {
  return liveRuntime.invalidate();
}
function liveReady() {
  return liveRuntime.ready();
}
function liveRecent(entry) {
  return liveRuntime.recent(entry);
}
function liveStamp(entry) {
  return liveRuntime.stamp(entry);
}
function warmLive() {
  return liveRuntime.warm();
}
