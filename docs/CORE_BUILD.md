# Ядро sing-box-extended: сборка, обновление, promotion

В пакетах Octabox (`octabox_*_aarch64-3.10.ipk`,
`octabox_*_amd64.deb`) включены бинарники `sing-box-extended`.

## Продакшн-ядро и кандидат

- **Продакшн** — то, что реально кладётся в релизы панели. На main
  это по-прежнему `1.14.9-extended-2.7.5-mieru3.41-localstats-upstream-sniff`,
  собранное из замороженного архива исходников
  (`octabox-core-source-1.0.0.tar.gz` в релизе v1.0.0).
  На этой тестовой ветке пины уже переведены на кандидат (см. ниже):
  ветка собирает тестовые пакеты (workflow `test-build.yml`,
  артефакты прогона, без публикации) для smoke-теста на железе.
  В main это попадёт только отдельным promotion после успешной
  проверки. Ожидаемые SHA-256 (пины в `release.yml`,
  `scripts/build-ipk.sh`):
  - ARM64: `9c4d7c758041031d7312e586be06c27c21ac7b30e7015eea2da52eeb3ba92bdb`
  - AMD64: `696daca7410fcfd3875c21ae7b6c47e766cdec8dd4d456a8ec9d318a55dc56fb`
- **Кандидат** — собирается workflow `build-core.yml` из pristine
  upstream по тегу плюс патчстек из `core-patches/` (скрипт
  `scripts/prepare-core-sources.sh`). Кандидат **не попадает** в
  релизы панели, пока его хэши не запинены в `release.yml`
  (promotion, см. ниже): release при несовпадении пинов берёт
  ядра из последнего успешного build-core, при совпадении —
  из предыдущего релиза панели. Текущий кандидат:
  sing-box `v1.14.13` (коммит `e154af25aba0511eb2d8efd89178c5e2ed619007`)
  + extended 2.7.5 (rebase) + mieru 3.41.
  Первая зелёная кандидатная сборка — прогон build-core
  `53278720823` (обе архитектуры, verify-шаг по маркерам и тегам
  пройден). SHA-256 тех бинарей: AMD64
  `696daca7410fcfd3875c21ae7b6c47e766cdec8dd4d456a8ec9d318a55dc56fb`,
  ARM64 `9c4d7c758041031d7312e586be06c27c21ac7b30e7015eea2da52eeb3ba92bdb`.
  Сборка воспроизводима: повторный прогон с теми же входами даёт
  те же хэши (`-buildvcs=false`). Это ещё не продакшн: перед
  promotion нужен smoke-тест на железе (см. ниже).

## Кандидатная сборка

Триггер: push, затрагивающий `build-core.yml`, `core-patches/**` или
`scripts/prepare-core-sources.sh`, либо ручной `workflow_dispatch`.

`prepare-core-sources.sh` клонирует `SagerNet/sing-box@$SINGBOX_TAG`,
кладёт рядом `sagernet/sing-tun@$SINGTUN_COMMIT` (коммит — из
`go.mod` upstream-тега, псевдоверсия → суффикс коммита), применяет
патчи в порядке `core-patches/README.md`, добавляет replace на
sing-tun, делает `go get mieru@$MIERU_VERSION` и `go mod tidy`.
AMD64 собирается clang-22/lld-22, ARM64 — zig 0.15.1 musl
(`-static`, запинен SHA-256). Оба бинаря — с `-buildvcs=false`
(иначе в бинарь вшивается хэш коммита, и SHA-256 плавает).

Теги сборки (`CORE_TAGS` в build-core.yml) урезаны до того, что
реально эмитит панель: `with_gvisor` (stack TUN), `with_quic`
(hysteria2/tuic), `with_utls` (фингерпринты), `with_clash_api`,
`with_v2ray_api` (локал-статс сокет), `with_trusttunnel`,
`with_naive_outbound` (+`with_musl` только на ARM64). Остальные
протоколы/сервисы extended (wireguard, tailscale, openvpn,
openconnect, masque, mtproxy, sudoku, call, cloudflared, usbip,
dhcp, acme, manager, admin_panel, profiler, ccm, ocm — ccm/ocm
upstream сам вывел в стабы в 1.14.10) в сборку не входят; панель
их никогда не конфигурирует. Amd64-job сверяет список тегов
в `sing-box version`: обязательные присутствуют, сброшенные —
отсутствуют.

