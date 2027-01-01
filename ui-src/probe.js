// Shared connectivity and speed-test workflow owns its state.
function createProbeUI({ $, api, liveReady, getState, formatBytes }) {
  // The server enforces a shared cooldown; the client only displays it.
  let testCooldownUntil = 0,
    testBusy = false,
    testLocalBusy = false,
    testStatusPoll = false,
    testStatusRevision = 0;
  function setTestLimit(seconds, busy = false) {
    testStatusRevision++;
    testBusy = busy || testLocalBusy;
    testCooldownUntil = Date.now() + Math.max(0, Number(seconds) || 0) * 1000;
    updateTestLimitUI(true);
  }
  let lastTestLimitKey = '';
  function updateTestLimitUI(force = false) {
    const seconds = Math.max(
        0,
        Math.ceil((testCooldownUntil - Date.now()) / 1000),
      ),
      key = `${testBusy}:${seconds}`;
    if (!force && key === lastTestLimitKey) return;
    lastTestLimitKey = key;
    const text = testBusy
      ? 'Проверка выполняется. Повторить можно сразу после её завершения.'
      : seconds
        ? `Следующая проверка outbound доступна через ${seconds} с.`
        : '';
    for (const id of [
      'profileTestCooldown',
      'inboundTestCooldown',
      'modalTestCooldown',
    ]) {
      const el = $(id);
      if (el) el.textContent = text;
    }
    document
      .querySelectorAll('[data-act="test"], [data-act="speed"], .inbound-test')
      .forEach((b) => {
        b.disabled = testBusy || seconds > 0;
        b.title = text;
      });
  }
  setInterval(() => {
    updateTestLimitUI();
    if (liveReady() && testBusy && !testLocalBusy && !testStatusPoll) {
      testStatusPoll = true;
      const revision = testStatusRevision;
      api('/api/test-status')
        .then((s) => {
          if (revision === testStatusRevision)
            setTestLimit(s.testCooldownSeconds || 0, !!s.testInProgress);
        })
        .catch(() => {})
        .finally(() => {
          testStatusPoll = false;
        });
    }
  }, 1000);
  let testGeneration = 0;
  function closeTest() {
    testGeneration++;
    $('testModal').classList.add('hidden');
  }
  async function runConnectionTest(target, fromInbound = false) {
    if (testBusy || testLocalBusy || Date.now() < testCooldownUntil) return;
    const generation = ++testGeneration;
    const p =
      getState().profiles.find((x) => x.id === target) ||
      (getState().settings.groups || []).find(
        (g) => 'group:' + g.id === target,
      );
    $('testModal').classList.remove('hidden');
    $('testScope').textContent = fromInbound
      ? 'Проверяется выбранный в форме outbound, включая несохранённую привязку. Сам вход, TUN, маршруты и пользовательский UDP не проверяются.'
      : 'Проверяются два HTTP-адреса через временный SOCKS. TUN и пользовательский UDP не проверяются.';
    $('testName').textContent =
      p?.name || { direct: 'Direct', block: 'Block' }[target] || target;
    $('testStatus').textContent = 'Проверяем соединение…';
    $('testStatus').className = 'test-status pending';
    $('testSummary').textContent =
      'Запускается временное ядро и выполняются два HTTP-запроса.';
    $('testMetrics').textContent = '';
    $('testLog').textContent = '';
    $('testLogBox').classList.add('hidden');
    $('closeTest').focus();
    try {
      testLocalBusy = true;
      setTestLimit(0, true);
      const r = await api('/api/test', {
        method: 'POST',
        body: JSON.stringify({ target }),
      });
      testLocalBusy = false;
      setTestLimit(r.testCooldownSeconds || 0, false);
      if (generation !== testGeneration) return;
      const ok = r.ok === true;
      $('testStatus').textContent = ok
        ? 'Соединение проверено'
        : 'Проверка не прошла';
      $('testStatus').className = 'test-status ' + (ok ? 'success' : 'failure');
      $('testSummary').textContent = ok
        ? 'Хотя бы один тестовый HTTP-запрос через выбранный outbound получил ответ.'
        : r.error || 'Тестовый сервер вернул неподходящий HTTP-статус.';
      const metrics = [];
      if (Array.isArray(r.probes)) {
        for (const p of [...r.probes].sort((a, b) => a.site - b.site)) {
          const st =
            p.status === 'success'
              ? 'доступен'
              : p.status === 'unknown'
                ? 'не удалось проверить'
                : 'недоступен';
          metrics.push(
            'Сайт ' +
              p.site +
              ': ' +
              st +
              (p.httpCode ? ' (HTTP ' + p.httpCode + ')' : ''),
          );
        }
      }
      if (Number.isFinite(r.httpCode) && r.httpCode > 0)
        metrics.push('HTTP: ' + r.httpCode);
      if (Number.isFinite(r.latencyMs))
        metrics.push('Время запроса: ' + r.latencyMs + ' мс');
      $('testMetrics').textContent = metrics.join('  ·  ');
      if (r.log) {
        $('testLog').textContent = r.log;
        $('testLogBox').classList.remove('hidden');
      }
    } catch (err) {
      testLocalBusy = false;
      setTestLimit(err.testCooldownSeconds || 0, !!err.testInProgress);
      if (generation !== testGeneration) return;
      $('testStatus').textContent = 'Не удалось выполнить проверку';
      $('testStatus').className = 'test-status failure';
      $('testSummary').textContent = err.message;
    }
  }
  let speedTarget = '',
    speedController = null,
    speedGeneration = 0;
  function openSpeedTest(p) {
    if (testBusy || testLocalBusy || Date.now() < testCooldownUntil) return;
    speedTarget = p.id;
    speedGeneration++;
    $('speedName').textContent = p.name;
    $('speedStatus').textContent = 'Готово к проверке';
    $('speedStatus').className = 'test-status pending';
    $('speedSummary').textContent = '';
    $('speedMetrics').textContent = '';
    $('speedStart').disabled = false;
    ['speedServer', 'speedStreams', 'speedLimit'].forEach((id) => {
      $(id).disabled = false;
      $(id).dispatchEvent(new Event('change'));
    });
    $('speedStart').classList.remove('hidden');
    $('speedClose').textContent = 'Закрыть';
    $('speedModal').classList.remove('hidden');
    $('speedStart').focus();
  }
  function closeSpeedTest() {
    speedGeneration++;
    if (speedController) speedController.abort();
    $('speedModal').classList.add('hidden');
  }
  async function runSpeedTest() {
    if (speedController || testBusy || testLocalBusy || !speedTarget) return;
    const generation = ++speedGeneration,
      controller = new AbortController();
    let remaining = 0,
      serverBusy = false;
    speedController = controller;
    testLocalBusy = true;
    setTestLimit(0, true);
    $('speedStart').disabled = true;
    $('speedStart').classList.add('hidden');
    ['speedServer', 'speedStreams', 'speedLimit'].forEach((id) => {
      $(id).disabled = true;
      $(id).dispatchEvent(new Event('change'));
    });
    $('speedClose').textContent = 'Отменить';
    $('speedStatus').textContent = 'Проверяем скорость…';
    $('speedSummary').textContent =
      'Скачиваем данные. С учётом запуска ядра тест может занять до 45 секунд.';
    try {
      const r = await api('/api/speed-test', {
        method: 'POST',
        body: JSON.stringify({
          target: speedTarget,
          server: $('speedServer').value,
          streams: Number($('speedStreams').value),
          limitBytes: Number($('speedLimit').value),
        }),
        signal: controller.signal,
      });
      remaining = r.testCooldownSeconds || 0;
      if (generation !== speedGeneration) return;
      $('speedStatus').textContent = r.ok
        ? 'Скачивание завершено'
        : 'Проверка не прошла';
      $('speedStatus').className =
        'test-status ' + (r.ok ? 'success' : 'failure');
      $('speedSummary').textContent = r.ok
        ? r.complete === false
          ? 'Скорость приблизительная: тест завершён по времени, скачана часть данных. Сервер: ' +
            (r.server || 'выбранный сервер') +
            '.'
          : 'Скорость приблизительная. Потоков: ' +
            (r.streams || $('speedStreams').value) +
            '. Сервер: ' +
            (r.server || 'выбранный сервер') +
            '.'
        : r.error || 'Не удалось получить тестовые данные.';
      $('speedMetrics').textContent =
        (Number.isFinite(r.downloadMbps)
          ? 'Средняя: ' +
            r.downloadMbps.toFixed(1).replace('.', ',') +
            ' Мбит/с · '
          : '') +
        (Number.isFinite(r.peakMbps)
          ? 'Пиковая: ' + r.peakMbps.toFixed(1).replace('.', ',') + ' Мбит/с · '
          : r.ok
            ? 'Пиковая: недостаточно данных · '
            : '') +
        (Number.isFinite(r.downloadBytes)
          ? 'Получено: ' + formatBytes(r.downloadBytes)
          : '');
    } catch (err) {
      remaining = err.testCooldownSeconds || 0;
      serverBusy = !!err.testInProgress;
      if (generation !== speedGeneration) return;
      $('speedStatus').textContent = 'Не удалось выполнить проверку';
      $('speedStatus').className = 'test-status failure';
      $('speedSummary').textContent = err.message;
    } finally {
      if (speedController === controller) speedController = null;
      testLocalBusy = false;
      setTestLimit(remaining, serverBusy);
      if (generation === speedGeneration)
        $('speedClose').textContent = 'Закрыть';
      if (controller.signal.aborted && liveReady()) {
        try {
          const revision = testStatusRevision,
            status = await api('/api/test-status');
          if (revision === testStatusRevision)
            setTestLimit(
              status.testCooldownSeconds || 0,
              !!status.testInProgress,
            );
        } catch (e) {}
      }
    }
  }

  async function testInbound(target) {
    await runConnectionTest(target, true);
  }
  return Object.freeze({
    setTestLimit,
    updateTestLimitUI,
    closeTest,
    runConnectionTest,
    openSpeedTest,
    closeSpeedTest,
    runSpeedTest,
    testInbound,
  });
}
const probeUI = createProbeUI({
  $,
  api,
  liveReady,
  getState: () => state,
  formatBytes: (n) => monitorBytes(n),
});
const {
  setTestLimit,
  updateTestLimitUI,
  closeTest,
  runConnectionTest,
  openSpeedTest,
  closeSpeedTest,
  runSpeedTest,
  testInbound,
} = probeUI;
