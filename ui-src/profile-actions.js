// Profile card actions own their per-profile busy state.
function createProfileActions({
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState,
  openEdit,
  openSpeedTest,
  refresh,
  runConnectionTest,
  toast,
}) {
  const profileBusy = new Set();
  async function profileAction(act, id) {
    const p = getState().profiles.find((x) => x.id === id);
    if (!p) return;
    if (act === 'edit') return openEdit(p);
    if (act === 'toggle') {
      if (profileBusy.has(id)) return;
      profileBusy.add(id);
      try {
        if (!(await confirmApply())) return;
        const button = document.querySelector(
            `[data-id="${CSS.escape(id)}"][data-act="toggle"]`,
          ),
          restore = busyLabel(button, 'Сохранение…');
        if (button) button.disabled = true;
        try {
          const edited = structuredClone(p);
          edited.enabled = !p.enabled;
          await api('/api/profiles/' + encodeURIComponent(p.id) + '?apply=1', {
            method: 'PUT',
            body: JSON.stringify(edited),
          });
          await refresh();
          toast(
            getState().core?.running
              ? 'Состояние сохранено'
              : 'Состояние сохранено; ядро остановлено',
          );
        } catch (e) {
          toast(e.message, true);
        } finally {
          restore();
          if (button) button.disabled = false;
        }
      } finally {
        profileBusy.delete(id);
      }
      return;
    }
    if (act === 'delete') {
      if (profileBusy.has(id)) return;
      profileBusy.add(id);
      try {
        if (
          !(await confirmPanel(
            `Удалить профиль «${p.name}»? ${getState().core?.running ? 'Ядро перезапустится, соединения прервутся, TUN временно исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть.' : 'Ядро останется остановленным.'}`,
            { title: 'Удаление профиля', accept: 'Удалить', danger: true },
          ))
        )
          return;
        const button = document.querySelector(
            `[data-id="${CSS.escape(id)}"][data-act="delete"]`,
          ),
          restore = busyLabel(button, 'Удаление…');
        if (button) button.disabled = true;
        try {
          await api('/api/profiles/' + encodeURIComponent(id) + '?apply=1', {
            method: 'DELETE',
          });
          await refresh();
          toast(
            getState().core?.running
              ? 'Профиль удалён'
              : 'Удалено; ядро остановлено',
          );
        } catch (e) {
          toast(e.message, true);
        } finally {
          restore();
          if (button) button.disabled = false;
        }
        return;
      } finally {
        profileBusy.delete(id);
      }
    }
    if (act === 'test') {
      await runConnectionTest(id);
      return;
    }
    if (act === 'speed') {
      openSpeedTest(p);
      return;
    }
    if (act === 'link') {
      try {
        const r = await api('/api/link', {
          method: 'POST',
          body: JSON.stringify({ id }),
        });
        await navigator.clipboard.writeText(r.link);
        toast('Ссылка скопирована');
      } catch (e) {
        toast(e.message, true);
      }
    }
  }
  return Object.freeze({ run: profileAction });
}
const profileActions = createProfileActions({
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState: () => state,
  openEdit,
  openSpeedTest,
  refresh,
  runConnectionTest,
  toast,
});
