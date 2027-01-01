// Settings draft and save lifecycle are owned by this instance.
function createSettingsUI({
  $,
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState,
  refresh,
  toast,
}) {
  let settingsSaving = false,
    settingsDirty = false,
    settingsRevision = 0;
  function markDirty() {
    settingsDirty = true;
    settingsRevision++;
  }
  function clearDirty() {
    settingsDirty = false;
    settingsRevision++;
  }
  async function saveSettings(e) {
    e?.preventDefault();
    if (settingsSaving) return;
    settingsSaving = true;
    $('settingsSaveFeedback').classList.add('hidden');
    const form = e?.currentTarget || $('settingsForm'),
      section = form.dataset.settingsSection || 'general',
      operationButton = form.querySelector('[type=submit]'),
      savedRevision = settingsRevision;
    if (operationButton) operationButton.disabled = true;
    try {
      e?.preventDefault();
      const s = structuredClone(getState().settings);
      if (section === 'general') {
        s.autoStart = $('autoStart').checked;
        s.logLevel = $('logLevel').value;
        s.logMaxSizeMB = Number($('logMaxSizeMB').value);
        s.logMaxFiles = Number($('logMaxFiles').value);
        s.testUrl = $('testUrl').value.trim();
        s.testUrl2 = $('testUrl2').value.trim();
        s.uiFont = $('uiFont').value;
      }
      if (section === 'tls') {
        s.certificateStore = $('certStore').value;
        s.certificatePath = $('certPath').value.trim();
        s.certificate = $('certificate').value.trim();
      }
      if (section === 'web') {
        s.webListen = $('webListen').value.trim();
        s.webAllowedHosts = $('webHosts')
          .value.split(',')
          .map((x) => x.trim())
          .filter(Boolean);
        s.webAllowedSubnets = $('webSubnets')
          .value.split(/[\s,]+/)
          .map((x) => x.trim())
          .filter(Boolean);
      }
      const addressChanged = s.webListen !== getState().settings.webListen;
      if (
        addressChanged &&
        !(await confirmPanel(
          'Адрес панели изменится сразу после сохранения. Возможно, потребуется открыть новый адрес и заново войти. Проверьте доступность адреса с этого устройства. Продолжить?',
          { title: 'Смена адреса панели', accept: 'Сохранить' },
        ))
      )
        return;
      if (
        getState().core?.running &&
        s.logLevel !== getState().settings.logLevel &&
        !(await confirmApply())
      )
        return;
      if (settingsRevision !== savedRevision) {
        $('settingsSaveFeedback').textContent =
          'Настройки изменились. Проверьте их и сохраните снова.';
        $('settingsSaveFeedback').className = 'settings-save-feedback error';
        return;
      }
      const restoreLabel = busyLabel(operationButton, 'Сохранение…');
      try {
        const result = await api('/api/settings', {
          method: 'POST',
          body: JSON.stringify(s),
        });
        if (settingsRevision === savedRevision) settingsDirty = false;
        if (result.webListenChanged) {
          const raw = s.webListen;
          let host, port;
          if (raw.startsWith('[')) {
            const i = raw.indexOf(']');
            host = raw.slice(1, i);
            port = raw.slice(i + 2);
          } else {
            const i = raw.lastIndexOf(':');
            host = raw.slice(0, i);
            port = raw.slice(i + 1);
          }
          if (host === '0.0.0.0' || host === '::')
            host = location.hostname.replace(/^\[|\]$/g, '');
          const dest = new URL(location.href);
          dest.hostname = host.includes(':') ? '[' + host + ']' : host;
          dest.port = port;
          const warn = () => {
            $('settingsSaveFeedback').textContent =
              'Адрес сохранён: ' +
              dest.href +
              '. Новые изменения ещё не сохранены. Скопируйте их перед переходом на новый адрес.';
            $('settingsSaveFeedback').className =
              'settings-save-feedback error';
          };
          if (settingsRevision !== savedRevision) {
            warn();
            return;
          }
          toast('Адрес изменён. Открываем панель по новому адресу…');
          setTimeout(() => {
            if (settingsRevision !== savedRevision) {
              warn();
              return;
            }
            location.href = dest.href;
          }, 600);
          return;
        }
        const restarted =
          !!getState().core?.running &&
          s.logLevel !== getState().settings.logLevel;
        await refresh();
        const newer = settingsRevision !== savedRevision;
        $('settingsSaveFeedback').textContent = newer
          ? 'Отправленная версия сохранена. Новые изменения ещё не сохранены.'
          : restarted
            ? 'Настройки сохранены, ядро перезапущено'
            : 'Настройки сохранены';
        $('settingsSaveFeedback').className =
          'settings-save-feedback ' + (newer ? 'error' : 'success');
      } catch (err) {
        $('settingsSaveFeedback').textContent = err.message;
        $('settingsSaveFeedback').className = 'settings-save-feedback error';
      } finally {
        restoreLabel();
      }
    } finally {
      if (operationButton) operationButton.disabled = false;
      settingsSaving = false;
    }
  }

  return Object.freeze({
    save: saveSettings,
    markDirty,
    clearDirty,
    isDirty: () => settingsDirty,
    isSaving: () => settingsSaving,
  });
}
const settingsUI = createSettingsUI({
  $,
  api,
  busyLabel,
  confirmApply,
  confirmPanel,
  getState: () => state,
  refresh,
  toast,
});
