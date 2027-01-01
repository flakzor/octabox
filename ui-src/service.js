// Service actions share one private in-flight guard.
function createServiceUI({
  $,
  api,
  busyLabel,
  confirmPanel,
  getState,
  refresh,
  toast,
}) {
  let serviceBusy = false;
  async function service(action) {
    if (serviceBusy) return;
    serviceBusy = true;
    const buttons = ['start', 'stop', 'restart', 'apply'].map((id) => $(id));
    try {
      if (
        ['stop', 'restart', 'apply'].includes(action) &&
        getState().core?.running &&
        !(await confirmPanel(
          getState().platform === 'ubuntu'
            ? action === 'stop'
              ? 'Ядро остановится и соединения прервутся. Продолжить?'
              : 'Ядро перезапустится и соединения прервутся. Продолжить?'
            : action === 'stop'
              ? 'Ядро остановится, соединения прервутся, TUN исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть. Продолжить?'
              : 'Ядро перезапустится, соединения прервутся, TUN временно исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть. Продолжить?',
        ))
      )
        return;
      buttons.forEach((b) => (b.disabled = true));
      const restore = busyLabel(
        $(action),
        action === 'stop' ? 'Остановка…' : 'Применение…',
      );
      try {
        await api('/api/service/' + action, { method: 'POST', body: '{}' });
        await refresh();
        toast('Готово');
      } finally {
        restore();
      }
    } catch (e) {
      toast(e.message, true);
      await refresh();
    } finally {
      buttons.forEach((b) => (b.disabled = false));
      serviceBusy = false;
    }
  }

  return Object.freeze({ run: service });
}
const serviceUI = createServiceUI({
  $,
  api,
  busyLabel,
  confirmPanel,
  getState: () => state,
  refresh,
  toast,
});
const service = serviceUI.run;
