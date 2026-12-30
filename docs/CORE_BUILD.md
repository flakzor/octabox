# Сборка ядра `sing-box-extended` для Octabox

В готовых пакетах **Octabox** (`octabox_*_aarch64-3.10.ipk` и `octabox_*_amd64.deb`) уже включены собранные бинарники `sing-box-extended`.

Полные пропатченные исходники ядра (extended-2.7.5) лежат в архиве **`octabox-core-source-1.0.0.tar.gz`** в [GitHub Releases](https://github.com/flakzor/octabox/releases) (релиз v1.0.0), чтобы не перегружать git-репозиторий панели 2 300+ сторонними файлами. Текущее релизное ядро отличается от этого архива только версией mieru (3.41 вместо 3.40): CI-workflow `.github/workflows/build-core.yml` распаковывает архив, выполняет `go get github.com/enfein/mieru/v3@v3.41.0` + `go mod tidy` и собирает оба бинарника с `-buildvcs=false` (иначе в бинарь вшивается хэш коммита репозитория и SHA-256 меняется от коммита к коммиту). Если ядра предыдущего релиза панели не совпадают с запиненными SHA-256, `release.yml` берёт бинарники из артефактов этого workflow.

## Особенности патчей

- Поддержка start-down для TUN-интерфейсов находится в пропатченном `third_party/sing-tun`, на который ссылается `replace` в `third_party/sing-box-extended/go.mod`.
- Патч локальной статистики (`core-patches/local-stats-experimental.patch`) уже применён в архиве исходников ядра.
- Не заменяйте `sing-tun` на upstream-зависимость при пересборке ядра для Keenetic.
- Mieru 3.41: сервер требует user hint; клиенты mieru ≤ 3.30.1 и mihomo ≤ 1.19.23 к серверу 3.41 не подключатся.

## Сборка статического Linux/arm64 ядра (Keenetic)

Распакуйте `octabox-core-source-1.0.0.tar.gz` из релиза v1.0.0 в корень репозитория (появится каталог `third_party/`) и поднимите mieru: `cd third_party/sing-box-extended && go get github.com/enfein/mieru/v3@v3.41.0 && go mod tidy`. Сборка проверялась с Go 1.26.4, `clang`/`lld` 22 и тулчейном `aarch64-linux-musl`:

```sh
cd third_party/sing-box-extended
export GOOS=linux GOARCH=arm64 CGO_ENABLED=1 GOTOOLCHAIN=local
export CC=<aarch64-musl-clang-wrapper> CXX=<aarch64-musl-clang-wrapper>
export CGO_LDFLAGS='-fuse-ld=lld-22 -static -Wl,-z,notext -Wl,-z,execstack -Wl,--threads=1 -Wl,--lto-O1'
go build -buildvcs=false -p 2 \
  -tags 'with_gvisor,with_quic,with_dhcp,with_wireguard,with_utls,with_acme,with_clash_api,with_tailscale,with_masque,with_mtproxy,with_ccm,with_ocm,with_trusttunnel,with_call,with_sudoku,with_cloudflared,with_naive_outbound,with_usbip,with_openvpn,with_openconnect,badlinkname,tfogo_checklinkname0,with_musl,with_manager,with_admin_panel,with_profiler,with_v2ray_api' \
  -ldflags '-s -w -checklinkname=0 -X github.com/sagernet/sing-box/constant.Version=1.14.9-extended-2.7.5-mieru3.41-localstats-upstream-sniff' \
  -o sing-box-arm64 ./cmd/sing-box
```

Ожидаемый SHA-256 релизного ARM64-ядра (проверяется в `scripts/build-ipk.sh`):
```
1fc82ac9ad3f4d11d2a3c4d613e51fe3ca37826a25c7346b1d19fb367df03c1c
```

Ожидаемый SHA-256 релизного AMD64-ядра для Ubuntu:
```
5ea82ef3d4de1b8c9cafaf020506fd46632b42d639caea0ce99db40226561688
```
