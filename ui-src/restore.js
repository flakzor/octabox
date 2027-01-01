// Backup preview and restoration: bind approval to file, view, session and drafts.
function createRestoreUI({
  $,
  document,
  api,
  confirmPanel,
  refresh,
  getSession,
  hasUnsavedDraft,
  toast,
}) {
  let busy = false,
    applying = false,
    fileRevision = 0,
    viewRevision = 0;
  function updateFile() {
    const f = $('restoreFile').files[0];
    $('restoreFileName').textContent = f ? f.name : 'Файл не выбран';
    $('restoreFileName').title = f ? f.name : '';
    $('restoreBackup').disabled = busy || !f;
  }
  function init() {
    $('restoreFile').addEventListener('change', () => {
      fileRevision++;
      updateFile();
    });
    $('settingsDialog').addEventListener('close', () => {
      viewRevision++;
    });
    $('restoreBackup').onclick = run;
    updateFile();
  }
  async function run() {
    if (busy) return;
    const input = $('restoreFile'),
      f = input.files[0],
      result = $('restoreResult');
    if (!f) {
      result.textContent = 'Выберите файл копии.';
      return;
    }
    if (hasUnsavedDraft()) {
      result.textContent =
        'Сначала сохраните или отмените несохранённые изменения.';
      return;
    }
    if (f.size > 4 * 1024 * 1024) {
      result.textContent = 'Файл больше 4 МиБ.';
      return;
    }
    const session = getSession(),
      fileVersion = fileRevision,
      viewVersion = viewRevision;
    const viewCurrent = () =>
      session === getSession() &&
      viewVersion === viewRevision &&
      $('settingsDialog').open &&
      !!document.querySelector('.backup-card')?.open;
    const sameFile = () => fileVersion === fileRevision && input.files[0] === f;
    const acceptable = () => viewCurrent() && sameFile() && !hasUnsavedDraft();
    const stale = () => {
      if (viewCurrent())
        result.textContent = hasUnsavedDraft()
          ? 'Появились несохранённые изменения. Сохраните или отмените их и повторите проверку.'
          : 'Файл изменился. Повторите проверку перед восстановлением.';
    };
    busy = true;
    updateFile();
    try {
      const text = await f.text();
      if (!acceptable()) {
        stale();
        return;
      }
      const data = JSON.parse(text),
        preview = await api('/api/restore?preview=1', {
          method: 'POST',
          body: JSON.stringify(data),
        });
      if (!acceptable()) {
        stale();
        return;
      }
      result.textContent = `Проверено: профилей ${preview.profiles}, входов ${preview.inbounds}. Пароль панели, адрес панели и пути на этом устройстве не заменяются.`;
      if (
        !(await confirmPanel(
          `Заменить настройки, ${preview.profiles} профилей и ${preview.inbounds} входов? ${preview.running ? 'Ядро перезапустится, соединения прервутся, TUN временно исчезнут.' : 'Ядро останется остановленным.'} Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть. Пароль панели сохранится.`,
          {
            title: 'Восстановление копии',
            accept: 'Восстановить',
            danger: true,
          },
        ))
      )
        return;
      if (!acceptable()) {
        stale();
        return;
      }
      applying = true;
      const r = await api('/api/restore', {
        method: 'POST',
        body: JSON.stringify(data),
      });
      if (session !== getSession()) return;
      const unchanged = sameFile();
      if (unchanged) {
        input.value = '';
        fileRevision++;
        updateFile();
      }
      await refresh();
      const message = r.running
        ? 'Копия восстановлена, ядро перезапущено.'
        : 'Копия восстановлена; ядро остаётся остановленным.';
      if (viewCurrent())
        result.textContent =
          message +
          (!unchanged || input.files[0]
            ? ' Новый выбранный файл ещё не восстановлен.'
            : '');
      else toast(message);
    } catch (e) {
      if (viewCurrent())
        result.textContent = 'Не удалось восстановить: ' + e.message;
      else if (applying && session === getSession())
        toast('Не удалось восстановить: ' + e.message, true);
    } finally {
      applying = false;
      busy = false;
      updateFile();
    }
  }
  return Object.freeze({ init, isApplying: () => applying });
}
const restoreUI = createRestoreUI({
  $,
  document,
  api,
  confirmPanel,
  refresh,
  getSession: () => stateCoordinator.session(),
  hasUnsavedDraft: () =>
    inboundUI.isDraftDirty() ||
    inboundUI.isEditorDirty() ||
    profileEditorUI.isDirty() ||
    groupUI.isDirty() ||
    settingsUI.isDirty() ||
    settingsUI.isSaving(),
  toast,
});
