// Password fields get an eye toggle at the right edge: the input is wrapped
// in a relative span and a button flips password/text without submitting.
const passwordEyeSVG =
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>';
const passwordEyeOffSVG =
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/><line x1="1" y1="1" x2="23" y2="23"/></svg>';
function decoratePasswordInputs(root) {
  (root || document)
    .querySelectorAll('input[type="password"]:not([data-eye])')
    .forEach((input) => {
      input.dataset.eye = '1';
      const wrap = document.createElement('span');
      wrap.className = 'password-wrap';
      input.parentNode.insertBefore(wrap, input);
      wrap.appendChild(input);
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'password-eye';
      button.innerHTML = passwordEyeSVG;
      button.setAttribute('aria-label', 'Показать пароль');
      button.setAttribute('aria-pressed', 'false');
      button.addEventListener('click', () => {
        const show = input.type === 'password';
        input.type = show ? 'text' : 'password';
        button.innerHTML = show ? passwordEyeOffSVG : passwordEyeSVG;
        button.setAttribute('aria-pressed', String(show));
        button.setAttribute(
          'aria-label',
          show ? 'Скрыть пароль' : 'Показать пароль',
        );
      });
      wrap.appendChild(button);
    });
}
document.addEventListener('DOMContentLoaded', async () => {
  $('sessionPendingDismiss').onclick = () =>
    stateCoordinator.acknowledgeUncertain();
  initPanelDisplay();
  decoratePasswordInputs(document);
  geoUI.init();
  clientUI.init();
  subscriptionUI.init();
  panelSelectUI.install();
  $('groupsHelp').onclick = () => {
    switchTab('help');
    $('short-groups-help').open = true;
    $('short-groups-help').scrollIntoView({ block: 'center' });
  };
  let settingsTrigger = null;
  document.querySelector('.settings-tiles').onclick = (e) => {
    const button = e.target.closest('[data-settings-open]');
    if (!button) return;
    const key = button.dataset.settingsOpen,
      root = $('settingsDetails'),
      dialog = $('settingsDialog');
    const selectors = {
      geo: '.geo-settings',
      general: '.general-settings',
      web: '.web-settings',
      tls: '.tls-settings',
      password: '#changePasswordForm',
      backup: '.backup-card',
      update: '.update-card',
      uninstall: '#uninstallForm',
    };
    let panel = root.querySelector(selectors[key]);
    if (panel?.tagName !== 'DETAILS') panel = panel?.closest('details');
    if (!panel) return;
    if (key === 'geo') geoUI.refresh();
    settingsTrigger = button;
    $('settingsSaveFeedback').classList.add('hidden');
    root.querySelectorAll(':scope > details').forEach((d) => {
      d.open = d === panel;
      d.classList.toggle('settings-selected', d === panel);
    });
    $('settingsDialogTitle').textContent = button
      .closest('.settings-tile')
      .querySelector('h3').textContent;
    dialog.showModal();
    const target = panel;
    requestAnimationFrame(() => {
      target.scrollIntoView({ block: 'start' });
      $('closeSettingsDetails').focus({ preventScroll: true });
    });
  };
  const closeSettings = async () => {
    if (restoreUI.isApplying()) {
      toast('Дождитесь завершения восстановления', true);
      return;
    }
    if (settingsUI.isSaving()) return;
    if (
      settingsUI.isDirty() &&
      !(await confirmPanel('Закрыть окно и отменить несохранённые изменения?', {
        title: 'Несохранённые настройки',
        accept: 'Отменить изменения',
      }))
    )
      return;
    settingsUI.clearDirty();
    render();
    $('settingsDialog').close();
  };
  $('closeSettingsDetails').onclick = closeSettings;
  $('settingsDialog').addEventListener('cancel', (e) => {
    e.preventDefault();
    closeSettings();
  });
  $('settingsDialog').addEventListener('close', () => {
    if (settingsTrigger?.isConnected) settingsTrigger.focus();
  });
  $('settingsDialog').addEventListener('click', (e) => {
    if (e.target === $('settingsDialog')) closeSettings();
  });

  updateUI.init();
  confirmUI.init();
  document.querySelectorAll('nav button').forEach((b) => {
    if (b.dataset.tab) b.onclick = () => switchTab(b.dataset.tab);
    if (b.dataset.tab === 'diagnostics') {
      b.addEventListener('pointerenter', () => {
        if (liveReady() && !liveRecent(liveCache.log)) logUI.load();
      });
      b.addEventListener('focus', () => {
        if (liveReady() && !liveRecent(liveCache.log)) logUI.load();
      });
    }
  });
  $('bindingRoutes').onclick = (e) => {
    const button = e.target.closest('[data-route-in]');
    if (!button) return;
    const id = button.dataset.routeIn;
    for (const key of [
      'connectionSearch',
      'connectionNetwork',
      'connectionIn',
      'connectionOut',
    ])
      $(key).value = '';
    const select = $('connectionIn');
    if (!Array.from(select.options).some((o) => o.value === id)) {
      const v = inboundUI.fromSettings().find((x) => x.id === id),
        o = document.createElement('option');
      o.value = id;
      o.textContent = (v?.name || id) + ' (нет в текущих данных)';
      select.appendChild(o);
    }
    select.value = id;
    monitorUI.resetPage();
    switchTab('connections');
    monitorDraw();
  };
  $('showAllConnections').onclick = () => switchTab('connections');
  $('statusRefresh').onclick = loadMonitor;
  $('connectionsRefresh').onclick = loadMonitor;
  $('connectionSort').onchange = () => {
    monitorUI.resetPage();
    monitorDraw();
  };
  $('connectionList').onclick = async (e) => {
    const button = e.target.closest('[data-close-connection]');
    if (!button || button.disabled || monitorUI.isCached()) return;
    const id = button.dataset.closeConnection,
      target = monitorUI.getCloseTarget(id);
    if (!target) {
      toast('Обновите список соединений', true);
      return;
    }
    const { host, coreId } = target;
    button.disabled = true;
    try {
      if (
        !(await confirmPanel(
          'Закрыть соединение «' +
            host +
            '»? Передача прервётся; приложение может подключиться снова.',
          { title: 'Закрыть соединение', accept: 'Закрыть', danger: true },
        ))
      )
        return;
      await api('/api/connections/close', {
        method: 'POST',
        body: JSON.stringify({ confirm: true, id, coreId }),
      });
      monitorUI.invalidateSamples();
      await loadMonitor();
      toast('Команда закрытия отправлена');
    } catch (err) {
      toast(err.message, true);
      monitorUI.invalidateSamples();
      await loadMonitor();
    } finally {
      button.disabled = false;
    }
  };
  $('recentConnections').onclick = $('connectionList').onclick;
  $('connectionsCloseAll').onclick = async () => {
    const button = $('connectionsCloseAll');
    if (button.disabled || monitorUI.isCached()) {
      if (monitorUI.isCached()) toast('Дождитесь обновления соединений', true);
      return;
    }
    button.disabled = true;
    try {
      if (
        !(await confirmPanel(
          'Закрыть все соединения ядра, включая не отображённые из-за фильтров? Передачи и воспроизведение прервутся; приложения могут сразу подключиться снова. Сетевая подсистема ядра будет сброшена.',
          {
            title: 'Закрыть все соединения',
            accept: 'Закрыть все',
            danger: true,
          },
        ))
      )
        return;
      await api('/api/connections/close-all', {
        method: 'POST',
        body: JSON.stringify({ confirm: true }),
      });
      monitorUI.invalidateSamples();
      await loadMonitor();
      toast('Команда закрытия соединений выполнена');
    } catch (e) {
      toast(e.message, true);
      monitorUI.invalidateSamples();
      await loadMonitor();
    } finally {
      button.disabled = false;
    }
  };
  for (const id of [
    'connectionSearch',
    'connectionNetwork',
    'connectionIn',
    'connectionOut',
  ])
    $(id).addEventListener(
      id === 'connectionSearch' ? 'input' : 'change',
      () => {
        monitorUI.resetPage();
        monitorDraw();
      },
    );
  $('connectionReset').onclick = () => {
    for (const id of [
      'connectionSearch',
      'connectionNetwork',
      'connectionIn',
      'connectionOut',
    ])
      $(id).value = '';
    monitorUI.resetPage();
    monitorDraw();
  };
  $('connectionPrev').onclick = () => {
    monitorUI.previousPage();
    monitorDraw();
  };
  $('connectionNext').onclick = () => {
    monitorUI.nextPage();
    monitorDraw();
  };
  $('tab-help')
    .querySelectorAll('.jump a')
    .forEach((link) =>
      link.addEventListener('click', (e) => {
        e.preventDefault();
        const id = link.getAttribute('href').slice(1),
          target = document.getElementById(id);
        if (!target) return;
        target.open = true;
        target.scrollIntoView({
          behavior: matchMedia('(prefers-reduced-motion: reduce)').matches
            ? 'auto'
            : 'smooth',
          block: 'start',
        });
        target.querySelector('summary')?.focus();
      }),
    );
  let setupPending = false;
  $('setupForm').onsubmit = async (e) => {
    e.preventDefault();
    if (setupPending) return;
    const password = $('setupPassword').value,
      confirm = $('setupConfirm').value,
      n = new TextEncoder().encode(password).length,
      error = $('setupError');
    error.textContent = '';
    if (n < 8 || n > 72) {
      error.textContent = 'Пароль должен содержать от 8 до 72 байт.';
      return;
    }
    if (password !== confirm) {
      error.textContent = 'Пароли не совпадают.';
      return;
    }
    setupPending = true;
    const started = stateCoordinator.session(),
      controls = [$('setupSubmit'), $('setupPassword'), $('setupConfirm')];
    controls.forEach((c) => (c.disabled = true));
    try {
      try {
        await api('/api/setup', {
          method: 'POST',
          body: JSON.stringify({ password, confirm }),
        });
      } catch (err) {
        if (started !== stateCoordinator.session()) return;
        if (err.message.includes('уже установлен')) {
          showLogin();
          $('loginError').textContent = err.message;
        } else
          error.textContent =
            err.status && err.status < 500
              ? err.message
              : 'Результат установки пароля неизвестен. Проверьте соединение и обновите страницу: если появится вход, используйте заданный пароль.';
        return;
      }
      if (started !== stateCoordinator.session()) return;
      $('setupPassword').value = '';
      $('setupConfirm').value = '';
      try {
        await api('/api/login', {
          method: 'POST',
          body: JSON.stringify({ password }),
        });
      } catch (err) {
        if (started === stateCoordinator.session()) {
          showLogin();
          $('loginError').textContent =
            'Пароль создан. Войдите с новым паролем: ' + err.message;
        } else if (
          err.status === 401 &&
          stateCoordinator.session() === started + 1 &&
          !$('loginForm').classList.contains('hidden')
        )
          $('loginError').textContent =
            'Пароль создан. Войдите с новым паролем: ' + err.message;
        return;
      }
      if (started !== stateCoordinator.session()) return;
    } finally {
      setupPending = false;
      controls.forEach((c) => (c.disabled = false));
    }
    showApp();
    const session = stateCoordinator.session(),
      navigation = navigationRevision;
    try {
      await refresh();
    } catch (err) {
      if (session === stateCoordinator.session()) toast(err.message, true);
      return;
    }
    if (
      session !== stateCoordinator.session() ||
      $('app').classList.contains('hidden')
    )
      return;
    if (navigation === navigationRevision) switchTab('status');
  };
  let loginPending = false,
    logoutPending = false;
  $('loginForm').onsubmit = async (e) => {
    e.preventDefault();
    if (loginPending || logoutPending) return;
    loginPending = true;
    const button = $('loginForm').querySelector('button[type=submit]'),
      started = stateCoordinator.session();
    button.disabled = true;
    $('loginError').textContent = '';
    try {
      await api('/api/login', {
        method: 'POST',
        body: JSON.stringify({ password: $('password').value }),
      });
    } catch (err) {
      if (!$('login').classList.contains('hidden'))
        $('loginError').textContent = err.message;
      return;
    } finally {
      loginPending = false;
      button.disabled = false;
    }
    if (started !== stateCoordinator.session()) return;
    showApp();
    const session = stateCoordinator.session(),
      navigation = navigationRevision;
    try {
      await refresh();
    } catch (err) {
      if (session === stateCoordinator.session()) toast(err.message, true);
      return;
    }
    if (
      session !== stateCoordinator.session() ||
      $('app').classList.contains('hidden')
    )
      return;
    if (navigation === navigationRevision) switchTab('status');
    setTimeout(() => {
      if (
        session === stateCoordinator.session() &&
        liveReady() &&
        !liveRecent(liveCache.log)
      )
        logUI.load();
    }, 1000);
    updateUI.poll();
  };
  const logout = async () => {
    if (logoutPending) return;
    logoutPending = true;
    const session = stateCoordinator.session(),
      controller = new AbortController(),
      buttons = [$('logout'), $('mobileLogout'), $('navLogout')],
      loginButton = $('loginForm').querySelector('button[type=submit]');
    buttons.forEach((b) => (b.disabled = true));
    cancelPendingLogout = () => {
      loginButton.disabled = true;
      controller.abort();
    };
    try {
      await api('/api/logout', {
        method: 'POST',
        body: '{}',
        signal: controller.signal,
      });
      cancelPendingLogout = () => {};
      if (session !== stateCoordinator.session()) return;
      $('password').value = '';
      showLogin();
    } catch (err) {
      if (
        session === stateCoordinator.session() &&
        !$('app').classList.contains('hidden')
      )
        toast(
          'Не удалось подтвердить выход: ' +
            err.message +
            '. Проверьте соединение и повторите.',
          true,
        );
    } finally {
      cancelPendingLogout = () => {};
      logoutPending = false;
      buttons.forEach((b) => (b.disabled = false));
      if (!loginPending) loginButton.disabled = false;
    }
  };
  $('logout').onclick = logout;
  $('mobileLogout').onclick = logout;
  $('navLogout').onclick = logout;
  $('showImport').onclick = importUI.open;
  $('closeImport').onclick = importUI.close;
  $('importModal').onclick = (e) => {
    if (e.target === $('importModal')) $('closeImport').click();
  };
  $('importModal').addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      $('closeImport').click();
    }
  });
  document.querySelectorAll('.profile-filters button').forEach(
    (b) =>
      (b.onclick = () => {
        profileFilter = b.dataset.filter;
        document.querySelectorAll('.profile-filters button').forEach((x) => {
          x.classList.toggle('active', x === b);
          x.setAttribute('aria-pressed', String(x === b));
        });
        render();
      }),
  );
  $('import').onclick = importUI.run;
  for (const id of ['links', 'importName']) {
    const field = $(id);
    field.addEventListener('input', importUI.markEdit);
    field.addEventListener('change', importUI.markEdit);
  }
  $('showAdd').onclick = () => {
    $('addProfileModal').classList.remove('hidden');
    $('newProfileType').focus();
  };
  $('cancelAddProfile').onclick = () =>
    $('addProfileModal').classList.add('hidden');
  $('addProfileModal').onclick = (e) => {
    if (e.target === $('addProfileModal'))
      $('addProfileModal').classList.add('hidden');
  };
  $('addProfileForm').onsubmit = (e) => {
    e.preventDefault();
    const p = newManualProfile($('newProfileType').value);
    $('addProfileModal').classList.add('hidden');
    openEdit(p);
  };
  $('profiles').onclick = (e) => {
    const b = e.target.closest('button[data-act]');
    if (b) profileActions.run(b.dataset.act, b.dataset.id);
  };
  document.addEventListener('click', (e) => {
    const button = e.target.closest('[data-help-open]');
    if (!button) return;
    const root = button.closest('#profileHelpContent') || $('tab-help'),
      target = root.querySelector(
        button.dataset.helpOpen === 'transport'
          ? '.transport-guide'
          : '.common-guide',
      );
    if (!target) return;
    target.open = true;
    target.scrollIntoView({
      behavior: matchMedia('(prefers-reduced-motion: reduce)').matches
        ? 'auto'
        : 'smooth',
      block: 'start',
    });
    target.querySelector('summary')?.focus();
  });
  profileHelpUI.init();
  $('editForm').onsubmit = profileSaveUI.save;
  $('closeEdit').onclick = closeEdit;
  document.addEventListener(
    'invalid',
    (e) => {
      const input = e.target;
      if (input.form && input.matches('input,select,textarea')) {
        e.preventDefault();
        showFieldIssue(input, validationText(input));
        if (input.form.id === 'editForm')
          $('editError').textContent =
            'Проверьте выделенные поля. Изменения не сохранены.';
      }
    },
    true,
  );
  document.addEventListener('input', (e) => {
    if (e.target.form && e.target.form.id !== 'editForm')
      clearFieldIssue(e.target);
  });
  document.addEventListener('change', (e) => {
    if (e.target.form && e.target.form.id !== 'editForm')
      clearFieldIssue(e.target);
  });
  for (const id of ['links', 'editLink'])
    $(id).addEventListener('input', () => resizeLinkField($(id)));
  $('fillProfileButton').onclick = profileFillUI.fill;
  $('clearProfileLink').onclick = () => {
    $('editLink').value = '';
    resizeLinkField($('editLink'));
    $('fillProfileMessage').textContent = '';
    $('fillProfileMessage').className = 'hint';
    profileEditorUI.markLinkEdited();
    $('editLink').focus();
  };
  $('editForm').addEventListener('input', (e) => {
    if (e.target.id === 'editLink') {
      profileEditorUI.markLinkEdited();
      $('fillProfileMessage').textContent = '';
      return;
    }
    profileEditorUI.markFieldEdited();
    clearFieldIssue(e.target);
    $('editError').textContent = '';
    if (profileEditorUI.getDraft())
      updateProfileRisk(profileEditorUI.getDraft());
  });
  $('editForm').addEventListener('change', (e) => {
    if (e.target.id === 'editLink') {
      profileEditorUI.markLinkEdited();
      return;
    }
    profileEditorUI.markFieldEdited();
    clearFieldIssue(e.target);
    $('editError').textContent = '';
    if (profileEditorUI.getDraft())
      updateProfileRisk(profileEditorUI.getDraft());
  });
  $('editModal').onclick = (e) => {
    if (e.target === $('editModal')) closeEdit();
  };
  $('editModal').addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (panelSelectUI.getOpenSelect()) {
        panelSelectUI.getOpenSelect().close(true);
        return;
      }
      e.preventDefault();
      closeEdit();
    } else if (e.key === 'Tab') {
      const nodes = [
        ...$('editModal').querySelectorAll(
          'button:not([disabled]),input:not([disabled]):not([type=hidden]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])',
        ),
      ].filter((x) => x.getClientRects().length && !x.closest('[inert]'));
      if (!nodes.length) return;
      const first = nodes[0],
        last = nodes[nodes.length - 1];
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    }
  });
  groupUI.init();
  $('closeTest').onclick = closeTest;
  $('speedStart').onclick = runSpeedTest;
  $('speedClose').onclick = closeSpeedTest;
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !$('testModal').classList.contains('hidden'))
      closeTest();
    if (e.key === 'Escape' && !$('speedModal').classList.contains('hidden'))
      closeSpeedTest();
  });
  ['settingsForm', 'tlsSettingsForm', 'webSettingsForm'].forEach((id) => {
    const f = $(id);
    f.addEventListener('input', settingsUI.markDirty);
    f.addEventListener('change', settingsUI.markDirty);
    f.onsubmit = settingsUI.save;
  });
  $('uiFont').addEventListener('change', (e) =>
    window.applyUiFont?.(e.target.value),
  );
  let uninstallPending = false;
  $('uninstallForm').onsubmit = async (e) => {
    e.preventDefault();
    if (uninstallPending) return;
    const error = $('uninstallError'),
      confirmText = $('uninstallConfirm').value,
      password = $('uninstallPassword').value,
      session = stateCoordinator.session();
    error.textContent = '';
    if (confirmText !== 'УДАЛИТЬ') {
      error.textContent = 'Введите УДАЛИТЬ для подтверждения.';
      return;
    }
    uninstallPending = true;
    const button = $('uninstallSubmit'),
      controls = [$('uninstallPassword'), $('uninstallConfirm')];
    button.disabled = true;
    try {
      if (
        !(await confirmPanel(
          'Остановить ядро и полностью удалить octabox вместе с профилями, настройками и паролем?',
          { title: 'Полное удаление', accept: 'Удалить', danger: true },
        ))
      )
        return;
      if (session !== stateCoordinator.session()) return;
      if (
        !$('settingsDialog').open ||
        $('uninstallConfirm').value !== confirmText ||
        $('uninstallPassword').value !== password
      ) {
        error.textContent =
          'Данные изменились. Проверьте их и подтвердите удаление заново.';
        return;
      }
      controls.forEach((c) => (c.disabled = true));
      await api('/api/uninstall', {
        method: 'POST',
        body: JSON.stringify({ confirm: confirmText, password }),
      });
      if (
        $('uninstallPassword').value === password &&
        $('uninstallConfirm').value === confirmText
      ) {
        $('uninstallPassword').value = '';
        $('uninstallConfirm').value = '';
      }
      stateCoordinator.transition();
      confirmUI.finish(false);
      sessionViews.suspend();
      if ($('settingsDialog').open) $('settingsDialog').close();
      logUI.stop();
      $('app').classList.add('hidden');
      $('login').classList.add('hidden');
      $('uninstallStatus').classList.remove('hidden');
    } catch (err) {
      if (session === stateCoordinator.session()) {
        const message =
          err.status && err.status < 500
            ? err.message
            : 'Результат удаления неизвестен. Проверьте состояние панели и устройства, прежде чем повторять.';
        if ($('settingsDialog').open) error.textContent = message;
        else toast(message, true);
      }
    } finally {
      uninstallPending = false;
      button.disabled = false;
      controls.forEach((c) => (c.disabled = false));
    }
  };

  let passwordChangePending = false;
  $('changePasswordForm').onsubmit = async (e) => {
    e.preventDefault();
    if (passwordChangePending) return;
    const current = $('currentPassword').value,
      password = $('newPassword').value,
      confirm = $('confirmPassword').value,
      error = $('changePasswordError'),
      n = new TextEncoder().encode(password).length;
    error.textContent = '';
    if (n < 8 || n > 72) {
      error.textContent = 'Новый пароль должен содержать от 8 до 72 байт.';
      return;
    }
    if (password !== confirm) {
      error.textContent = 'Новые пароли не совпадают.';
      return;
    }
    const session = stateCoordinator.session(),
      controls = [
        $('currentPassword'),
        $('newPassword'),
        $('confirmPassword'),
        $('changePasswordSubmit'),
      ];
    passwordChangePending = true;
    controls.forEach((c) => (c.disabled = true));
    try {
      await api('/api/change-password', {
        method: 'POST',
        body: JSON.stringify({ current, password, confirm }),
      });
      if (
        $('currentPassword').value === current &&
        $('newPassword').value === password &&
        $('confirmPassword').value === confirm
      )
        $('changePasswordForm').reset();
      if (session === stateCoordinator.session()) $('password').value = '';
      showLogin();
      $('loginError').textContent = 'Пароль изменён. Войдите с новым паролем.';
    } catch (err) {
      if (session === stateCoordinator.session())
        error.textContent =
          err.status && err.status < 500
            ? err.message
            : 'Результат смены пароля неизвестен. Проверьте соединение и попробуйте войти с новым паролем.';
    } finally {
      passwordChangePending = false;
      controls.forEach((c) => (c.disabled = false));
    }
  };

  inboundUI.init();
  window.addEventListener('beforeunload', (e) => {
    if (
      inboundUI.isDraftDirty() ||
      inboundUI.isEditorDirty() ||
      profileEditorUI.isDirty() ||
      settingsUI.isDirty() ||
      groupUI.isDirty()
    ) {
      e.preventDefault();
      e.returnValue = '';
    }
  });
  $('start').onclick = () => service('start');
  $('stop').onclick = () => service('stop');
  $('restart').onclick = () => service('restart');
  $('apply').onclick = () => service('apply');
  $('logFilter').onchange = logUI.filter;
  $('logSearch').oninput = logUI.filter;
  $('reloadLogs').onclick = logUI.load;
  $('clearLogs').onclick = async () => {
    if (
      !(await confirmPanel(
        'Очистить текущий журнал и все его архивы? Новые записи могут появиться снова.',
        { title: 'Очистка журнала', accept: 'Очистить', danger: true },
      ))
    )
      return;
    const button = $('clearLogs');
    button.disabled = true;
    try {
      await api('/api/logs/clear', { method: 'POST', body: '{}' });
      logUI.clearText();
      $('logFreshness').textContent = 'Обновляем журнал…';
      await logUI.load();
      toast('Журнал очищен');
    } catch (e) {
      toast(e.message, true);
    } finally {
      button.disabled = false;
    }
  };
  $('autoLogs').onchange = logUI.start;
  restoreUI.init();
  $('showConfig').onclick = async () => {
    const b = $('showConfig'),
      box = $('configPreview');
    if (!box.classList.contains('hidden')) {
      box.classList.add('hidden');
      b.textContent = 'Показать итоговый config.json';
      b.setAttribute('aria-expanded', 'false');
      return;
    }
    const session = stateCoordinator.session();
    b.disabled = true;
    try {
      const c = await api('/api/config');
      if (session !== stateCoordinator.session()) return;
      box.textContent = JSON.stringify(c, null, 2);
      box.classList.remove('hidden');
      b.textContent = 'Скрыть итоговый config.json';
      b.setAttribute('aria-expanded', 'true');
    } catch (e) {
      if (session === stateCoordinator.session()) toast(e.message, true);
    } finally {
      if (session === stateCoordinator.session()) b.disabled = false;
    }
  };
  // Fetch the first live snapshot alongside state; never reuse a slow/stale result.
  const started = performance.now(),
    initialController = new AbortController(),
    initialTimeout = setTimeout(() => initialController.abort(), 2000);
  const initialMonitor = fetch('/api/connections-status', {
    cache: 'no-store',
    signal: initialController.signal,
  })
    .then(async (r) => (r.ok ? { data: await r.json(), started } : null))
    .catch(() => null)
    .finally(() => clearTimeout(initialTimeout));
  const bootstrapSession = stateCoordinator.session();
  try {
    const snapshot = await api('/api/state');
    if (bootstrapSession !== stateCoordinator.session()) return;
    state = snapshot;
    showApp();
    const session = stateCoordinator.session();
    render();
    warmLive();
    switchTab('status', initialMonitor);
    setTimeout(() => {
      if (
        session === stateCoordinator.session() &&
        liveReady() &&
        !liveRecent(liveCache.log)
      )
        logUI.load();
    }, 1000);
    updateUI.poll();
  } catch (e) {
    if (
      bootstrapSession !== stateCoordinator.session() &&
      !(
        e.status === 401 &&
        stateCoordinator.session() === bootstrapSession + 1 &&
        !$('loginForm').classList.contains('hidden')
      )
    )
      return;
    const session = stateCoordinator.session();
    try {
      const status = await api('/api/setup-status');
      if (session !== stateCoordinator.session()) return;
      if (status.platform === 'ubuntu') configureUbuntuUI();
      if (status.needsSetup) showSetup();
      else showLogin();
    } catch (err) {
      if (session !== stateCoordinator.session()) return;
      showLogin();
      $('loginError').textContent =
        'Не удалось проверить состояние панели: ' + err.message;
    }
  }
});