Локальная проверка без Go (только что патчи применяются и
инварианты на месте):

```sh
SKIP_GO_MOD=1 CORE_DEST=third_party-ground sh scripts/prepare-core-sources.sh
rm -rf third_party-ground
```

## Обновление кандидата

### Bump mieru

1. В `build-core.yml`: `MIERU_VERSION` (+ суффиксы имён артефактов
   `sing-box-<arch>-mieruX.Y` в этом файле и в fallback-пути
   `release.yml`, если минор меняется).
2. Запустить build-core (push правки workflow), дождаться зелёной
   сборки обоих артефактов.
3. Дальше — promotion (ниже); не забыть синхронно поднять
   `github.com/enfein/mieru/v3` в `go.mod` панели.

### Bump базы sing-box

1. Взять новый upstream-тег; из его `go.mod` — новый коммит sing-tun
   (`SINGTUN_COMMIT`).
2. Extended: если у `vomw/sing-box-extended` есть одноимённый тег с
   новым extended — новый `extended-<ver>.patch` = дифф форка против
   его upstream-базы. Если нет — перебазировать существующий патч
   на новый upstream во временном git-дереве: upstream-база →
   overlay форка → cherry-pick на новый upstream, разрулить
   конфликты (upstream-архитектуру менеджеров не заменять
   extended-ной; поведение, на которое опирается панель —
   fallback-break в `resolveOutbound`, `OverrideGateway` — портировать).
   Патч генерировать с исключениями как в текущем:
   без `docs/`, `examples/`, `test/`, `clients/`, `.github/`,
   `go.sum` и корневых не-сборочных файлов.
3. Адаптировать `sing-tun-startdown.patch` под новый sing-tun
   (контекст `LinkSetUp` в `tun_linux.go`), проверить, что
   `local-stats-experimental.patch` и `version-marker.patch`
   применяются.
4. В `build-core.yml`: `SINGBOX_TAG`, `SINGTUN_COMMIT`,
   `EXTENDED_PATCH`, `CORE_VERSION` (+ grep подстроки версии
   в verify-шаге amd64).
5. `SKIP_GO_MOD=1` локальная проверка дерева → push → CI-кандидат.

### Изменение списка тегов

Смотреть инвентарь эмиссии панели (`cmd/octabox/config.go` —
типы outbound/inbound; `socks_stats.go` — v2ray_api; clash API
используется монитором), а не список возможностей ядра. Новый
протокол в панель = сначала поддержка в `config.go`, потом тег.

## Promotion: кандидат → продакшн

1. build-core зелёный; SHA-256 обоих бинарей — в notice
   `SHA256-AMD64:` / `SHA256-ARM64:` шагов сборки.
2. Smoke на железе (артефакты прогона): панель с кандидатным ядром
   на LXC (amd64) и Keenetic (arm64) — старт ядра, TUN guard
   down/up цикл, SOCKS-статистика через сокет, профиль mieru.
   В репозитории есть env-gated live-тесты
   (`SBX_GUARD_TEST_CORE` + `SBX_GUARD_NETNS_TEST=1` и др.).
3. Перепинить SHA-256 в `release.yml`
   (`ARM_SHA256`/`AMD64_SHA256`), `scripts/build-ipk.sh`
   (`EXPECTED_CORE_SHA256`) и в этом файле.
4. Обычный релиз панели (бамп версии, PR, тег): пакеты заберут
   кандидатное ядро из последнего успешного build-core.

## Историческая справка

До перехода на патчстек исходники лежали архивом
`octabox-core-source-1.0.0.tar.gz` в релизе v1.0.0 (SHA-256
`aac6c55a88bbdd9fc8cd98652b505989db491f46b3a5a443d1cb2605bbc01f6a`);
патчи там: extended 2.7.5 поверх sing-box 1.14.9, локальная
статистика, start-down в sing-tun (`third_party/sing-tun` +
replace). Mieru в архиве 3.40, релизная сборка поднимала его
до 3.41 `go get`-ом — теперь версия mieru задана в патче
(`go.mod`) и дополнительно подтверждается шагом подготовки.
Mieru 3.41: сервер требует user hint; клиенты mieru ≤ 3.30.1
и mihomo ≤ 1.19.23 к серверу 3.41 не подключатся.
