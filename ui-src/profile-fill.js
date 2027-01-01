// Link preview uses explicit editor accessors and never saves a profile itself.
function createProfileFillUI({
  $,
  api,
  applyPreview,
  confirmPanel,
  getDraft,
  getRevision,
}) {
  async function fillProfileFromLink() {
    const field = $('editLink'),
      message = $('fillProfileMessage'),
      button = $('fillProfileButton');
    const link = field.value.trim(),
      draft = getDraft(),
      revision = getRevision();
    const report = (text, error = false) => {
      message.textContent = text;
      message.className = error ? 'error' : 'hint';
    };
    if (!link) {
      report('Вставьте ссылку.', true);
      field.focus();
      return;
    }
    if (link.split(/[\r\n]+/).filter((x) => x.trim()).length !== 1) {
      report('Вставьте ровно одну ссылку.', true);
      return;
    }
    if (!draft) return;
    button.disabled = true;
    report('Проверяем ссылку…');
    try {
      const data = await api('/api/import', {
        method: 'POST',
        body: JSON.stringify({ link, preview: true }),
      });
      if (
        getDraft() !== draft ||
        getRevision() !== revision ||
        field.value.trim() !== link ||
        $('editModal').classList.contains('hidden')
      )
        return;
      if (data.errors?.length || data.imported?.length !== 1) {
        report(data.errors?.join(' ') || 'Не удалось разобрать ссылку.', true);
        return;
      }
      const parsed = data.imported[0];
      if (parsed.type !== draft.type || !parsed[parsed.type]) {
        report(
          `Ссылка содержит ${parsed.type}, а открыт профиль ${draft.type}. Выберите подходящий протокол.`,
          true,
        );
        return;
      }
      if (
        !(await confirmPanel(
          'Заполнить параметры из ссылки? Текущие параметры протокола будут заменены, включая настройки, которых нет в ссылке. Имя и состояние не изменятся. Профиль пока не сохраняется.',
          { title: 'Заполнить из ссылки', accept: 'Заполнить' },
        ))
      ) {
        report('Заполнение отменено.');
        return;
      }
      if (
        getDraft() !== draft ||
        getRevision() !== revision ||
        field.value.trim() !== link ||
        $('editModal').classList.contains('hidden')
      ) {
        report(
          'Форма изменилась. Проверьте данные и повторите заполнение.',
          true,
        );
        return;
      }
      applyPreview(draft, parsed, link);
      report(
        'Поля заполнены. Проверьте параметры и нажмите «Сохранить».' +
          (parsed.warnings?.length ? ' ' + parsed.warnings.join(' ') : ''),
      );
    } catch (e) {
      if (getDraft() === draft && !$('editModal').classList.contains('hidden'))
        report('Не удалось разобрать ссылку: ' + e.message, true);
    } finally {
      button.disabled = false;
    }
  }
  return Object.freeze({ fill: fillProfileFromLink });
}
const profileFillUI = createProfileFillUI({
  $,
  api,
  applyPreview: applyParsedProfilePreview,
  confirmPanel,
  getDraft: () => profileEditorUI.getDraft(),
  getRevision: () => profileEditorUI.getRevision(),
});
