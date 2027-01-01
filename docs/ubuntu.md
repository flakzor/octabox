# Octabox для Ubuntu 24.04 (`amd64`)

Общий исходный код с Keenetic, отдельный пакет `octabox_<версия>_amd64.deb` для Ubuntu 24.04 (`amd64` / LXC Proxmox). Поддерживаются SOCKS5-входы и все 8 протоколов выходов; управление TUN и системными маршрутами отключено.

## Первая установка

```sh
curl -fsSL https://github.com/flakzor/octabox/releases/download/v1.2.12/octabox_1.2.12_amd64.deb -o /tmp/octabox_1.2.12_amd64.deb
sudo dpkg -i /tmp/octabox_1.2.12_amd64.deb
sudo systemctl status octabox --no-pager
```

По умолчанию панель слушает HTTP на `0.0.0.0:9090`, а SOCKS5 — на `127.0.0.1:1080` (исходящий профиль `direct`).

> **Важно:** первый посетитель может задать пароль. До установки закройте TCP 9090 на недоверенных интерфейсах и сразу откройте `http://<ip-сервера>:9090/` в доверенной сети.

Доступ к панели разрешён из частных (RFC1918/ULA) адресов, а также из подсетей, перечисленных в настройках панели («Разрешённые подсети», CIDR, например `10.64.0.0/16` для VPN). На Keenetic init-скрипт дополнительно привязывает доступ к локальному интерфейсу из файла `lan-interface`: запросы, адресованные не на LAN-интерфейс, отклоняются, если их источник не входит в разрешённые подсети. На Ubuntu привязку к интерфейсу можно включить флагом `-lan-interface <имя>` (например, `-lan-interface eth0`) или слушать конкретный LAN-адрес через «Адрес панели».

Пути на Ubuntu:
- настройки, профили и пароль: `/etc/octabox/`
- журнал: `/var/log/octabox/octabox.log`
- каталог обновления: `/var/lib/octabox-update/`
- служба systemd: `/lib/systemd/system/octabox.service`

## Обновление и удаление

Обновление выполняется через **Настройки → Обновление** — автоматически с GitHub (кнопки проверки и скачивания пакета, SHA-256 сверяется с релизом) или вручную выбором файла `octabox_<версия>_amd64.deb`, а также через `sudo dpkg -i`.
- `sudo apt remove octabox` — удаляет пакет, сохраняя настройки и журналы.
- `sudo apt purge octabox` — удаляет пакет вместе с `/etc/octabox/` и журналами.

## Сборка

```sh
UBUNTU_CORE=/path/to/sing-box-ubuntu-amd64 sh scripts/build-deb.sh
# или оба пакета сразу (Keenetic IPK + Ubuntu DEB):
UBUNTU_CORE=/path/to/sing-box-ubuntu-amd64 sh scripts/build-both.sh
```
