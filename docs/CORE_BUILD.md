# Сборка ядра `sing-box-extended` для Octabox

В готовых пакетах **Octabox** (`octabox_*_aarch64-3.10.ipk` и `octabox_*_amd64.deb`) уже включены собранные бинарники `sing-box-extended`.

Полные пропатченные исходники ядра (`third_party/sing-box-extended` и `third_party/sing-tun`) публикуются отдельным архивом **`octabox-core-source-<версия>.tar.gz`** в разделе [GitHub Releases](https://github.com/flakzor/octabox/releases), чтобы не перегружать git-репозиторий панели 2 300+ сторонними файлами.

## Особенности патчей

- Поддержка start-down для TUN-интерфейсов находится в пропатченном `third_party/sing-tun`, на который ссылается `replace` в `third_party/sing-box-extended/go.mod`.
- Патч локальной статистики (`core-patches/local-stats-experimental.patch`) уже применён в архиве исходников ядра.
- Не заменяйте `sing-tun` на upstream-зависимость при пересборке ядра для Keenetic.

## Сборка статического Linux/arm64 ядра (Keenetic)

Распакуйте `octabox-core-source-1.0.27.tar.gz` в корень репозитория (появится каталог `third_party/`). Сборка проверялась с Go 1.26.4, `clang`/`lld` 22 и тулчейном `aarch64-linux-musl`:

```sh
cd third_party/sing-box-extended
export GOOS=linux GOARCH=arm64 CGO_ENABLED=1 GOTOOLCHAIN=local
export CC=<aarch64-musl-clang-wrapper> CXX=<aarch64-musl-clang-wrapper>
export CGO_LDFLAGS='-fuse-ld=lld-22 -static -Wl,-z,notext -Wl,-z,execstack -Wl,--threads=1 -Wl,--lto-O1'
go build -p 2 \
  -tags 'with_gvisor,with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_tailscale,with_masque,with_mtproxy,with_ccm,with_ocm,with_trusttunnel,with_call,with_sudoku,with_cloudflared,with_naive_outbound,with_usbip,with_openvpn,with_openconnect,badlinkname,tfogo_checklinkname0,with_musl,with_manager,with_admin_panel,with_profiler,with_v2ray_api' \
  -ldflags '-s -w -checklinkname=0 -X github.com/sagernet/sing-box/constant.Version=1.14.9-extended-2.7.5-mieru3.40-localstats-upstream-sniff' \
  -o sing-box-arm64 ./cmd/sing-box
```

Ожидаемый SHA-256 релизного ARM64-ядра (проверяется в `scripts/build-ipk.sh`):
```
5285bc60fca48f752d2c434cdcbd53b5c82e396f2cdcbb4e58de57e78aee77be
```

Ожидаемый SHA-256 релизного AMD64-ядра для Ubuntu:
```
a85792a975f8b221a6c75317b5f1e8c77ece695c7032272ac57b09db34b260f1
```
