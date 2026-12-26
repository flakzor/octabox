<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/octabox-logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/octabox-logo-light.svg">
    <img alt="Octabox" src="assets/octabox-logo-light.svg" width="268">
  </picture>
</p>

<p align="center">
  Веб-панель управления туннелями на базе <strong>sing-box-extended</strong> для <strong>Keenetic (Entware aarch64)</strong> и <strong>Ubuntu 24.04 (amd64)</strong>.
</p>

---

## Возможности

- **8 протоколов выходов:** VLESS (включая Reality, XHTTP, Encryption, mKCP/Finalmask), Trojan, AnyTLS, TUIC, Hysteria2, Mieru, NaiveProxy и TrustTunnel.
- **Входы и маршрутизация:** управление TUN-интерфейсами (Keenetic) и локальными SOCKS5-входами (Keenetic и Ubuntu), группы выходов (`fallback` / `urltest`) с автоматическим переключением и мониторингом доступности.
- **Подписки и импорт:** импорт/экспорт ссылок профилей, предпросмотр и обновление подписок, очистка устаревших записей.
- **Мониторинг в реальном времени:** активные соединения, клиенты, скорости и трафик по входам, проверка задержки и скорости выходов.
- **Автономный интерфейс:** светлая и тёмная темы, 12 встроенных OFL-шрифтов (без внешних CDN), адаптивная мобильная вёрстка, резервное копирование/восстановление и обновление пакетов из веб-интерфейса.
- **Безопасность:** обязательная установка пароля при первом запуске, `HttpOnly` cookie-сессия (`octabox_session`), ограничение доступа локальной сетью, атомарное журналируемое сохранение конфигов с правами `0600`.

## Установка

Готовые пакеты находятся в разделе **[Releases](https://github.com/flakzor/octabox/releases)**.

### Keenetic (Entware `aarch64-3.10`)

```sh
curl -fsSL https://github.com/flakzor/octabox/releases/download/v1.0.1/octabox_1.0.1_aarch64-3.10.ipk -o /opt/tmp/octabox_1.0.1_aarch64-3.10.ipk
opkg install /opt/tmp/octabox_1.0.1_aarch64-3.10.ipk
```
*(Если на роутере нет `curl`, используйте `wget -O /opt/tmp/octabox_1.0.1_aarch64-3.10.ipk ...`)*

После установки откройте панель в доверенной локальной сети: `http://<ip-роутера>:9090/`

Управление службой:
```sh
/opt/etc/init.d/S99octabox {start|stop|restart|status}
/opt/sbin/octabox -set-password   # сброс пароля по SSH
```

### Ubuntu 24.04 (`amd64`, SOCKS5)

```sh
curl -fsSL https://github.com/flakzor/octabox/releases/download/v1.0.1/octabox_1.0.1_amd64.deb -o /tmp/octabox_1.0.1_amd64.deb
sudo dpkg -i /tmp/octabox_1.0.1_amd64.deb
```

Управление службой (подробнее см. [`docs/ubuntu.md`](docs/ubuntu.md)):
```sh
sudo systemctl {start|stop|restart|status} octabox
sudo /usr/sbin/octabox -set-password
```

## Переход со старых пакетов `sbx-keenetic` / `sbx-panel`

При первой установке **Octabox** на устройство, где ранее стоял `sbx-keenetic` или `sbx-panel`, скрипт установки автоматически:
1. Остановит и отключит автозапуск старой службы (`sbx-keenetic` / `sbx-panel`).
2. Скопирует `settings.json`, `profiles.json`, `password.hash` и `clients.json` в новый каталог (`/opt/etc/octabox/` или `/etc/octabox/`), сохранив старый каталог нетронутым как резервную копию.
3. При первом запуске автоматически обновит стандартные пути ядра/логов на пути `octabox` (пользовательские кастомные пути не затрагиваются).

После проверки работы панели старый пакет можно удалить:
```sh
# Keenetic:
opkg remove sbx-keenetic

# Ubuntu:
sudo apt remove sbx-panel
```

> Дальнейшие обновления Octabox выполняются прямо из веб-интерфейса: **Настройки → Обновление**.

## Структура репозитория

```text
octabox/
├── assets/          # Фирменные SVG-логотипы Octabox (светлая/тёмная темы)
├── cmd/octabox/     # Go-бэкенд, unit/integration-тесты, встроенные web/ и certs/
├── core-patches/    # Патчи ядра sing-box-extended
├── docs/            # Документация (CORE_BUILD.md, ubuntu.md, fallback.md)
├── packaging/       # Упаковка Keenetic IPK (control/, data/) и Ubuntu DEB (ubuntu/)
├── scripts/         # Скрипты сборки (build-web.sh, build-ipk.sh, build-deb.sh, build-both.sh)
└── ui-src/          # Исходные JS-модули веб-интерфейса
```

> Пропатченные исходники ядра `sing-box-extended` + `sing-tun` прилагаются отдельным архивом `octabox-core-source-<версия>.tar.gz` в [Releases](https://github.com/flakzor/octabox/releases) (см. [`docs/CORE_BUILD.md`](docs/CORE_BUILD.md)).

## Сборка и тестирование

```sh
sh scripts/build-web.sh --check   # проверка актуальности cmd/octabox/web/app.js
go vet ./...
go test ./...

# Сборка пакетов (требуются бинарники ядра sing-box-extended):
sh scripts/build-ipk.sh           # Keenetic IPK
sh scripts/build-deb.sh           # Ubuntu DEB
sh scripts/build-both.sh          # оба пакета и SHA256SUMS.txt
```

## Лицензия

См. файл [LICENSE](LICENSE) и лицензии сторонних компонентов в [`packaging/data/opt/share/octabox/`](packaging/data/opt/share/octabox/).
