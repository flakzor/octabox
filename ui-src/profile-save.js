// Save workflow owns the in-flight guard; editor data is supplied explicitly.
function createProfileSaveUI({
  $,
  api,
  busyLabel,
  closeEdit,
  confirmApply,
  currentPattern,
  getDraft,
  getPatternDirty,
  getPatternReady,
  getRevision,
  getState,
  profileRiskMessages,
  refresh,
  showProfileServerError,
  toast,
  validateMieruBindings,
}) {
  let editSaving = false,
    unconfirmedCreation = null;
  async function saveEdit(e) {
    e.preventDefault();
    if (editSaving) return;
    editSaving = true;
    const operationButton = $('editForm').querySelector('[type=submit]');
    if (operationButton) operationButton.disabled = true;
    try {
      const id = $('editId').value;
      const p = getDraft();
      if (!p || p.id !== id) return;
      if (unconfirmedCreation === p) {
        $('editError').textContent =
          'Профиль создан, но его ID не получен. Закройте редактор и проверьте список профилей перед повторным сохранением.';
        return;
      }
      const revision = getRevision();
      if (p.mieru) {
        const m = p.mieru,
          selected = m.bindings[m.activeBinding];
        m.bindings = m.bindings.filter((b) => b === selected || b.port);
        m.activeBinding = m.bindings.indexOf(selected);
        const bindingError = validateMieruBindings(m);
        if (bindingError) {
          $('editError').textContent = bindingError;
          return;
        }
        m.useAllBindings = true;
        try {
          p.mieru.trafficPattern = $('patternRaw').value.trim();
          if (getPatternDirty() && getPatternReady()) {
            const r = await api('/api/traffic-pattern', {
              method: 'POST',
              body: JSON.stringify({
                action: 'encode',
                pattern: currentPattern(),
              }),
            });
            p.mieru.trafficPattern = r.encoded;
          }
        } catch (err) {
          $('editError').textContent = err.message;
          return;
        }
      }
      if (
        getDraft() !== p ||
        getRevision() !== revision ||
        $('editModal').classList.contains('hidden')
      )
        return;
      const enteredLink = $('editLink').value.trim();
      if (enteredLink && enteredLink !== (p.link || '')) {
        $('editError').textContent =
          'Нажмите «Заполнить поля», чтобы применить новую ссылку, или очистите поле.';
        return;
      }
      p.name = $('editName').value.trim();
      p.enabled = $('editEnabled').checked;
      if (
        !(await confirmApply(
          profileRiskMessages(p),
          !!id && !!getState().core?.running,
        ))
      )
        return;
      if (
        getDraft() !== p ||
        getRevision() !== revision ||
        $('editModal').classList.contains('hidden')
      )
        return;
      const restoreLabel = busyLabel(operationButton, 'Сохранение…');
      try {
        const result = await api(
          id
            ? '/api/profiles/' +
                encodeURIComponent(id) +
                '?apply=1&structured=1'
            : '/api/profiles',
          { method: id ? 'PUT' : 'POST', body: JSON.stringify(p) },
        );
        if (getDraft() === p && !$('editModal').classList.contains('hidden')) {
          if (getRevision() === revision) closeEdit(true);
          else {
            if (!id) {
              if (result.profile?.id) {
                p.id = result.profile.id;
                $('editId').value = p.id;
              } else unconfirmedCreation = p;
            }
            $('editError').textContent =
              !id && !result.profile?.id
                ? 'Профиль создан, но его ID не получен. Закройте редактор и проверьте список перед повторным сохранением.'
                : 'Отправленная версия сохранена. Новые изменения ещё не сохранены.';
          }
        }
        await refresh();
        toast(
          id
            ? getState().core?.running
              ? 'Профиль сохранён'
              : 'Сохранено; ядро остановлено'
            : 'Профиль создан. Привяжите его к входу, чтобы направить трафик.',
        );
      } catch (err) {
        if (getDraft() === p && !$('editModal').classList.contains('hidden'))
          showProfileServerError(err.message, p);
        else toast('Не удалось сохранить профиль: ' + err.message, true);
      } finally {
        restoreLabel();
      }
    } finally {
      if (operationButton) operationButton.disabled = false;
      editSaving = false;
    }
  }
  return Object.freeze({ save: saveEdit });
}
const profileSaveUI = createProfileSaveUI({
  $,
  api,
  busyLabel,
  closeEdit,
  confirmApply,
  currentPattern,
  getDraft: () => profileEditorUI.getDraft(),
  getPatternDirty: () => profileEditorUI.isPatternDirty(),
  getPatternReady: () => profileEditorUI.isPatternReady(),
  getRevision: () => profileEditorUI.getRevision(),
  getState: () => state,
  profileRiskMessages,
  refresh,
  showProfileServerError,
  toast,
  validateMieruBindings,
});
