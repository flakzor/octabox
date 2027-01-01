// Diagnostic log view owns its timer, displayed text and in-flight request.
function createLogUI({
  $,
  apiLive,
  getLiveGeneration,
  liveCache,
  liveReady,
  liveRecent,
}) {
  let logTimer = null;
  function startLogTimer() {
    stopLogTimer();
    if ($('autoLogs').checked)
      logTimer = setInterval(() => {
        if (liveReady() && $('tab-diagnostics').classList.contains('active'))
          loadLogs();
      }, 4000);
  }
  function stopLogTimer() {
    if (logTimer) clearInterval(logTimer);
    logTimer = null;
  }
  let logText = '';
  function updateLogText(value) {
    const el = $('logs');
    if (el.textContent === value) return;
    const top = el.scrollTop,
      left = el.scrollLeft,
      bottom = el.scrollHeight - el.clientHeight - top < 3,
      selection = window.getSelection();
    let offsets = null;
    if (
      selection &&
      selection.rangeCount &&
      el.contains(selection.anchorNode) &&
      el.contains(selection.focusNode)
    ) {
      const offset = (node, pos) => {
        const range = document.createRange();
        range.selectNodeContents(el);
        range.setEnd(node, pos);
        return range.toString().length;
      };
      offsets = [
        offset(selection.anchorNode, selection.anchorOffset),
        offset(selection.focusNode, selection.focusOffset),
      ];
    }
    el.textContent = value;
    if (offsets && el.firstChild && selection.setBaseAndExtent) {
      const n = el.firstChild,
        max = n.length;
      selection.setBaseAndExtent(
        n,
        Math.min(offsets[0], max),
        n,
        Math.min(offsets[1], max),
      );
    }
    el.scrollTop = bottom ? el.scrollHeight : top;
    el.scrollLeft = left;
  }
  function filterLogs() {
    const mode = $('logFilter').value,
      query = $('logSearch').value.toLocaleLowerCase();
    const lines = logText.split('\n').filter((line) => {
      const level =
        mode === 'all' ||
        (mode === 'warn'
          ? /\b(warn(?:ing)?|error|fatal|panic)\b/i
          : /\b(error|fatal|panic)\b/i
        ).test(line);
      return level && (!query || line.toLocaleLowerCase().includes(query));
    });
    updateLogText(
      lines.join('\n') || (logText ? '(нет совпадений)' : '(журнал пуст)'),
    );
  }
  let logInFlight = null;
  function showLogSnapshot() {
    const entry = liveCache.log;
    if (liveRecent(entry)) {
      logText = entry.data.log || '';
      filterLogs();
      $('logError').textContent = entry.data.logError
        ? 'Ошибка записи журнала: ' + entry.data.logError
        : '';
      $('logFreshness').textContent =
        'Снимок на ' +
        new Date(entry.at).toLocaleTimeString('ru-RU') +
        '; обновляем…';
    } else {
      logText = '';
      filterLogs();
      $('logError').textContent = '';
      $('logFreshness').textContent = 'Загружаем журнал…';
    }
  }
  async function loadLogs() {
    if (!liveReady()) return;
    if (logInFlight) return logInFlight;
    const generation = getLiveGeneration();
    const request = (async () => {
      try {
        const r = await apiLive('/api/logs?lines=300');
        if (generation !== getLiveGeneration() || !liveReady()) return;
        liveCache.log = { data: r, at: Date.now() };
        if ($('tab-diagnostics').classList.contains('active')) {
          logText = r.log || '';
          filterLogs();
          $('logError').textContent = r.logError
            ? 'Ошибка записи журнала: ' + r.logError
            : '';
          $('logFreshness').textContent =
            'Проверено в ' +
            new Date(liveCache.log.at).toLocaleTimeString('ru-RU');
        }
      } catch (e) {
        if (
          generation === getLiveGeneration() &&
          liveReady() &&
          $('tab-diagnostics').classList.contains('active')
        ) {
          $('logError').textContent = e.message;
          $('logFreshness').textContent = liveCache.log
            ? 'Не удалось обновить; показан снимок на ' +
              new Date(liveCache.log.at).toLocaleTimeString('ru-RU')
            : 'Не удалось загрузить журнал';
        }
      } finally {
        logInFlight = null;
        if (
          generation !== getLiveGeneration() &&
          liveReady() &&
          $('tab-diagnostics').classList.contains('active')
        )
          loadLogs();
      }
    })();
    logInFlight = request;
    return request;
  }

  function clearText() {
    logText = '';
    $('logs').textContent = '';
  }
  return Object.freeze({
    start: startLogTimer,
    stop: stopLogTimer,
    showSnapshot: showLogSnapshot,
    load: loadLogs,
    filter: filterLogs,
    clearText,
    updateText: updateLogText,
  });
}
const logUI = createLogUI({
  $,
  apiLive,
  getLiveGeneration: () => liveRuntime.generation(),
  liveCache,
  liveReady,
  liveRecent,
});
