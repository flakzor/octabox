// Import has one in-flight operation and tracks the currently open form.
function createImportUI({
  $,
  api,
  confirmPanel,
  esc,
  profileDetail,
  getState,
  refresh,
  resizeLinkField,
  toast,
}) {
  let busy = false,
    session = 0,
    revision = 0;
  function open() {
    session++;
    $('importModal').classList.remove('hidden');
    resizeLinkField($('links'));
    $('links').focus();
  }
  function close() {
    session++;
    $('importModal').classList.add('hidden');
    $('showImport').focus();
  }
  function markEdit() {
    revision++;
  }
  async function run() {
    if (busy) return;
    const link = $('links').value.trim();
    if (!link) return toast('Вставьте ссылку', true);
    const name = $('importName').value.trim(),
      startedSession = session,
      startedRevision = revision,
      button = $('import');
    let sent = false;
    busy = true;
    button.disabled = true;
    const sameSession = () =>
      session === startedSession &&
      !$('importModal').classList.contains('hidden');
    const unchanged = () =>
      sameSession() &&
      revision === startedRevision &&
      $('links').value.trim() === link &&
      $('importName').value.trim() === name;
    const stale = () => {
      if (sameSession())
        $('importResult').textContent =
          'Данные изменились. Повторите предварительную проверку.';
    };
    try {
      const preview = await api('/api/import', {
        method: 'POST',
        body: JSON.stringify({ link, name, preview: true }),
      });
      if (!unchanged()) {
        stale();
        return;
      }
      let previewHtml =
        '<p><b>Предварительная проверка — ещё не сохранено</b></p>';
      for (const p of preview.imported || [])
        previewHtml += `<p>${esc(p.name)} · ${esc(p.type)} · ${esc(profileDetail(p))}${p.warnings?.length ? '<br>' + p.warnings.map(esc).join('<br>') : ''}</p>`;
      if (preview.errors?.length)
        previewHtml += `<p class="error">${preview.errors.map(esc).join('<br>')}</p>`;
      $('importResult').innerHTML = previewHtml;
      if (!preview.imported?.length) return;
      const previewWarnings = [
        ...new Set((preview.imported || []).flatMap((p) => p.warnings || [])),
      ];
      if (
        !(await confirmPanel(
          `Импортировать проверенных профилей: ${preview.imported.length}?${preview.errors?.length ? ' Некоторые ссылки содержат ошибки и не будут импортированы.' : ''}${previewWarnings.length ? '\n\n' + previewWarnings.slice(0, 5).join('\n') + (previewWarnings.length > 5 ? '\nОстальные предупреждения показаны в предварительной проверке.' : '') : ''}\n\nПрофили не привязываются к входам автоматически.`,
          { title: 'Импорт профилей', accept: 'Импортировать' },
        ))
      )
        return;
      if (!unchanged()) {
        stale();
        return;
      }
      sent = true;
      const data = await api('/api/import', {
        method: 'POST',
        body: JSON.stringify({ link, name }),
      });
      if (sameSession()) {
        const newer = !unchanged();
        let html = '';
        if (data.imported?.length)
          html += `<p class="import-counts"><span>Импортировано: <b>${data.imported.length}</b></span><span>Включено: <b id="importEnabledCount">${getState().profiles.filter((p) => p.enabled).length}</b></span></p>`;
        if (data.errors?.length)
          html += `<p class="error">${data.errors.map(esc).join('<br>')}</p>${newer ? '' : '<p class="hint">Уже импортированные ссылки остались в поле; удалите их перед повтором, чтобы не создать дубликаты.</p>'}`;
        if (newer)
          html +=
            '<p class="hint">Новые данные в полях ещё не импортированы.</p>';
        $('importResult').innerHTML = html;
        if (data.imported?.length && !data.errors?.length && !newer) {
          $('links').value = '';
          resizeLinkField($('links'));
          $('importName').value = '';
        }
      }
      if (data.imported?.length) {
        await refresh();
        toast(
          'Профиль добавлен. Привяжите его к inbound, чтобы направить трафик.',
        );
      }
    } catch (e) {
      if (sent || unchanged()) toast(e.message, true);
      else stale();
    } finally {
      button.disabled = false;
      busy = false;
    }
  }
  return Object.freeze({ open, close, markEdit, run });
}
const importUI = createImportUI({
  $,
  api,
  confirmPanel,
  esc,
  profileDetail,
  getState: () => state,
  refresh,
  resizeLinkField,
  toast,
});
