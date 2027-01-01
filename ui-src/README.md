# Web UI source

`app.js`, `app-main.js`, `app-init.js` and `app-tail.js` hold the main application. `app-settings.js` owns the settings dirty revision and save lifecycle with explicit services and live state. `app-tail.js` owns the display-order editor (profiles, inbounds, groups, subscriptions and the status-page routes, whose saved order spans all inbounds while only enabled rows are shown) and connection display state with private sorting sessions and live dependencies. `session-views.js` suspends body-level editors while login is displayed, preserving their draft state. `state-coordinator.js` owns refresh ordering, session-scoped mutation tracking and reconciliation after older requests; and `live-runtime.js` owns the live generation and bounded cache behind a fixed-key facade. `confirm.js` owns the confirmation lifecycle, inert and focus restoration. `import.js` owns the import session, single-flight guard and preview/confirmation lifecycle. `restore.js` owns backup file validation, confirmation and restore lifecycle. `service.js` owns the in-flight service-action guard and receives current state and services explicitly. `probe.js` owns connectivity and speed-test state and receives services and live panel state explicitly. `panel-select.js` owns the open styled-select menu and exposes installation plus a live getter. `dom-sync.js` provides shared in-place DOM reconciliation to the monitor and clients with an explicit setHTML dependency. `monitor.js` owns the status and connections monitor state in an instance and receives application services and live state through explicit dependencies. `profile-editor.js` owns the editor draft, revision, dirty flags and pattern generation inside a factory; it receives application services and current state explicitly, and still provides some shared helpers. `profile-help.js` owns the protocol-help modal focus and inert state. `profile-actions.js` owns the per-profile action busy state. `profile-save.js` owns the save-in-flight guard, and accesses the editor draft through live getters. `profile-fill.js` handles preview-only link parsing with explicit draft and revision accessors. `inbounds.js` owns the entry editor and its runtime status in a factory with private state, explicit panel services and the shared live cache. `logs.js` owns the diagnostic view state and uses the shared live cache. `update.js` owns the update workflow state and uses explicit panel dependencies. `groups.js` has a factory with private editor and request state, explicit panel dependencies, and getters for changing state. The clients, country-database settings,
and subscription sections each have a separate factory with private state and
explicit panel-service dependencies. State getters avoid stale panel snapshots.
Factories use standard browser globals such as `document` and `window`.
This remains a partial separation within a single-script application, not a
conversion to ES modules or Svelte.

Edit the source files and run `sh build-web.sh`. The generated `web/app.js` is
distributed because Go embeds it and the browser loads it as one script. Do not
edit `web/app.js` directly. `sh build-web.sh --check` and `go test -run
TestWebBundleMatchesSources` detect an out-of-date bundle. IPK and DEB scripts
regenerate it automatically; for direct `go build`, run `sh build-web.sh`
first. No Node/npm is required for the build.

JavaScript sources are formatted with Prettier (pinned in the root
`package.json`, style in `.prettierrc.json`): run `npm ci && npm run format`
after editing `ui-src/` or `cmd/octabox/web/theme.js`, before committing.
CI fails unformatted sources; CSS/HTML are intentionally not formatted.

Предпросмотр итогового config.json очищается при переходе к авторизации; ответы предыдущего сеанса игнорируются. Черновики настроек при этом не очищаются.

Вход и выход ограничены одним незавершённым запросом каждого типа в текущей вкладке. Ошибка связи при выходе явно сообщается; серверный результат при разрыве связи может быть неизвестен.

Блокировка формы входа охватывает только запрос авторизации; последующее обновление состояния не должно препятствовать повторному входу после смены сеанса. Продолжение старого входа не переключает страницу нового сеанса; выбор вкладки во время обновления сохраняется.

Первичная установка пароля защищена от повторной отправки и изменения полей во время запроса. Устаревшие ответы не запускают вход в новом сеансе; при разрыве связи результат установки считается неизвестным.

Первоначальное состояние и проверка необходимости установки привязаны к сеансу: поздний ответ не заменяет текущий экран. При переходе к авторизации прерывается ожидание ответа старого выхода в браузере; пока оно не завершилось, повторный вход не отправляется, чтобы поздний Set-Cookie не удалил новую сессию. Серверное действие отменой запроса не откатывается. Смена пароля и удаление защищены от повторной отправки; подтверждение удаления проверяется повторно перед запросом, а при неизвестном результате выводится предупреждение.

Удаление клиента не применяет запоздалый ответ к новому сеансу. После успешного запроса список перечитывается с сервера, а не очищается локально: активный клиент мог появиться снова.

Исторические UI-тесты (169 файлов ui_*.cjs) в репозиторий не входят и хранятся отдельно; перед test.42 их полный набор был повторно запущен по текущим экранам и приватным интерфейсам — интерфейс и API по сравнению с test.41 при этом не менялись.
