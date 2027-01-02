# Патчи ядра Octabox

Исходники `sing-box-extended` не хранятся в этом репозитории целиком.
Вместо замороженного архива (релиз v1.0.0) кандидатное ядро собирается
из pristine upstream `SagerNet/sing-box` по тегу плюс стек патчей из
этого каталога. Сборку выполняет `scripts/prepare-core-sources.sh`
(вызывается из `.github/workflows/build-core.yml`), детали процесса —
в `docs/CORE_BUILD.md`.

Порядок применения (все патчи — к дереву sing-box, кроме sing-tun):

1. **`extended-<upstream>.patch`** — перебазированный на указанный
   upstream патчсет форка `vomw/sing-box-extended` (extended 2.7.5).
   Сгенерирован против pristine-тега upstream; из диффа исключены
   `docs/`, `examples/`, `test/`, `clients/`, `.github/`, `go.sum`
   (го-сумма пересобирается `go mod tidy` при подготовке) и прочие
   не входящие в сборку файлы. При перебазировании на новую базу
   upstream осознанно отброшены extended-архитектура менеджеров
   (provider/manager API — панель их не использует, сохранена
   архитектура upstream 1.14.13) и started-wait'ы роутера;
   портированы fallback-break в `resolveOutbound` и
   `OverrideGateway` в `route/route.go`. Интерфейсы
   `adapter.Provider`/`ProviderManager` сохранены (на них ссылаются
   group-outbound'ы, route references и clash API), но менеджер —
   inert stub (`adapter/provider/manager.go`): провайдеры в сборке
   не создаются, `Providers()` всегда пуст. Добавленный extended'ом
   метод `Remove` в `adapter.OutboundManager` убран из интерфейса
   под upstream-менеджер 1.14.13 (вызывающих нет); осиротевший
   `service/profiler` удалён вместе с тегом `with_profiler`.
2. **`version-marker.patch`** — строка `SBX-TUN-START-DOWN-EXCL-V1`
   в выводе `sing-box version`: runtime-доказательство, что
   start-down патч sing-tun вкомпилирован. На него опирается
   verify-шаг в build-core.
3. **`local-stats-experimental.patch`** — локальная статистика SOCKS
   (см. ниже).
4. **`sing-tun-startdown.patch`** — применяется отдельно к
   `sagernet/sing-tun` по коммиту из `go.mod` upstream-версии
   (для 1.14.13 это `f1802ede657b`); дерево sing-tun кладётся в
   `third_party/sing-tun`, в `go.mod` sing-box добавляется replace.

Инварианты (проверяет `prepare-core-sources.sh` и build-core):

- Интерфейс TUN создаётся **DOWN**: sing-tun не вызывает
  `LinkSetUp`. Подъём/опускание IFF_UP принадлежит панели
  (`tun_guard_link_linux.go`, netlink) после проб outbound.
- `sing-box version` содержит маркер `SBX-TUN-START-DOWN-EXCL-V1`
  и `-localstats-` в строке версии.
- Теги сборки содержат `with_clash_api` и `with_v2ray_api`
  (панель ходит в clash API и в локал-статс сокет).

## Локальная статистика SOCKS

Патч добавляет в `experimental/v2rayapi` read-only HTTP-endpoint
через Unix socket (панель создаёт каталог с правами 0700, сокет —
0600; ошибка открытия сокета не останавливает ядро; обычный gRPC
API не изменён). Каталог не изолирует другие процессы того же
пользователя или root.

`local_stats_test.go.txt` нужно скопировать как
`experimental/v2rayapi/local_stats_test.go` для unit-тестов.
`test_localstats.py` и `test_udp.py` — эмуляторные end-to-end тесты,
требуют настройки пути к ARM64 ядру.

Проверены (на исходной базе 1.14.9): TCP и UDP SOCKS трафик в обе
стороны, разделение входов, сброс после перезапуска, отказ сокета
и возврат панели к старому ядру, Go race/vet, UI и offline
opkg upgrade/downgrade. Физический роутер на тот момент не
проверялся. Каталог временной конфигурации удаляется при
нормальном завершении ядра; после аварийного завершения процесса
панели он может остаться до очистки временных файлов системы.
