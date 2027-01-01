// The country-database panel owns its timer and receives panel services.
function createGeoUI({
  $,
  api,
  apiLive,
  fmtTime,
  savePanelField,
  setText,
  toast,
}) {
  let geoStatusTimer = null;
  async function refreshGeoStatus() {
    clearTimeout(geoStatusTimer);
    try {
      const g = await apiLive('/api/geo-country');
      const box = $('geoAuto');
      if (!box.disabled) box.checked = !!g.autoUpdate;
      const status = g.updating
        ? 'Загружаем базу…'
        : g.available
          ? 'База установлена · ' +
            (g.size / 1000000).toFixed(1).replace('.', ',') +
            ' МБ · обновлена ' +
            fmtTime(g.lastSuccess)
          : 'База не установлена';
      setText(
        $('geoStatusText'),
        status + (g.error ? ' · Ошибка: ' + g.error : ''),
      );
      $('geoUpdate').disabled = !!g.updating;
    } catch (e) {
      setText($('geoStatusText'), 'Не удалось получить состояние базы');
    }
    if (
      !document.hidden &&
      $('settingsDialog').open &&
      document.querySelector('.geo-settings').open
    )
      geoStatusTimer = setTimeout(refreshGeoStatus, 3000);
  }
  function initGeoControls() {
    document.addEventListener('visibilitychange', () => {
      if (
        !document.hidden &&
        $('settingsDialog').open &&
        document.querySelector('.geo-settings')?.open
      )
        refreshGeoStatus();
    });
    $('geoUpdate').onclick = async () => {
      const b = $('geoUpdate');
      b.disabled = true;
      try {
        await api('/api/geo-country/update', { method: 'POST', body: '{}' });
        await refreshGeoStatus();
      } catch (e) {
        toast(e.message, true);
        b.disabled = false;
      }
    };
    $('geoAuto').onchange = async function () {
      const box = this,
        enabled = box.checked;
      box.disabled = true;
      try {
        await savePanelField('geoAutoDisabled', !enabled);
      } catch (e) {
        box.checked = !enabled;
        toast(e.message, true);
      } finally {
        box.disabled = false;
      }
    };
  }

  return Object.freeze({ init: initGeoControls, refresh: refreshGeoStatus });
}
const geoUI = createGeoUI({
  $,
  api,
  apiLive,
  fmtTime,
  savePanelField,
  setText,
  toast,
});
