// Update workflow owns its polling and upload state; services are explicit.
function createUpdateUI({
  $,
  api,
  confirmPanel,
  getPlatform,
  getVersion,
  hasDirtyChanges,
  refresh,
  showLogin,
  toast,
}) {
  const updateReloadKey = 'sbx-update-reload-pending';
  function updateReloadMarker() {
    try {
      return sessionStorage.getItem(updateReloadKey) || '';
    } catch (e) {
      return '';
    }
  }
  function setUpdateReloadMarker(value) {
    try {
      if (value) sessionStorage.setItem(updateReloadKey, value);
      else sessionStorage.removeItem(updateReloadKey);
    } catch (e) {}
  }
  function reloadAfterUpdate() {
    if (updateReloadMarker() !== 'pending') return false;
    setUpdateReloadMarker('reloaded');
    location.reload();
    return true;
  }
  let preparedUpdate = null,
    updateBusy = false,
    updateUploading = false,
    updateInstalling = false,
    updatePollTimer = null,
    updatePollRequest = null,
    updatePollEpoch = 0,
    githubUpdate = null,
    preparedSource = 'file';
  function stopUpdatePoll() {
    clearTimeout(updatePollTimer);
    updatePollTimer = null;
    updatePollEpoch++;
    updatePollRequest = null;
  }
  function scheduleUpdatePoll() {
    if (updatePollTimer === null)
      updatePollTimer = setTimeout(() => {
        updatePollTimer = null;
        pollUpdate();
      }, 3000);
  }
  function showUpdateResult(status) {
    const messages = {
      starting: 'Установка запускается…',
      installing:
        (getPlatform() === 'ubuntu' ? 'Dpkg' : 'Opkg') +
        ' устанавливает пакет. Панель может временно отключиться.',
      succeeded:
        (getPlatform() === 'ubuntu' ? 'Dpkg' : 'Opkg') +
        ' сообщил об успешном завершении. Проверьте установленную и запущенную версию панели.',
      failed:
        (getPlatform() === 'ubuntu' ? 'Dpkg' : 'Opkg') +
        ' сообщил об ошибке. Проверьте журнал установки по SSH.',
      none: '',
    };
    if (messages[status] !== undefined)
      $('updateProgress').textContent = messages[status];
  }
  async function pollUpdate() {
    if ((updateUploading || preparedUpdate) && !updateInstalling) return;
    if (updatePollRequest) return updatePollRequest;
    clearTimeout(updatePollTimer);
    updatePollTimer = null;
    const epoch = updatePollEpoch;
    const run = async () => {
      let data;
      try {
        const controller = new AbortController(),
          timeout = setTimeout(() => controller.abort(), 8000);
        let r;
        try {
          r = await fetch('/api/update/status', {
            cache: 'no-store',
            signal: controller.signal,
          });
        } finally {
          clearTimeout(timeout);
        }
        if (epoch !== updatePollEpoch) return;
        if (r.status === 401) {
          if (updateInstalling && reloadAfterUpdate()) return;
          stopUpdatePoll();
          updateBusy = false;
          updateInstalling = false;
          preparedUpdate = null;
          $('updatePrepared').classList.add('hidden');
          showLogin();
          $('loginError').textContent =
            'Панель перезапущена. Войдите снова для проверки состояния обновления.';
          return;
        }
        if (!r.ok) throw new Error('HTTP ' + r.status);
        data = await r.json();
        if (
          !['starting', 'installing', 'succeeded', 'failed', 'none'].includes(
            data.status,
          )
        )
          throw new Error('неизвестное состояние');
      } catch (e) {
        if (epoch === updatePollEpoch) {
          $('updateProgress').textContent = updateInstalling
            ? 'Ожидаем ответ панели. Повторяем проверку состояния обновления…'
            : 'Не удалось получить состояние обновления. Повторяем запрос…';
          scheduleUpdatePoll();
        }
        return;
      }
      if (epoch !== updatePollEpoch) return;
      if (
        updateReloadMarker() === 'uncertain' &&
        ['succeeded', 'failed', 'none'].includes(data.status)
      ) {
        setUpdateReloadMarker('');
        updateBusy = false;
        updateInstalling = false;
        $('installUpdate').disabled = false;
        $('uploadUpdate').disabled = !$('updateFile').files.length;
        $('updateProgress').textContent =
          'Не удалось подтвердить запуск установки: показанное состояние может относиться к предыдущему обновлению. Проверьте установленную версию и журнал.';
        return;
      }
      if (
        updateReloadMarker() === 'uncertain' &&
        ['starting', 'installing'].includes(data.status)
      )
        setUpdateReloadMarker('pending');
      showUpdateResult(data.status);
      if (['starting', 'installing'].includes(data.status)) {
        updateBusy = true;
        updateInstalling = true;
        $('installUpdate').disabled = true;
        $('uploadUpdate').disabled = true;
        scheduleUpdatePoll();
        return;
      }
      if (
        data.status === 'succeeded' &&
        updateInstalling &&
        reloadAfterUpdate()
      )
        return;
      if (data.status === 'failed') {
        if (updateReloadMarker() === 'reloaded')
          toast(
            'Установка завершилась ошибкой. Проверьте журнал обновления в настройках.',
            true,
          );
        setUpdateReloadMarker('');
      }
      updateBusy = false;
      updateInstalling = false;
      $('installUpdate').disabled = false;
      $('uploadUpdate').disabled = !$('updateFile').files.length;
      if (data.status === 'succeeded') {
        if (updateReloadMarker() === 'reloaded')
          toast(
            'Установка завершена. Проверьте установленную и запущенную версию в настройках.',
          );
        setUpdateReloadMarker('');
        preparedUpdate = null;
        $('updatePrepared').classList.add('hidden');
        try {
          await refresh();
        } catch (e) {
          $('updateError').textContent =
            'Статус установки получен, но не удалось обновить сведения о версии. Проверьте статус панели позже.';
        }
      }
    };
    const request = run();
    updatePollRequest = request;
    try {
      return await request;
    } finally {
      if (epoch === updatePollEpoch && updatePollRequest === request)
        updatePollRequest = null;
    }
  }
  function uploadUpdateFile(file) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/update/upload');
      xhr.setRequestHeader('Content-Type', 'application/octet-stream');
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable)
          $('updateProgress').textContent =
            `Загрузка: ${Math.floor((e.loaded / e.total) * 100)}%`;
      };
      xhr.onerror = () => reject(new Error('Не удалось загрузить файл'));
      xhr.onabort = () => reject(new Error('Загрузка прервана'));
      xhr.onload = () => {
        let data = {};
        try {
          data = JSON.parse(xhr.responseText);
        } catch (e) {}
        if (xhr.status === 401) showLogin();
        if (xhr.status < 200 || xhr.status >= 300)
          reject(new Error(data.error || `HTTP ${xhr.status}`));
        else resolve(data);
      };
      xhr.send(file);
    });
  }
  function downloadGitHubUpdateFile() {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('POST', '/api/update/github');
      xhr.setRequestHeader('Content-Type', 'application/json');
      xhr.onprogress = (e) => {
        if (e.lengthComputable)
          $('updateProgress').textContent =
            `Скачивание с GitHub: ${Math.floor((e.loaded / e.total) * 100)}%`;
      };
      xhr.onerror = () =>
        reject(new Error('Не удалось скачать пакет с GitHub'));
      xhr.onabort = () => reject(new Error('Скачивание прервано'));
      xhr.onload = () => {
        let data = {};
        try {
          data = JSON.parse(xhr.responseText);
        } catch (e) {}
        if (xhr.status === 401) showLogin();
        if (xhr.status < 200 || xhr.status >= 300)
          reject(new Error(data.error || `HTTP ${xhr.status}`));
        else resolve(data);
      };
      xhr.send('{}');
    });
  }
  function setupUpdateUI() {
    $('updateFile').onchange = () => {
      $('allowDowngrade').checked = false;
      const f = $('updateFile').files[0];
      $('updateFileName').textContent = f?.name || 'Файл не выбран';
      $('uploadUpdate').disabled = !f;
      preparedUpdate = null;
      $('updatePrepared').classList.add('hidden');
      $('updateError').textContent = '';
    };
    $('uploadUpdate').onclick = async () => {
      if (updateBusy) return;
      const f = $('updateFile').files[0];
      if (!f) return;
      if (f.size > 100 * 1024 * 1024) {
        $('updateError').textContent = 'Файл больше 100 МиБ';
        return;
      }
      updateBusy = true;
      updateUploading = true;
      stopUpdatePoll();
      $('uploadUpdate').disabled = true;
      $('updateError').textContent = '';
      $('updatePrepared').classList.add('hidden');
      try {
        preparedUpdate = await uploadUpdateFile(f);
        preparedSource = 'file';
        $('updateDetails').textContent =
          `Текущая версия панели: ${getVersion() || 'неизвестна'} · Пакет: octabox ${preparedUpdate.version} · ${preparedUpdate.architecture} · ${(preparedUpdate.size / 1048576).toFixed(1)} МиБ · SHA-256: ${preparedUpdate.sha256}`;
        $('updateProgress').textContent =
          'Пакет загружен и проверен по формату. Подлинность не подтверждена.';
        $('updatePrepared').classList.remove('hidden');
      } catch (e) {
        $('updateError').textContent = e.message;
        $('updateProgress').textContent = '';
      } finally {
        updateBusy = false;
        updateUploading = false;
        $('uploadUpdate').disabled = false;
      }
    };
    $('installUpdate').onclick = async () => {
      if (updateBusy || !preparedUpdate) return;
      const allowDowngrade =
        getPlatform() !== 'ubuntu' && $('allowDowngrade').checked;
      const expected = $('updateExpectedHash').value.trim().toLowerCase(),
        password = $('updatePassword').value;
      if (expected && !/^[a-f0-9]{64}$/.test(expected)) {
        $('updateError').textContent =
          'SHA-256 должен содержать 64 шестнадцатеричных символа.';
        return;
      }
      if (expected && expected !== preparedUpdate.sha256) {
        $('updateError').textContent =
          'SHA-256 не совпадает: установка отменена.';
        return;
      }
      if (!password) {
        $('updateError').textContent = 'Введите пароль панели';
        return;
      }
      if (hasDirtyChanges()) {
        $('updateError').textContent =
          'Сначала сохраните или отмените несохранённые изменения.';
        return;
      }
      const message = allowDowngrade
        ? 'Разрешить установку более старой версии ' +
          preparedUpdate.version +
          '? Сначала скачайте резервную копию и подготовьте восстановление по SSH. Старый пакет может не поддерживать текущие настройки и содержать уязвимости; данные могут быть потеряны. Пакет выполнит скрипты от root, служба и соединения прервутся.'
        : 'Установить ' +
          (preparedSource === 'github'
            ? 'скачанный с GitHub '
            : 'загруженный ') +
          (getPlatform() === 'ubuntu' ? 'DEB' : 'IPK') +
          '? Пакет выполнит скрипты от root. Панель и ядро остановятся, соединения прервутся; настройки сторонних программ не изменятся. Несохранённые изменения в открытой панели могут быть потеряны при автоматическом обновлении страницы.';
      if (
        !(await confirmPanel(message, {
          title: allowDowngrade
            ? 'Установка старой версии'
            : 'Обновление панели',
          accept: allowDowngrade ? 'Разрешить и установить' : 'Установить',
          danger: true,
        }))
      )
        return;
      stopUpdatePoll();
      updateInstalling = true;
      updateBusy = true;
      $('installUpdate').disabled = true;
      $('uploadUpdate').disabled = true;
      $('updateError').textContent = '';
      setUpdateReloadMarker('uncertain');
      try {
        await api('/api/update/install', {
          method: 'POST',
          body: JSON.stringify({
            confirm: true,
            password,
            sha256: preparedUpdate.sha256,
            allowDowngrade,
            confirmDowngrade: allowDowngrade,
          }),
        });
        $('updatePassword').value = '';
        setUpdateReloadMarker('pending');
        showUpdateResult('starting');
        scheduleUpdatePoll();
      } catch (e) {
        $('updatePassword').value = '';
        if (e.status || e.message === 'unauthorized') {
          setUpdateReloadMarker('');
          $('updateError').textContent = e.message;
          updateBusy = false;
          updateInstalling = false;
          $('installUpdate').disabled = false;
          $('uploadUpdate').disabled = false;
        } else {
          $('updateProgress').textContent =
            'Ответ на запуск не получен. Проверяем состояние установки…';
          scheduleUpdatePoll();
        }
      }
    };
    $('checkGitHubUpdate').onclick = async () => {
      if (updateBusy) return;
      updateBusy = true;
      const btn = $('checkGitHubUpdate');
      btn.disabled = true;
      $('updateError').textContent = '';
      try {
        githubUpdate = await api('/api/update/github/status?refresh=1');
        const info = $('githubUpdateInfo');
        if (!githubUpdate.assetAvailable) {
          info.textContent = `В последнем релизе (${githubUpdate.latestVersion}) нет пакета для этой платформы.`;
          $('downloadGitHubUpdate').classList.add('hidden');
        } else if (githubUpdate.updateAvailable) {
          const size = githubUpdate.assetSize
            ? ` · ${(githubUpdate.assetSize / 1048576).toFixed(1)} МиБ`
            : '';
          info.textContent = `Доступна версия ${githubUpdate.latestVersion} (текущая ${getVersion() || githubUpdate.currentVersion}) · ${githubUpdate.assetName}${size}`;
          $('downloadGitHubUpdate').classList.remove('hidden');
        } else {
          info.textContent = `Установлена актуальная версия ${getVersion() || githubUpdate.currentVersion}.`;
          $('downloadGitHubUpdate').classList.add('hidden');
        }
      } catch (e) {
        $('updateError').textContent = e.message;
        githubUpdate = null;
        $('downloadGitHubUpdate').classList.add('hidden');
      } finally {
        updateBusy = false;
        btn.disabled = false;
      }
    };
    $('downloadGitHubUpdate').onclick = async () => {
      if (updateBusy || !githubUpdate?.updateAvailable) return;
      updateBusy = true;
      updateUploading = true;
      stopUpdatePoll();
      const btn = $('downloadGitHubUpdate');
      btn.disabled = true;
      $('checkGitHubUpdate').disabled = true;
      $('updateError').textContent = '';
      $('updatePrepared').classList.add('hidden');
      $('githubUpdateInfo').textContent = 'Скачиваем пакет с GitHub…';
      $('updateProgress').textContent = 'Скачивание с GitHub…';
      try {
        preparedUpdate = await downloadGitHubUpdateFile();
        preparedSource = 'github';
        $('updateDetails').textContent =
          `Текущая версия панели: ${getVersion() || 'неизвестна'} · Пакет с GitHub: octabox ${preparedUpdate.version} · ${preparedUpdate.architecture} · ${(preparedUpdate.size / 1048576).toFixed(1)} МиБ · SHA-256: ${preparedUpdate.sha256}`;
        $('updateProgress').textContent =
          'Пакет скачан с GitHub и сверен по SHA256SUMS.txt из релиза.';
        $('updatePrepared').classList.remove('hidden');
        $('githubUpdateInfo').textContent =
          `Пакет версии ${preparedUpdate.version} готов к установке ниже.`;
      } catch (e) {
        $('updateError').textContent = e.message;
        $('updateProgress').textContent = '';
        $('githubUpdateInfo').textContent =
          'Не удалось скачать пакет с GitHub. Проверьте сеть и попробуйте ещё раз.';
      } finally {
        updateBusy = false;
        updateUploading = false;
        btn.disabled = false;
        $('checkGitHubUpdate').disabled = false;
      }
    };
    $('tab-settings')
      .querySelector('.update-card')
      .addEventListener('toggle', (e) => {
        if (e.target.open) pollUpdate();
      });
  }

  return Object.freeze({ init: setupUpdateUI, poll: pollUpdate });
}
const updateUI = createUpdateUI({
  $,
  api,
  confirmPanel,
  getPlatform: () => state.platform,
  getVersion: () => state.version,
  hasDirtyChanges: () =>
    inboundUI.isDraftDirty() ||
    inboundUI.isEditorDirty() ||
    profileEditorUI.isDirty() ||
    settingsUI.isDirty() ||
    groupUI.isDirty(),
  refresh,
  showLogin,
  toast,
});
