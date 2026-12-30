# Сборка ядра `sing-box-extended` для Octabox

В готовых пакетах **Octabox** (`octabox_*_aarch64-3.10.ipk` и `octabox_*_amd64.deb`) уже включены собранные бинарники `sing-box-extended`.

Ядро 2.8.0 собрано из upstream **sing-box v1.14.12** + **mieru 3.41** с патчами форка. Исходники в репозиторий панели не кладутся (2 300+ сторонних файлов); вместо этого в `core-patches/rebased-1.14.12/` лежат два патча, которые накладываются на архив `octabox-core-source-1.0.0.tar.gz` из релиза v1.0.0:

```sh
tar -xzf octabox-core-source-1.0.0.tar.gz   # появятся third_party/sing-box-extended и third_party/sing-tun
rm -rf third_party/sing-tun/internal/wintun/arm
patch -d third_party/sing-tun        -p1 < core-patches/rebased-1.14.12/sing-tun.patch
patch -d third_party/sing-box-extended -p1 < core-patches/rebased-1.14.12/sing-box-extended.patch
```

Ту же сборку выполняет CI-workflow `.github/workflows/build-core.yml` (артефакты `sing-box-amd64-2.8.0` и `sing-box-arm64-2.8.0` на странице запуска).

## Особенности патчей

- Поддержка start-down для TUN-интерфейсов находится в пропатченном `third_party/sing-tun`, на который ссылается `replace` в `third_party/sing-box-extended/go.mod`.
- Патч локальной статистики (`core-patches/local-stats-experimental.patch`) уже применён в архиве исходников ядра.
- Не заменяйте `sing-tun` на upstream-зависимость при пересборке ядра для Keenetic.
- Upstream 1.14.12 удалил сервисы **CCM** и **OCM** — конфиги с ними больше не работают; правила маршрутизации и DNS теперь отвергают неизвестные поля, поэтому после обновления ядра полезно прогнать конфиг на роутере.
- Для amd64-сборки нужен **clang/lld 22**: со старым тулчейном (например, clang 18 из ubuntu-24.04) бинарь с cronet (naive outbound) падает при старте с SIGSEGV ещё до инициализации Go runtime.

## Сборка статического Linux/arm64 ядра (Keenetic)

Сборка проверялась с Go 1.26.4, `clang`/`lld` 22 и тулчейном `aarch64-linux-musl`:

```sh
cd third_party/sing-box-extended
export GOOS=linux GOARCH=arm64 CGO_ENABLED=1 GOTOOLCHAIN=local
export CC=<aarch64-musl-clang-wrapper> CXX=<aarch64-musl-clang-wrapper>
export CGO_LDFLAGS='-fuse-ld=lld-22 -static -Wl,-z,notext -Wl,-z,execstack -Wl,--threads=1 -Wl,--lto-O1'
go build -buildvcs=false -p 2 \
  -tags 'with_gvisor,with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_tailscale,with_masque,with_mtproxy,with_trusttunnel,with_call,with_sudoku,with_cloudflared,with_naive_outbound,with_usbip,with_openvpn,with_openconnect,badlinkname,tfogo_checklinkname0,with_musl,with_manager,with_admin_panel,with_profiler,with_v2ray_api' \
  -ldflags '-s -w -checklinkname=0 -X github.com/sagernet/sing-box/constant.Version=1.14.12-extended-2.8.0-mieru3.41-localstats-upstream-sniff' \
  -o sing-box-arm64 ./cmd/sing-box
```

`-buildvcs=false` обязателен: иначе в бинарь вшивается хэш коммита репозитория панели, и SHA-256 будет меняться от коммита к коммиту.

Ожидаемый SHA-256 релизного ARM64-ядра (проверяется в `scripts/build-ipk.sh`):
```
8513aa39f000e18d97e5dbb5aa3028515b5885a1d0edf19c83b7a3dbe4023d0a
```

Ожидаемый SHA-256 релизного AMD64-ядра для Ubuntu:
```
8bed1cf82b95cc260e83024b34b431f675540877fdcfcbfd6127e64503ddbfc6
```
