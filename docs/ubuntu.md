# Octabox для Ubuntu 24.04 (`amd64`)

Общий исходный код с Keenetic, отдельный пакет `octabox_<версия>_amd64.deb` для Ubuntu 24.04 (`amd64` / LXC Proxmox). Поддерживаются SOCKS5-входы и все 8 протоколов выходов; управление TUN и системными маршрутами отключено.

## Первая установка

```sh
curl -fsSL https://github.com/flakzor/octabox/releases/download/v1.0.2/octabox_1.0.2_amd64.deb -o /tmp/octabox_1.0.2_amd64.deb
sudo dpkg -i /tmp/octabox_1.0.2_amd64.deb
sudo systemctl status octabox --no-pager
```

По умолчанию панель слушает HTTP на `0.0.0.0:9090`, а SOCKS5 — на `127.0.0.1:1080` (исходящий профиль `direct`).

> **Важно:** первый посетитель может задать пароль. До установки закройте TCP 9090 на недоверенных интерфейсах и сразу откройте `http://<ip-сервера>:9090/` в доверенной сети.

Пути на Ubuntu:
- настройки, профили и пароль: `/etc/octabox/`
- журнал: `/var/log/octabox/octabox.log`
- каталог обновления: `/var/lib/octabox-update/`
- служба systemd: `/lib/systemd/system/octabox.service`

## Переход со старого `sbx-panel`

При установке `octabox` скрипт `preinst`/`postinst` автоматически остановит и отключит `sbx-panel.service` и скопирует настройки, профили и пароль из `/etc/sbx-panel/` в `/etc/octabox/` (старый каталог сохранится нетронутым). После проверки удалите старый пакет:
```sh
sudo apt remove sbx-panel
```

## Обновление и удаление

Обновление выполняется через **Настройки → Обновление** (выбор `octabox_<версия>_amd64.deb`) или через `sudo dpkg -i`.
- `sudo apt remove octabox` — удаляет пакет, сохраняя настройки и журналы.
- `sudo apt purge octabox` — удаляет пакет вместе с `/etc/octabox/` и журналами.

## Сборка

```sh
UBUNTU_CORE=/path/to/sing-box-ubuntu-amd64 sh scripts/build-deb.sh
# или оба пакета сразу (Keenetic IPK + Ubuntu DEB):
UBUNTU_CORE=/path/to/sing-box-ubuntu-amd64 sh scripts/build-both.sh
```
