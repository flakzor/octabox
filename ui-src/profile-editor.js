// Profile editor state and helpers are private to this instance.
function createProfileEditorUI({
  $,
  api,
  confirmPanel,
  esc,
  getProfileHelpUI,
  getState,
}) {
  let editDraft = null,
    patternDirty = false,
    patternReady = false,
    patternGeneration = 0,
    profileDirty = false,
    editRevision = 0,
    editPreviousFocus = null,
    editAppWasInert = false;
  // The backing value keeps the existing ordered, comma-separated API representation.
  function setupALPN(input) {
    const defaults = ['h2', 'http/1.1', 'h3', 'h3-29', 'spdy/3.1'];
    let selected = input.value
      ? input.value
          .split(',')
          .map((v) => v.trim())
          .filter(Boolean)
      : [];
    const details = document.createElement('details');
    details.className = 'alpn-picker';
    details.innerHTML =
      '<summary aria-label="ALPN">По умолчанию</summary><div class="alpn-panel"><div class="alpn-list"></div><div class="alpn-custom"><input type="text" maxlength="255" placeholder="Свой ALPN" aria-label="Свой ALPN"><button type="button" class="small ghost">Добавить</button></div><div class="alpn-error error" role="alert"></div><p class="hint">Порядок выбранных значений задаёт приоритет. Пустой список — настройка ядра по умолчанию.</p></div>';
    input.type = 'hidden';
    input.after(details);
    const summary = details.querySelector('summary'),
      list = details.querySelector('.alpn-list'),
      custom = details.querySelector('.alpn-custom input'),
      error = details.querySelector('.alpn-error');
    function sync() {
      input.value = selected.join(',');
      input.dispatchEvent(new Event('change', { bubbles: true }));
      render();
    }
    function render() {
      summary.textContent = selected.length
        ? selected.join(', ')
        : 'По умолчанию';
      list.replaceChildren();
      for (const value of [
        ...selected,
        ...defaults.filter((v) => !selected.includes(v)),
      ]) {
        const row = document.createElement('div');
        row.className = 'alpn-row';
        const check = document.createElement('input');
        check.type = 'checkbox';
        check.checked = selected.includes(value);
        check.setAttribute('aria-label', value);
        check.onchange = () => {
          selected = check.checked
            ? [...selected, value]
            : selected.filter((v) => v !== value);
          sync();
        };
        const text = document.createElement('span');
        text.textContent = value;
        row.append(check, text);
        if (check.checked) {
          for (const [symbol, shift] of [
            ['↑', -1],
            ['↓', 1],
          ]) {
            const button = document.createElement('button');
            button.type = 'button';
            button.className = 'alpn-move';
            button.textContent = symbol;
            button.setAttribute(
              'aria-label',
              (shift < 0 ? 'Выше ' : 'Ниже ') + value,
            );
            const index = selected.indexOf(value);
            button.disabled =
              index + shift < 0 || index + shift >= selected.length;
            button.onclick = () => {
              const next = index + shift;
              [selected[index], selected[next]] = [
                selected[next],
                selected[index],
              ];
              sync();
            };
            row.append(button);
          }
        }
        list.append(row);
      }
    }
    function addCustom() {
      const value = custom.value.trim();
      if (
        !value ||
        new TextEncoder().encode(value).length > 255 ||
        /[^\x21-\x7e]|,/.test(value)
      ) {
        error.textContent =
          'Введите одно значение ALPN: до 255 печатных ASCII-символов без запятой.';
        return;
      }
      if (selected.includes(value)) {
        error.textContent = 'Это значение уже выбрано.';
        return;
      }
      error.textContent = '';
      custom.value = '';
      selected.push(value);
      sync();
    }
    details.querySelector('.alpn-custom button').onclick = addCustom;
    custom.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        addCustom();
      }
    });
    render();
  }
  const commonFieldHelp = {
    server: 'IP-адрес или DNS-имя сервера без схемы и порта.',
    port: 'Порт сервера; должен совпадать с настройками сервера.',
    uuid: 'UUID пользователя, выданный сервером.',
    password: 'Секрет для авторизации; должен совпадать с сервером.',
    username: 'Имя пользователя на сервере.',
    sni: 'Имя для TLS и проверки сертификата, обычно домен сертификата.',
    alpn: 'Протоколы TLS в порядке предпочтения; значения должны поддерживаться сервером.',
    fingerprint:
      'uTLS имитирует TLS-профиль клиента. Для REALITY нужен совместимый fingerprint.',
    insecure:
      'Отключает проверку сертификата и снижает безопасность; без необходимости не включайте.',
    certificate: 'Дополнительный доверенный сертификат CA в формате PEM.',
    certificatePath: 'Путь к PEM-файлу CA на роутере.',
    network: 'Транспорт подключения; должен соответствовать серверу.',
    security:
      'Защита соединения. None отключает TLS; REALITY требует совместимого сервера, ключа и uTLS.',
    publicKey: 'Публичный ключ REALITY от сервера, не приватный ключ.',
    shortId: 'Short ID REALITY от сервера, шестнадцатеричные символы.',
    flow: 'Режим VLESS. Vision требует поддержки сервера и обычно используется с TCP.',
    host: 'Host для выбранного транспорта; должен совпадать с сервером.',
    path: 'Путь выбранного транспорта; должен совпадать с сервером.',
    serviceName: 'Имя сервиса gRPC, настроенное на сервере.',
    mode: 'Режим XHTTP должен быть совместим с сервером; stream-one несовместим с download.',
    idleSessionCheckInterval:
      'Интервал проверки простаивающих AnyTLS-сессий, например 30s.',
    idleSessionTimeout:
      'Время до закрытия простаивающей AnyTLS-сессии, например 30s.',
    minIdleSession:
      'Минимум свободных AnyTLS-сессий; 0 — настройка ядра по умолчанию.',
    clientMetadata:
      'Необязательные метаданные AnyTLS; используйте при поддержке сервером.',
    congestionControl:
      'Алгоритм контроля перегрузки QUIC; согласуйте с сервером при необходимости.',
    udpRelayMode:
      'Способ передачи UDP в TUIC: native или QUIC stream. Нужна совместимость с сервером.',
    zeroRttHandshake:
      '0-RTT ускоряет повторное подключение, но допускает риск повтора данных; нужна поддержка сервера.',
    idleTimeout:
      'Тайм-аут бездействия клиентского QUIC-соединения, например 15s.',
    heartbeat: 'Интервал поддержания TUIC-соединения, например 10s.',
    ports: 'Порты или диапазоны port hopping; сервер должен их поддерживать.',
    hopInterval: 'Интервал смены порта при port hopping, например 30s.',
    upMbps: 'Скорость отправки в Мбит/с; 0 — значение ядра по умолчанию.',
    downMbps: 'Скорость получения в Мбит/с; 0 — значение ядра по умолчанию.',
    bbrProfile: 'Профиль управления перегрузкой Hysteria2 в этом ядре.',
    obfs: 'Маскировка Hysteria2; тип должен поддерживаться и совпадать с сервером.',
    obfsPassword: 'Пароль маскировки; должен совпадать с серверным.',
    geckoMinPacketSize:
      'Минимальный размер пакета; применяется только к Gecko.',
    geckoMaxPacketSize:
      'Максимальный размер пакета; применяется только к Gecko.',
    profile: 'Имя профиля Mieru в настройках клиента.',
    mtu: 'MTU Mieru: 1280–1400; пустое поле — по умолчанию.',
    multiplexing:
      'Степень объединения потоков Mieru в соединения; Default использует значение ядра.',
    handshakeMode:
      'Режим Mieru handshake; No wait уменьшает задержку, проверьте поддержку сервером.',
    insecureConcurrency:
      'Число одновременных туннельных соединений Naive. Увеличение может облегчить анализ трафика.',
    quicCongestionControl:
      'Алгоритм контроля перегрузки; применяется только при QUIC.',
    extraHeadersText: 'HTTP-заголовки Naive: один Header: value на строку.',
    quic: 'QUIC включает HTTP/3; выключено — HTTP/2. Режим должен поддерживаться сервером.',
    udpOverTcp:
      'UDP over TCP v2 требует совместимого сервера; не является обычным UDP поверх Naive.',
    antiDpi:
      'Фрагментация TLS для TrustTunnel; в этом ядре несовместима с QUIC.',
    healthCheck: 'Проверка работоспособности соединения TrustTunnel.',
    congestionController:
      'Контроль перегрузки TrustTunnel при QUIC; без QUIC не применяется.',
  };
  const specificFieldHelp = {
    'hysteria2.fingerprint':
      'Значение fp из ссылки сохраняется в профиле и экспорте, но не применяется к соединению Hysteria2 в текущем ядре. Ядро отдельно использует имитацию QUIC-рукопожатия Chrome.',
    'vless.extra.support-x25519mlkem768':
      'Включает гибридный обмен ключами X25519MLKEM768 для REALITY, если его требует сервер; совместимость зависит от uTLS fingerprint.',
    'hysteria2.hopIntervalMax':
      'Необязательно. С портами и Hop Interval задаёт диапазон случайного интервала; не меньше Hop Interval, который должен быть не меньше 5s. Например 2m. Пусто — прежнее поведение ядра.',
    'hysteria2.idleTimeout':
      'Необязательно. Тайм-аут простоя QUIC, например 2m; пусто — поведение ядра по умолчанию. Сервер также влияет на тайм-аут.',
    'hysteria2.keepAlivePeriod':
      'Необязательно. Интервал служебных пакетов QUIC для поддержания соединения, например 30s; пусто — поведение ядра по умолчанию. Трафик и расход ресурсов могут увеличиться.',
    'trojan.extra.support-x25519mlkem768':
      'Включает гибридный обмен ключами X25519MLKEM768 для REALITY, если его требует сервер; совместимость зависит от uTLS fingerprint.',
    'vless.extra.xhttp_extra':
      'Дополнительный JSON XHTTP: поддерживается часть полей sing-box; неизвестные и дублированные поля отклоняются. Xray downloadSettings не поддерживается.',
    'trojan.extra.xhttp_extra':
      'Дополнительный JSON XHTTP: поддерживается часть полей sing-box; неизвестные и дублированные поля отклоняются. Xray downloadSettings не поддерживается.',
    'naive.extra.ech':
      'ECH-конфигурация для Naive; нужна поддержка и корректная конфигурация сервера.',
  };
  const patternHelp = {
    tpSeed: 'Начальное значение генератора; пусто — случайный выбор.',
    tpUnlock: 'Разрешает генератору шире выбирать параметры pattern.',
    tpFragment: 'Делит TCP-трафик на части; на UDP не влияет.',
    tpSleep: 'Максимальная пауза при TCP-фрагментации, миллисекунды.',
    tpFragTarget:
      'Какие сегменты резать: все управляющие сегменты сессии (Session) или только первую запись на соединение (First write). Пусто — выбор по Seed.',
    tpFragMin:
      'Минимальная длина фрагмента TCP, байты (0–1024). Пусто — выбор по Seed.',
    tpFragMax:
      'Максимальная длина фрагмента TCP, байты (0–1024), не меньше минимальной. Пусто — выбор по Seed.',
    tpFragCount:
      'Максимум фрагментов на сегмент: 0 — стандартный предел ядра (16), иначе 2–16. Пусто — выбор по Seed.',
    tpNonce: 'Тип префикса nonce; Fixed использует заданные значения.',
    tpAllUdp: 'Применять nonce ко всем UDP-пакетам.',
    tpMin: 'Минимальная длина nonce в байтах.',
    tpMax: 'Максимальная длина nonce в байтах.',
    tpHex: 'Фиксированные префиксы в hex, по одному на строку.',
    tpPaddingMiddle: 'Максимальная длина промежуточного padding в байтах.',
    tpPaddingEnd: 'Максимальная длина завершающего padding в байтах.',
    tpEntropy:
      'Снижает энтропию с расходом трафика; нужна поддержка принимающей стороны.',
    tpRotation:
      'Вращение маски low entropy; согласуйте с принимающей стороной.',
  };
  const inboundHelp = {
    name: 'Локальное название входа в панели.',
    target: 'Трафик этого входа направляется в выбранный outbound.',
    interfaceName:
      'Имя реального TUN-интерфейса для настройки маршрутизации, например tun0.',
    address:
      'Адреса интерфейса в CIDR; используйте отдельную подсеть для каждого TUN.',
    mtu: 'Размер пакета TUN; подбирается под сеть и туннель.',
    stack:
      'Сетевой стек sing-box: gvisor, system или mixed; доступность зависит от устройства.',
    listen:
      'Локальный IP прослушивания SOCKS5. 127.0.0.1 доступен только на роутере.',
    port: 'Порт SOCKS5; не должен конфликтовать с другими службами.',
    username: 'Необязательный логин SOCKS5; задаётся вместе с паролем.',
    password:
      'Необязательный пароль SOCKS5; вместе с логином включает авторизацию.',
  };
  function addFieldHelp(input, text) {
    if (!input || !text) return;
    const label = input.closest('label');
    if (!label || label.querySelector(':scope > .field-help')) return;
    const help = document.createElement('small');
    help.className = 'field-help';
    help.textContent = text;
    label.append(help);
  }
  function addProfileHelp(root) {
    root.querySelectorAll('[data-key]').forEach((input) => {
      const key = input.dataset.key,
        part = key.slice(key.indexOf('.') + 1);
      addFieldHelp(input, specificFieldHelp[key] || commonFieldHelp[part]);
    });
  }
  function addInboundHelp() {
    document
      .querySelectorAll('#inboundList [data-field]:not([data-field=target])')
      .forEach((input) =>
        addFieldHelp(input, inboundHelp[input.dataset.field]),
      );
  }
  function addPatternHelp() {
    for (const [id, text] of Object.entries(patternHelp))
      addFieldHelp($(id), text);
  }
  function fillEditFields(p) {
    const f = $('editFields'),
      defs = [];
    f.classList.remove('vless-editor', 'hy2-editor', 'mieru-editor');
    const legacy = p.vless || p.trojan;
    if (
      ['mkcp', 'kcp'].includes(legacy?.network) &&
      legacy?.extra?.headerType &&
      !legacy.extra.kcp_header_type
    ) {
      legacy.extra.kcp_header_type = legacy.extra.headerType;
      delete legacy.extra.headerType;
    }
    const add = (key, label, type = 'text', options = null) =>
      defs.push({ key, label, type, options });
    const bool = [
      ['', 'По умолчанию / нет'],
      ['true', 'Да'],
      ['false', 'Нет'],
    ];
    const fingerprints = [
      ['', 'Без uTLS'],
      ['chrome', 'Chrome'],
      ['firefox', 'Firefox'],
      ['safari', 'Safari'],
      ['edge', 'Edge'],
      ['ios', 'iOS'],
      ['android', 'Android'],
      ['360', '360'],
      ['qq', 'QQ'],
      ['random', 'Random'],
      ['randomized', 'Randomized'],
      ['chrome_psk', 'Chrome PSK (совместимость)'],
      ['chrome_psk_shuffle', 'Chrome PSK Shuffle (совместимость)'],
      [
        'chrome_padding_psk_shuffle',
        'Chrome Padding PSK Shuffle (совместимость)',
      ],
      ['chrome_pq', 'Chrome PQ (совместимость)'],
      ['chrome_pq_psk', 'Chrome PQ PSK (совместимость)'],
    ];
    if (p.vmess) {
      const x = 'vmess.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'uuid', 'UUID');
      add(x + 'alterId', 'Alter ID', 'number');
      add(x + 'cipher', 'VMess encryption', 'select', [
        ['auto', 'auto (AES-128-GCM)'],
        ['aes-128-gcm', 'aes-128-gcm'],
        ['chacha20-poly1305', 'chacha20-poly1305'],
        ['none', 'none'],
      ]);
      add(x + 'security', 'TLS', 'select', [
        ['none', 'None'],
        ['tls', 'TLS'],
      ]);
      add(x + 'sni', 'SNI');
      add(x + 'fingerprint', 'uTLS fingerprint', 'select', fingerprints);
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Skip certificate verification', 'select', bool);
      add(x + 'network', 'Transport', 'select', [
        ['tcp', 'TCP'],
        ['ws', 'WebSocket'],
        ['grpc', 'gRPC'],
        ['httpupgrade', 'HTTPUpgrade'],
      ]);
      add(x + 'host', 'Host');
      add(x + 'path', 'Path');
      add(x + 'serviceName', 'gRPC service name');
    }
    if (p.vless) {
      add('vless.server', 'Server');
      add('vless.port', 'Port', 'number');
      add('vless.uuid', 'UUID');
      add('vless.extra.encryption', 'Encryption');
      add('vless.flow', 'Flow', 'select', [
        ['', 'None'],
        ['xtls-rprx-vision', 'xtls-rprx-vision'],
      ]);
      add('vless.security', 'Security', 'select', [
        ['none', 'None'],
        ['tls', 'TLS'],
        ['reality', 'REALITY'],
      ]);
      add('vless.sni', 'SNI');
      add(
        'vless.fingerprint',
        'uTLS fingerprint',
        'select',
        fingerprints.map(([a, b]) => [a, a || 'None']),
      );
      add('vless.publicKey', 'Public Key');
      add('vless.shortId', 'Short ID');
      add(
        'vless.extra.support-x25519mlkem768',
        'Support X25519MLKEM768',
        'select',
        [
          ['', 'Default (off)'],
          ['true', 'On'],
          ['false', 'Off'],
        ],
      );
      add('vless.alpn', 'ALPN');
      add('vless.insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add('vless.network', 'Transport', 'select', [
        ['tcp', 'TCP'],
        ['ws', 'WS'],
        ['grpc', 'gRPC'],
        ['http', 'HTTP'],
        ['h2', 'HTTP/2 (h2)'],
        ['httpupgrade', 'HTTPUPGRADE'],
        ['xhttp', 'XHTTP'],
        ['mkcp', 'mKCP'],
      ]);
      add('vless.host', 'Host');
      add('vless.path', 'Path');
      add('vless.serviceName', 'Service Name');
      add('vless.mode', 'XHTTP mode', 'select', [
        ['', 'Default'],
        ['auto', 'auto'],
        ['packet-up', 'packet-up'],
        ['stream-up', 'stream-up'],
        ['stream-one', 'stream-one'],
      ]);
      add('vless.extra.xhttp_extra', 'XHTTP extra JSON', 'textarea');
      add('vless.extra.kcp_seed', 'mKCP Seed', 'password');
      add('vless.extra.kcp_header_type', 'mKCP Header', 'select', [
        ['', 'Default (none)'],
        ['none', 'none'],
        ['srtp', 'srtp'],
        ['utp', 'utp'],
        ['wechat-video', 'wechat-video'],
        ['dtls', 'dtls'],
        ['wireguard', 'wireguard'],
      ]);
      for (const [k, l] of [
        ['kcp_mtu', 'mKCP MTU'],
        ['kcp_tti', 'mKCP TTI (ms)'],
        ['kcp_uplink', 'Upload Capacity (MB/s)'],
        ['kcp_downlink', 'Download Capacity (MB/s)'],
        ['kcp_read_buffer', 'Read Buffer (MiB)'],
        ['kcp_write_buffer', 'Write Buffer (MiB)'],
      ])
        add('vless.extra.' + k, l);
      add('vless.extra.kcp_congestion', 'Congestion', 'select', [
        ['', 'Default (off)'],
        ['false', 'Off'],
        ['true', 'On'],
      ]);
    }
    if (p.trojan) {
      const x = 'trojan.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'password', 'Password', 'password');
      add(x + 'security', 'Security', 'select', [
        ['none', 'None'],
        ['tls', 'TLS'],
        ['reality', 'REALITY'],
      ]);
      add(x + 'sni', 'SNI');
      add(
        x + 'fingerprint',
        'uTLS fingerprint',
        'select',
        fingerprints.map(([a]) => [a, a || 'None']),
      );
      add(x + 'publicKey', 'Public Key');
      add(x + 'shortId', 'Short ID');
      add(
        x + 'extra.support-x25519mlkem768',
        'Support X25519MLKEM768',
        'select',
        [
          ['', 'Default (off)'],
          ['true', 'On'],
          ['false', 'Off'],
        ],
      );
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add(x + 'network', 'Transport', 'select', [
        ['tcp', 'TCP'],
        ['ws', 'WS'],
        ['grpc', 'gRPC'],
        ['http', 'HTTP'],
        ['h2', 'HTTP/2 (h2)'],
        ['httpupgrade', 'HTTPUPGRADE'],
        ['xhttp', 'XHTTP'],
        ['mkcp', 'mKCP'],
      ]);
      add(x + 'host', 'Host');
      add(x + 'path', 'Path');
      add(x + 'serviceName', 'Service Name');
      add(x + 'mode', 'XHTTP mode', 'select', [
        ['', 'Default'],
        ['auto', 'auto'],
        ['packet-up', 'packet-up'],
        ['stream-up', 'stream-up'],
        ['stream-one', 'stream-one'],
      ]);
      add(x + 'extra.xhttp_extra', 'XHTTP extra JSON', 'textarea');
      add(x + 'extra.kcp_seed', 'mKCP Seed', 'password');
      add(x + 'extra.kcp_header_type', 'mKCP Header', 'select', [
        ['', 'Default (none)'],
        ['none', 'none'],
        ['srtp', 'srtp'],
        ['utp', 'utp'],
        ['wechat-video', 'wechat-video'],
        ['dtls', 'dtls'],
        ['wireguard', 'wireguard'],
      ]);
      for (const [k, l] of [
        ['kcp_mtu', 'mKCP MTU'],
        ['kcp_tti', 'mKCP TTI (ms)'],
        ['kcp_uplink', 'Upload Capacity (MB/s)'],
        ['kcp_downlink', 'Download Capacity (MB/s)'],
        ['kcp_read_buffer', 'Read Buffer (MiB)'],
        ['kcp_write_buffer', 'Write Buffer (MiB)'],
      ])
        add(x + 'extra.' + k, l);
      add(x + 'extra.kcp_congestion', 'Congestion', 'select', [
        ['', 'Default (off)'],
        ['false', 'Off'],
        ['true', 'On'],
      ]);
    }
    if (p.anytls) {
      const x = 'anytls.';
      add(x + 'server', 'Сервер');
      add(x + 'port', 'Порт', 'number');
      add(x + 'password', 'Пароль', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'fingerprint', 'uTLS fingerprint', 'select', fingerprints);
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Отключить проверку сертификата', 'select', bool);
      add(
        x + 'idleSessionCheckInterval',
        'Проверка неактивных сессий (например 30s)',
      );
      add(
        x + 'idleSessionTimeout',
        'Тайм-аут неактивной сессии (например 30s)',
      );
      add(x + 'minIdleSession', 'Мин. неактивных сессий', 'number');
      add(x + 'clientMetadata', 'Client metadata');
    }
    if (p.tuic) {
      const x = 'tuic.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'uuid', 'UUID');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'alpn', 'ALPN');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'congestionControl', 'Congestion Control', 'select', [
        ['', 'Default (cubic)'],
        ['cubic', 'CUBIC'],
        ['new_reno', 'New Reno'],
        ['bbr', 'BBR'],
      ]);
      add(x + 'udpRelayMode', 'UDP Relay Mode', 'select', [
        ['', 'Default (native)'],
        ['native', 'Native'],
        ['quic', 'QUIC'],
      ]);
      add(x + 'zeroRttHandshake', '0-RTT Handshake', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'idleTimeout', 'Idle Timeout');
      add(x + 'heartbeat', 'Heartbeat');
    }
    if (p.hysteria2) {
      const x = 'hysteria2.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'alpn', 'ALPN');
      add(x + 'fingerprint', 'uTLS fingerprint');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add(x + 'ports', 'Server Ports');
      add(x + 'hopInterval', 'Hop Interval');
      add(x + 'hopIntervalMax', 'Максимальный интервал смены портов');
      add(x + 'idleTimeout', 'Тайм-аут простоя');
      add(x + 'keepAlivePeriod', 'Интервал поддержания соединения');
      add(x + 'upMbps', 'Upload (Mbps)', 'number');
      add(x + 'downMbps', 'Download (Mbps)', 'number');
      add(x + 'bbrProfile', 'BBR Profile', 'select', [
        ['', 'Default'],
        ['standard', 'Standard'],
        ['conservative', 'Conservative'],
        ['aggressive', 'Aggressive'],
      ]);
      add(x + 'obfs', 'Obfuscation Type', 'select', [
        ['', 'None'],
        ['salamander', 'Salamander'],
        ['gecko', 'Gecko'],
      ]);
      add(x + 'obfsPassword', 'Obfuscation Password', 'password');
      add(x + 'geckoMinPacketSize', 'Min Packet Size', 'number');
      add(x + 'geckoMaxPacketSize', 'Max Packet Size', 'number');
    }
    if (p.mieru) {
      add('mieru.server', 'Server');
      add('mieru.username', 'Username');
      add('mieru.password', 'Password', 'password');
      add('mieru.profile', 'Profile Name');
      add('mieru.mtu', 'MTU', 'number');
      add('mieru.multiplexing', 'Multiplexing', 'select', [
        ['', 'Default'],
        ['MULTIPLEXING_OFF', 'Off'],
        ['MULTIPLEXING_LOW', 'Low'],
        ['MULTIPLEXING_MIDDLE', 'Middle'],
        ['MULTIPLEXING_HIGH', 'High'],
      ]);
      add('mieru.handshakeMode', 'Handshake Mode', 'select', [
        ['', 'Default'],
        ['HANDSHAKE_STANDARD', 'Standard (1-RTT)'],
        ['HANDSHAKE_NO_WAIT', 'No wait (0-RTT)'],
      ]);
    }
    if (p.naive) {
      const x = 'naive.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'username', 'Username');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'certificate', 'CA Certificate (PEM)', 'textarea');
      add(x + 'certificatePath', 'CA Certificate Path');
      add(x + 'insecureConcurrency', 'Insecure Concurrency', 'number');
      add(x + 'quicCongestionControl', 'QUIC Congestion Control', 'select', [
        ['', 'Default'],
        ['bbr', 'BBR'],
        ['bbr2', 'BBR2'],
        ['cubic', 'CUBIC'],
        ['reno', 'Reno'],
      ]);
      add(x + 'extraHeadersText', 'Extra Headers', 'textarea');
      add(x + 'quic', 'QUIC / HTTP/3', 'select', [
        ['false', 'Off (HTTP/2)'],
        ['true', 'On (HTTP/3)'],
      ]);
      add(x + 'udpOverTcp', 'UDP over TCP', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'extra.ech', 'ECH Config', 'textarea');
    }
    if (p.trusttunnel) {
      const x = 'trusttunnel.';
      add(x + 'server', 'Server');
      add(x + 'port', 'Port', 'number');
      add(x + 'username', 'Username');
      add(x + 'password', 'Password', 'password');
      add(x + 'sni', 'SNI');
      add(x + 'certificate', 'CA Certificate (PEM)', 'textarea');
      add(x + 'insecure', 'Skip certificate verification', 'select', [
        ['', 'Default / false'],
        ['true', 'True'],
        ['false', 'False'],
      ]);
      add(x + 'antiDpi', 'TLS Fragment (Anti-DPI)', 'select', [
        ['false', 'Off'],
        ['true', 'On'],
      ]);
      add(x + 'healthCheck', 'Health Check', 'select', [
        ['true', 'On (default)'],
        ['false', 'Off'],
      ]);
      add(x + 'quic', 'QUIC / HTTP/3', 'select', [
        ['false', 'Off (HTTP/2)'],
        ['true', 'On (HTTP/3)'],
      ]);
      add(x + 'congestionController', 'QUIC Congestion Control', 'select', [
        ['', 'Default'],
        ['bbr', 'BBR'],
        ['cubic', 'CUBIC'],
        ['reno', 'Reno'],
      ]);
      add(x + 'cwnd', 'QUIC CWND', 'number');
      add(
        x + 'disablePathMtuDiscovery',
        'Disable Path MTU Discovery',
        'select',
        [
          ['false', 'Off'],
          ['true', 'On'],
        ],
      );
      add(x + 'multiplexEnabled', 'Multiplex', 'select', [
        ['false', 'Default / off'],
        ['true', 'On'],
      ]);
      add(x + 'multiplexMaxConnections', 'Multiplex max connections', 'number');
      add(x + 'multiplexMinStreams', 'Multiplex min streams', 'number');
      add(x + 'multiplexMaxStreams', 'Multiplex max streams', 'number');
    }
    const get = (obj, path) => path.split('.').reduce((o, k) => o?.[k], obj);
    f.innerHTML = defs
      .map((d) => {
        const raw = get(p, d.key);
        const v =
          d.key === 'mieru.mtu' && raw === 0
            ? ''
            : d.key === 'naive.extraHeadersText'
              ? Object.entries(p.naive.extraHeaders || {})
                  .map(([k, v]) => k + ': ' + v)
                  .join('\n')
              : d.key === 'trusttunnel.healthCheck'
                ? raw === false
                  ? 'false'
                  : 'true'
                : [
                      'naive.udpOverTcp',
                      'naive.quic',
                      'trusttunnel.quic',
                      'trusttunnel.antiDpi',
                      'trusttunnel.disablePathMtuDiscovery',
                      'trusttunnel.multiplexEnabled',
                      'tuic.insecure',
                      'tuic.zeroRttHandshake',
                    ].includes(d.key)
                  ? raw === true
                    ? 'true'
                    : 'false'
                  : raw;
        if (d.type === 'select' || d.type === 'binding') {
          let options =
            d.type === 'binding'
              ? (p.mieru.bindings || []).map((b, i) => [
                  String(i),
                  `${b.protocol} · ${b.port}`,
                ])
              : d.options;
          options = options.map((x) =>
            Array.isArray(x) ? x : [x, x || 'По умолчанию'],
          );
          const selected =
            d.key.endsWith('.support-x25519mlkem768') && v === '1'
              ? 'true'
              : d.key.endsWith('.support-x25519mlkem768') && v === '0'
                ? 'false'
                : (d.key === 'mieru.multiplexing' &&
                      v === 'MULTIPLEXING_DEFAULT') ||
                    (d.key === 'mieru.handshakeMode' &&
                      v === 'HANDSHAKE_DEFAULT')
                  ? ''
                  : String(v ?? '');
          if (selected && !options.some((x) => x[0] === selected))
            options.unshift([
              selected,
              selected +
                (d.key.startsWith('mieru.')
                  ? ' (unknown)'
                  : ' (неизвестное значение)'),
            ]);
          return `<label>${esc(d.label)}<select data-key="${d.key}">${options.map(([a, b]) => `<option value="${esc(a)}" ${a === selected ? 'selected' : ''}>${esc(b)}</option>`).join('')}</select></label>`;
        }
        if (d.type === 'textarea')
          return `<label>${esc(d.label)}<textarea data-key="${d.key}" rows="3">${esc(v ?? '')}</textarea></label>`;
        return `<label>${esc(d.label)}<input data-key="${d.key}" type="${d.type}" value="${esc(v ?? '')}"></label>`;
      })
      .join('');
    decoratePasswordInputs(f);
    f.querySelectorAll('[data-key]').forEach((input) =>
      input.addEventListener('change', () => {
        if (input.dataset.key === 'naive.extraHeadersText') {
          const headers = {};
          let problem = '';
          for (const line of input.value.split('\n')) {
            if (!line.trim()) continue;
            const i = line.indexOf(':');
            const key = line.slice(0, i).trim();
            if (
              i < 1 ||
              !/^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/.test(key) ||
              /[\r\n]/.test(line)
            ) {
              problem = 'Одна строка: Header: value';
              break;
            }
            headers[key] = line.slice(i + 1).trim();
          }
          input.setCustomValidity(problem);
          if (!problem) p.naive.extraHeaders = headers;
          return;
        }
        const path = input.dataset.key.split('.');
        let obj = p;
        for (let i = 0; i < path.length - 1; i++) {
          if (!obj[path[i]]) obj[path[i]] = {};
          obj = obj[path[i]];
        }
        let v = input.value;
        if (
          input.type === 'number' ||
          input.dataset.key === 'mieru.activeBinding'
        )
          v = v === '' ? 0 : Number(v);
        if (
          [
            'vmess.insecure',
            'vless.insecure',
            'hysteria2.insecure',
            'naive.quic',
            'naive.udpOverTcp',
            'trojan.insecure',
            'anytls.insecure',
            'trusttunnel.quic',
            'trusttunnel.insecure',
            'trusttunnel.antiDpi',
            'trusttunnel.healthCheck',
            'trusttunnel.disablePathMtuDiscovery',
            'trusttunnel.multiplexEnabled',
            'tuic.insecure',
            'tuic.zeroRttHandshake',
          ].includes(input.dataset.key)
        )
          v = v === 'true';
        obj[path[path.length - 1]] = v;
        if (p.vmess && input.dataset.key === 'vmess.network')
          updateVMessTransport(p);
        if (
          (p.vless || p.trojan) &&
          /^(vless|trojan)\.(network|flow|security|fingerprint|publicKey)$/.test(
            input.dataset.key,
          )
        )
          updateVlessFields(p);
        if (p.hysteria2 && input.dataset.key === 'hysteria2.obfs')
          updateHysteriaFields(p);
        if (
          (p.naive || p.trusttunnel) &&
          /^(naive|trusttunnel)\.(quic|antiDpi)$/.test(input.dataset.key)
        )
          updateProxyFields(p);
      }),
    );
    f.querySelectorAll('[data-key$=".alpn"]').forEach(setupALPN);
    // Immediate syntax checks supplement server-side validation.
    f.querySelectorAll('[data-key$=".server"]').forEach((input) => {
      const check = () => {
        const v = input.value;
        const invalid =
          !v ||
          v !== v.trim() ||
          /[^a-zA-Z0-9.:-]/.test(v) ||
          v.includes('://') ||
          v.includes('..') ||
          v.length > 253;
        input.setCustomValidity(
          invalid
            ? 'Укажите IPv4, IPv6 или ASCII DNS-имя (IDN в формате punycode) без порта и пути.'
            : '',
        );
      };
      input.required = true;
      input.addEventListener('input', check);
      check();
    });
    f.querySelectorAll('[data-key$=".port"]').forEach((input) => {
      input.min = '1';
      input.max = '65535';
      input.step = '1';
      input.required = true;
    });
    const uuid = f.querySelector(
      '[data-key="vless.uuid"], [data-key="vmess.uuid"], [data-key="tuic.uuid"]',
    );
    if (uuid) {
      uuid.required = true;
      uuid.pattern =
        '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}';
      uuid.title = 'UUID: xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx';
    }
    for (const k of [
      'tuic.password',
      'trojan.password',
      'anytls.password',
      'hysteria2.password',
      'mieru.username',
      'mieru.password',
      'trusttunnel.username',
      'trusttunnel.password',
    ]) {
      const el = f.querySelector(`[data-key="${k}"]`);
      if (el) el.required = true;
    }
    for (const [key, min, max] of [
      ['kcp_mtu', 576, 1460],
      ['kcp_tti', 10, 100],
      ['kcp_uplink', 1, 1000],
      ['kcp_downlink', 1, 1000],
      ['kcp_read_buffer', 1, 32],
      ['kcp_write_buffer', 1, 32],
    ]) {
      const el = f.querySelector(`[data-key$=".extra.${key}"]`);
      if (el) {
        el.inputMode = 'numeric';
        el.pattern = '[0-9]*';
        el.title = `Пусто или целое число ${min}–${max}`;
        el.addEventListener('input', () => {
          const v = el.value.trim(),
            n = Number(v);
          el.setCustomValidity(
            !v || (/^[0-9]+$/.test(v) && n >= min && n <= max) ? '' : el.title,
          );
        });
      }
    }
    const mtu = f.querySelector('[data-key="mieru.mtu"]');
    if (mtu) {
      mtu.min = '1280';
      mtu.max = '1400';
      mtu.step = '1';
    }
    for (const k of [
      'naive.insecureConcurrency',
      'hysteria2.upMbps',
      'hysteria2.downMbps',
      'hysteria2.geckoMinPacketSize',
      'hysteria2.geckoMaxPacketSize',
      'anytls.minIdleSession',
      'trusttunnel.cwnd',
      'trusttunnel.multiplexMaxConnections',
      'trusttunnel.multiplexMinStreams',
      'trusttunnel.multiplexMaxStreams',
    ]) {
      const el = f.querySelector(`[data-key="${k}"]`);
      if (el) {
        el.min = '0';
        el.step = '1';
      }
    }
    if (p.vmess) updateVMessTransport(p);
    if (p.vless || p.trojan) groupVlessFields(p);
    if (p.naive || p.trusttunnel) groupProxyFields(p);
    if (p.mieru) groupMieruFields(p);
    if (p.tuic) groupTUICFields(p);
    if (p.hysteria2) {
      groupHysteriaFields(p);
      updateHysteriaFields(p);
    }
    if (p.vless || p.trojan) updateVlessFields(p);
    if (p.naive || p.trusttunnel) updateProxyFields(p);
    addProfileHelp(f);
    $('editExtras').innerHTML = p.vmess
      ? '<p class="hint">VMess: auto использует AES-128-GCM. Укажите TLS и настройки транспорта как на сервере; режим none не заменяет TLS. Поддерживаются ссылки vmess:// в формате Base64 JSON v2.</p>'
      : p.vless || p.trojan
        ? '<div class="vless-hint hint" id="vlessTransportHint"></div><div class="profile-warning-list hidden" id="vlessFlowWarning" role="status" aria-live="polite"></div>'
        : p.mieru
          ? `<div class="binding-section"><h2>Transport &amp; Ports</h2><p class="hint">Все указанные порты и диапазоны выбранного транспорта передаются ядру. Они должны совпадать с настройками сервера.</p><label>Transport<select id="mieruTransport"><option value="TCP">TCP</option><option value="UDP">UDP</option></select></label><p class="hint" id="mieruLegacyWarning"></p><div id="mieruBindings"></div><button type="button" class="small ghost" id="addMieruBinding">＋ Добавить порт или диапазон</button></div><div class="pattern-section"><h2>Traffic pattern</h2><p class="hint">Mieru 3.41.0: клиент и сервер могут задавать traffic pattern независимо. Low entropy требует поддержки на принимающей стороне. Пустой Base64 — настройки ядра по умолчанию, а не гарантия отключения функций.</p><label>Base64 protobuf<textarea id="patternRaw" rows="2">${esc(p.mieru.trafficPattern || '')}</textarea></label><button type="button" class="small ghost" id="patternDecode">Разобрать и редактировать</button><p id="patternMessage" class="hint"></p><div id="patternFields" class="grid2"></div></div>`
          : p.naive
            ? '<p class="hint">UDP over TCP использует UoT v2 и требует поддержки серверной стороны. Без UoT Naive передаёт только TCP. Эта настройка сохраняется в панели и не входит в обычную Naive-ссылку.</p>'
            : p.trusttunnel
              ? '<p class="hint">Параметры ссылки DNS upstreams, TLS profile и client random хранятся для экспорта, но это ядро не применяет их к outbound.</p>'
              : '';
    if (p.vless || p.trojan) updateVlessFields(p);
    if (p.mieru) {
      $('editFields').insertBefore(
        $('editExtras').querySelector('.binding-section'),
        $('editFields').querySelectorAll('.mieru-section')[1],
      );
      renderMieruBindings(p);
      $('mieruTransport').onchange = (e) => {
        const m = p.mieru,
          protocol = e.target.value;
        let i = m.bindings.findIndex((b) => b.protocol === protocol);
        if (i < 0) {
          m.bindings.push({ protocol, port: '' });
          i = m.bindings.length - 1;
        }
        m.activeBinding = i;
        renderMieruBindings(p);
      };
      $('addMieruBinding').onclick = () => {
        const m = p.mieru;
        m.bindings.push({
          protocol: m.bindings[m.activeBinding]?.protocol || 'TCP',
          port: '',
        });
        renderMieruBindings(p);
      };
      $('patternDecode').onclick = loadPattern;
      $('patternRaw').oninput = () => {
        patternGeneration++;
        patternReady = false;
        patternDirty = false;
        $('patternFields').innerHTML = '';
        $('patternMessage').textContent =
          'Нажмите «Разобрать и редактировать», чтобы изменить отдельные поля.';
      };
      loadPattern();
    }
  }
  function groupTUICFields(p) {
    const root = $('editFields');
    root.classList.add('hy2-editor');
    const section = (title, keys, hint) => {
      const box = document.createElement('section');
      box.className = 'hy2-section';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const key of keys) {
        const el = root.querySelector(`[data-key="tuic.${key}"]`);
        if (el) grid.append(el.closest('label'));
      }
      if (hint) {
        const t = document.createElement('p');
        t.className = 'hint';
        t.textContent = hint;
        box.append(t);
      }
      root.append(box);
    };
    section('Connection', ['server', 'port', 'uuid', 'password']);
    section(
      'TLS',
      ['sni', 'alpn', 'fingerprint', 'insecure'],
      'ALPN должен совпадать с настройками сервера; можно выбрать несколько значений в нужном порядке.',
    );
    section('Transport', ['congestionControl', 'udpRelayMode']);
    section(
      'Advanced',
      ['zeroRttHandshake', 'idleTimeout', 'heartbeat'],
      'Время указывайте с единицей, например 15s. 0-RTT может быть уязвим к повтору данных и требует поддержки сервером.',
    );
  }
  function groupMieruFields(p) {
    const root = $('editFields');
    root.classList.add('mieru-editor');
    const section = (title, keys) => {
      const box = document.createElement('section');
      box.className = 'mieru-section';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const key of keys) {
        const field = root.querySelector(`[data-key="mieru.${key}"]`);
        if (field) grid.append(field.closest('label'));
      }
      root.append(box);
    };
    section('Connection', ['server', 'username', 'password']);
    section('Advanced', ['profile', 'mtu', 'multiplexing', 'handshakeMode']);
  }
  function groupProxyFields(p) {
    const kind = p.naive ? 'naive' : 'trusttunnel',
      root = $('editFields');
    root.classList.add('hy2-editor');
    const section = (title, keys, hint) => {
      const box = document.createElement('section');
      box.className = 'hy2-section';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const key of keys) {
        const el = root.querySelector(`[data-key="${kind}.${key}"]`);
        if (el) grid.append(el.closest('label'));
      }
      if (hint) {
        const t = document.createElement('p');
        t.className = 'hint';
        t.textContent = hint;
        box.append(t);
      }
      root.append(box);
    };
    section('Connection', ['server', 'port', 'username', 'password']);
    section('TLS', [
      'sni',
      'certificate',
      ...(p.naive ? ['certificatePath'] : ['insecure']),
    ]);
    if (p.naive)
      section(
        'Advanced',
        [
          'insecureConcurrency',
          'quic',
          'quicCongestionControl',
          'udpOverTcp',
          'extraHeadersText',
          'extra.ech',
        ],
        'Extra Headers: одна строка Header: value. UDP over TCP v2 требует поддержки сервером.',
      );
    else
      section(
        'Advanced',
        [
          'antiDpi',
          'healthCheck',
          'quic',
          'congestionController',
          'cwnd',
          'disablePathMtuDiscovery',
          'multiplexEnabled',
          'multiplexMaxConnections',
          'multiplexMinStreams',
          'multiplexMaxStreams',
        ],
        'TLS Fragment применяется только при HTTP/2 (TCP), не при QUIC. CWND и Path MTU применяются только при QUIC. Параметры Multiplex применяются при его включении; 0 — настройка ядра по умолчанию.',
      );
  }
  function updateProxyFields(p) {
    const kind = p.naive ? 'naive' : 'trusttunnel',
      v = p[kind];
    const el = $('editFields').querySelector(
      `[data-key="${kind}.${p.naive ? 'quicCongestionControl' : 'congestionController'}"]`,
    );
    if (el) el.closest('label').classList.toggle('hidden', !v.quic);
  }
  function groupHysteriaFields(p) {
    const root = $('editFields');
    root.classList.add('hy2-editor');
    const section = (title, keys, hint) => {
      const box = document.createElement('section');
      box.className = 'hy2-section';
      const h = document.createElement('h3');
      h.textContent = title;
      box.append(h);
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(grid);
      for (const key of keys) {
        const field = root.querySelector(`[data-key="hysteria2.${key}"]`);
        if (field) grid.append(field.closest('label'));
      }
      if (hint) {
        const text = document.createElement('p');
        text.className = 'hint';
        text.textContent = hint;
        box.append(text);
      }
      root.append(box);
    };
    section('Connection', ['server', 'port', 'password']);
    section(
      'TLS',
      ['sni', 'alpn', 'fingerprint', 'insecure'],
      'Hysteria2 использует TLS; отключение проверки сертификата снижает безопасность.',
    );
    section(
      'Port Hopping',
      ['ports', 'hopInterval', 'hopIntervalMax'],
      'Укажите порты и диапазоны через запятую, например 1000-2000,3000-4000. Если заполнено, поле Port не используется.',
    );
    section(
      'Bandwidth Limits',
      ['upMbps', 'downMbps', 'bbrProfile'],
      'Upload и Download влияют на алгоритм в разных направлениях. Upload — от клиента к серверу: пусто или 0 означает BBR независимо от Download; указанная скорость может включить Brutal. Download передаётся серверу и влияет на отправку от сервера к клиенту: без скорости обычно используется BBR, с заданной — Brutal. Сервер может переопределить выбор, ограничить скорость или отклонить подключение. BBR измеряет канал сам; BBR Profile действует только при BBR (Default — Standard).',
    );
    section(
      'Obfuscation',
      ['obfs', 'obfsPassword', 'geckoMinPacketSize', 'geckoMaxPacketSize'],
      'Параметры Gecko должны соответствовать серверу. 0 или пусто — значения ядра: min 512, max 1200. Размеры Gecko могут входить в ссылку; BBR Profile сохраняется только в профиле панели.',
    );
    const advanced = document.createElement('details');
    advanced.className = 'hy2-section hy2-advanced';
    const summary = document.createElement('summary');
    summary.textContent = 'Дополнительно';
    const grid = document.createElement('div');
    grid.className = 'grid2';
    advanced.append(summary, grid);
    for (const key of ['idleTimeout', 'keepAlivePeriod']) {
      const field = root.querySelector(`[data-key="hysteria2.${key}"]`);
      if (field) grid.append(field.closest('label'));
    }
    root.append(advanced);
  }
  function updateHysteriaFields(p) {
    const obfs = p.hysteria2.obfs || '';
    for (const key of [
      'obfsPassword',
      'geckoMinPacketSize',
      'geckoMaxPacketSize',
    ]) {
      const field = $('editFields').querySelector(
        `[data-key="hysteria2.${key}"]`,
      );
      if (field)
        field
          .closest('label')
          .classList.toggle(
            'hidden',
            key === 'obfsPassword' ? !obfs : obfs !== 'gecko',
          );
    }
  }
  function groupVlessFields(p) {
    const kind = p.vless ? 'vless' : 'trojan';
    const root = $('editFields');
    root.classList.add('vless-editor');
    const section = (title, keys) => {
      const box = document.createElement('section');
      box.className = 'vless-section';
      const h = document.createElement('h3');
      h.textContent = title;
      box.append(h);
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(grid);
      for (const key of keys) {
        const field = root.querySelector(`[data-key="${kind}.${key}"]`);
        if (field) grid.append(field.closest('label'));
      }
      root.append(box);
      return box;
    };
    const connection = section(
      'Connection',
      p.vless
        ? ['server', 'port', 'uuid', 'flow', 'extra.encryption']
        : ['server', 'port', 'password'],
    );
    if (p.vless) {
      const hint = document.createElement('p');
      hint.className = 'hint';
      hint.textContent =
        'Encryption: пусто или none — выключено. Вставьте клиентское значение encryption с сервера целиком; не путайте с серверным decryption. Совместимость TLS, Vision, UDP и нестандартных режимов зависит от сервера и отдельно не проверена. 0-RTT может допускать повтор данных.';
      connection.append(hint);
    }
    const tls = section('TLS', [
      'security',
      'sni',
      'fingerprint',
      'insecure',
      'alpn',
    ]);
    const reality = document.createElement('div');
    reality.className = 'vless-reality';
    reality.id = 'vlessRealityBlock';
    reality.innerHTML = '<h3>REALITY</h3><div class="grid2"></div>';
    for (const key of [
      'publicKey',
      'shortId',
      'extra.support-x25519mlkem768',
    ]) {
      const field = root.querySelector(`[data-key="${kind}.${key}"]`);
      if (field) reality.querySelector('.grid2').append(field.closest('label'));
    }
    tls.append(reality);
    const trans = section('Transport', [
      'network',
      'host',
      'path',
      'serviceName',
      'mode',
      'extra.xhttp_extra',
      'extra.kcp_seed',
      'extra.kcp_header_type',
      'extra.kcp_mtu',
      'extra.kcp_tti',
      'extra.kcp_uplink',
      'extra.kcp_downlink',
      'extra.kcp_read_buffer',
      'extra.kcp_write_buffer',
      'extra.kcp_congestion',
    ]);
    const select = trans.querySelector(`[data-key="${kind}.network"]`);
    const label = select.closest('label');
    label.classList.add('vless-native-transport');
    const tabs = document.createElement('div');
    tabs.className = 'transport-tabs';
    tabs.setAttribute('role', 'group');
    tabs.setAttribute('aria-label', 'Transport');
    for (const opt of select.options) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.textContent = opt.textContent;
      btn.dataset.transport = opt.value;
      btn.onclick = () => {
        select.value = opt.value;
        select.dispatchEvent(new Event('change', { bubbles: true }));
      };
      tabs.append(btn);
    }
    trans.insertBefore(tabs, trans.querySelector('.grid2'));
  }
  function updateVMessTransport(p) {
    const network = p.vmess.network || 'tcp';
    for (const [key, show] of Object.entries({
      host: network === 'ws' || network === 'httpupgrade',
      path: network === 'ws' || network === 'httpupgrade',
      serviceName: network === 'grpc',
    })) {
      const input = $('editFields').querySelector(`[data-key="vmess.${key}"]`);
      if (input) input.closest('label').classList.toggle('hidden', !show);
    }
  }
  function updateVlessFields(p) {
    const kind = p.vless ? 'vless' : 'trojan',
      v = p[kind];
    const network = v.network || 'tcp';
    const visible = {
      'vless.host': ['ws', 'http', 'h2', 'httpupgrade', 'xhttp'],
      'vless.path': ['ws', 'http', 'h2', 'httpupgrade', 'xhttp'],
      'vless.serviceName': ['grpc'],
      'vless.mode': ['xhttp'],
      'vless.extra.xhttp_extra': ['xhttp'],
      ...Object.fromEntries(
        [
          'kcp_seed',
          'kcp_header_type',
          'kcp_mtu',
          'kcp_tti',
          'kcp_uplink',
          'kcp_downlink',
          'kcp_read_buffer',
          'kcp_write_buffer',
          'kcp_congestion',
        ].map((k) => ['vless.extra.' + k, ['mkcp']]),
      ),
    };
    for (const [key, networks] of Object.entries(visible)) {
      const input = $('editFields').querySelector(
        `[data-key="${key.replace('vless.', kind + '.')}"]`,
      );
      if (input) {
        input
          .closest('label')
          .classList.toggle('hidden', !networks.includes(network));
        if (key.includes('.extra.kcp_'))
          input.disabled = !networks.includes(network);
      }
    }
    if (p.vless || p.trojan) {
      const security = v.security || (p.trojan ? 'tls' : 'none');
      $('vlessRealityBlock')?.classList.toggle(
        'hidden',
        security !== 'reality',
      );
      for (const key of [
        'sni',
        'fingerprint',
        'insecure',
        'alpn',
        'publicKey',
        'shortId',
      ]) {
        const el = $('editFields').querySelector(`[data-key="${kind}.${key}"]`);
        if (el)
          el.closest('label').classList.toggle(
            'hidden',
            security === 'none' ||
              (['publicKey', 'shortId'].includes(key) &&
                security !== 'reality'),
          );
      }
      document.querySelectorAll('.transport-tabs button').forEach((b) => {
        const active = b.dataset.transport === network;
        b.classList.toggle('active', active);
        b.setAttribute('aria-pressed', String(active));
      });
    }
    const hint = $('vlessTransportHint');
    if (hint)
      hint.textContent =
        network === 'mkcp'
          ? 'mKCP использует UDP. Для современного Xray требуется совместимый mkcp-legacy с Header none; другие Header требуют совпадения с сервером и отдельно не проверены. Seed должен совпадать. REALITY и другие UDP-маски не поддерживаются. Пустые числовые поля — значения ядра по умолчанию. mKCP не заменяет TLS.'
          : 'Показаны настройки выбранного транспорта. Скрытые параметры сохраняются в профиле, но не применяются для другого транспорта.';
    const warn = $('vlessFlowWarning');
    if (warn) {
      const vision = (v.flow || '').startsWith('xtls-rprx-vision');
      let messages = [];
      if (network === 'mkcp' && v.security === 'reality')
        messages.push('mKCP несовместим с REALITY.');
      if (vision && network !== 'tcp')
        messages.push(
          'XTLS Vision обычно используют с TCP; проверьте совместимость транспорта и сервера.',
        );
      if (vision && !['tls', 'reality'].includes(v.security))
        messages.push(
          'XTLS Vision требует совместимой TLS/REALITY-конфигурации.',
        );
      if (p.vless && v.security === 'reality' && !v.fingerprint)
        messages.push(
          'Для REALITY требуется uTLS fingerprint; выберите, например, chrome.',
        );
      if (p.vless && v.security === 'reality' && !v.publicKey)
        messages.push('Для REALITY требуется Public Key.');
      if (v.flow && !['xtls-rprx-vision'].includes(v.flow))
        messages.push(
          'Неизвестный flow сохранён из профиля; совместимость с ядром не гарантирована.',
        );
      warn.replaceChildren(
        ...messages.map((message) => {
          const badge = document.createElement('span');
          badge.className = 'profile-warning-badge';
          badge.textContent = message;
          return badge;
        }),
      );
      warn.classList.toggle('hidden', !messages.length);
    }
  }
  function renderMieruBindings(p) {
    const m = p.mieru;
    if (!Array.isArray(m.bindings)) m.bindings = [];
    if (
      !Number.isInteger(m.activeBinding) ||
      m.activeBinding < 0 ||
      m.activeBinding >= m.bindings.length
    )
      m.activeBinding = 0;
    if (!m.bindings.length) m.bindings.push({ protocol: 'TCP', port: '' });
    const protocol = m.bindings[m.activeBinding].protocol,
      root = $('mieruBindings');
    $('mieruTransport').value = protocol;
    const list = m.bindings
      .map((b, i) => ({ b, i }))
      .filter((x) => x.b.protocol === protocol);
    const other = m.bindings.filter(
      (b) => b.protocol !== protocol && b.port,
    ).length;
    const legacy =
      !m.useAllBindings && list.length > 1
        ? 'После сохранения будут использоваться все порты выбранного транспорта. До сохранения работает только ранее выбранная пара. '
        : '';
    $('mieruLegacyWarning').textContent =
      legacy +
      (other
        ? 'Порты другого транспорта сохранены в профиле, но не используются до переключения транспорта.'
        : '');
    root.innerHTML = list
      .map(
        ({ b, i }, j) =>
          `<div class="binding-row port-row" data-binding="${i}"><label>Port / Range ${j + 1}<input data-binding-field="port" value="${esc(b.port || '')}" placeholder="443 или 2000-2010" autocomplete="off"></label><button type="button" class="small danger binding-remove" ${list.length === 1 ? 'disabled title="Нужен хотя бы один порт"' : ''}>Удалить</button></div>`,
      )
      .join('');
    root.querySelectorAll('.binding-row').forEach((row) => {
      const i = Number(row.dataset.binding);
      row.querySelector('[data-binding-field=port]').oninput = (e) => {
        m.bindings[i].port = e.target.value.trim();
      };
      row.querySelector('.binding-remove').onclick = () => {
        if (list.length <= 1) return;
        m.bindings.splice(i, 1);
        if (m.activeBinding === i)
          m.activeBinding = m.bindings.findIndex(
            (b) => b.protocol === protocol,
          );
        else if (m.activeBinding > i) m.activeBinding--;
        renderMieruBindings(p);
      };
    });
  }
  function validateMieruBindings(m) {
    if (!Array.isArray(m.bindings) || !m.bindings.length)
      return 'Добавьте хотя бы одну пару транспорта и порта.';
    if (
      !Number.isInteger(m.activeBinding) ||
      m.activeBinding < 0 ||
      m.activeBinding >= m.bindings.length
    )
      return 'Выберите активную пару.';
    for (let i = 0; i < m.bindings.length; i++) {
      const b = m.bindings[i],
        match = /^(\d+)(?:-(\d+))?$/.exec(b.port || '');
      if (!['TCP', 'UDP'].includes(b.protocol))
        return `Пара ${i + 1}: выберите TCP или UDP.`;
      if (
        !match ||
        Number(match[1]) < 1 ||
        Number(match[1]) > 65535 ||
        (match[2] &&
          (Number(match[2]) < Number(match[1]) || Number(match[2]) > 65535))
      )
        return `Пара ${i + 1}: укажите порт от 1 до 65535 или диапазон, например 2000-2010.`;
    }
    return '';
  }
  async function loadPattern() {
    const generation = ++patternGeneration,
      raw = $('patternRaw').value.trim();
    patternReady = false;
    patternDirty = false;
    $('patternFields').innerHTML = '';
    $('patternMessage').textContent = 'Разбираем…';
    try {
      const result = await api('/api/traffic-pattern', {
        method: 'POST',
        body: JSON.stringify({ action: 'decode', encoded: raw }),
      });
      if (
        generation !== patternGeneration ||
        !$('patternFields') ||
        $('patternRaw').value.trim() !== raw
      )
        return;
      const p = result.pattern || {},
        tcp = p.tcpFragment || {},
        nonce = p.nonce || {},
        padding = p.padding || {},
        entropy = p.lowEntropy || {};
      const opts = (v, choices) =>
        choices
          .map(
            ([value, label]) =>
              `<option value="${value}" ${String(v ?? '') === value ? 'selected' : ''}>${label}</option>`,
          )
          .join('');
      const tri = [
        ['', 'Default'],
        ['true', 'True'],
        ['false', 'False'],
      ];
      const rotations = [
        ['', 'Default'],
        ['LOW_ENTROPY_MASK_NO_ROTATION', 'No rotation'],
        ...Array.from({ length: 15 }, (_, i) => [
          `LOW_ENTROPY_MASK_ROTATE_RIGHT_${i + 1}`,
          `Right ${i + 1}`,
        ]),
        ...Array.from({ length: 15 }, (_, i) => [
          `LOW_ENTROPY_MASK_ROTATE_LEFT_${i + 1}`,
          `Left ${i + 1}`,
        ]),
      ];
      $('patternFields').innerHTML =
        `<label>Seed (int32)<input id="tpSeed" type="number" min="-2147483648" max="2147483647" value="${esc(p.seed ?? '')}"></label><label>Unlock All<select id="tpUnlock">${opts(p.unlockAll, tri)}</select></label><label>TCP fragmentation<select id="tpFragment">${opts(tcp.enable, tri)}</select></label><label>Max Sleep (ms, 0–100)<input id="tpSleep" type="number" min="0" max="100" value="${esc(tcp.maxSleepMs ?? '')}"></label><label>Fragment Target<select id="tpFragTarget">${opts(
          tcp.target,
          [
            ['', 'Default'],
            ['TCP_FRAGMENT_TARGET_SESSION', 'Session'],
            ['TCP_FRAGMENT_TARGET_FIRST_WRITE', 'First write'],
          ],
        )}</select></label><label>Fragment Min Len (0–1024)<input id="tpFragMin" type="number" min="0" max="1024" value="${esc(tcp.minLen ?? '')}"></label><label>Fragment Max Len (0–1024)<input id="tpFragMax" type="number" min="0" max="1024" value="${esc(tcp.maxLen ?? '')}"></label><label>Max Fragments (0 or 2–16)<input id="tpFragCount" type="number" min="0" max="16" value="${esc(tcp.maxFragments ?? '')}"></label><label>Nonce Type<select id="tpNonce">${opts(
          nonce.type,
          [
            ['', 'Default'],
            ['NONCE_TYPE_RANDOM', 'Random'],
            ['NONCE_TYPE_PRINTABLE', 'Printable'],
            ['NONCE_TYPE_PRINTABLE_SUBSET', 'Printable subset'],
            ['NONCE_TYPE_FIXED', 'Fixed'],
          ],
        )}</select></label><label>Apply to All UDP Packets<select id="tpAllUdp">${opts(nonce.applyToAllUDPPacket, tri)}</select></label><label>Min Length (0–12)<input id="tpMin" type="number" min="0" max="12" value="${esc(nonce.minLen ?? '')}"></label><label>Max Length (0–12)<input id="tpMax" type="number" min="0" max="12" value="${esc(nonce.maxLen ?? '')}"></label><label class="pattern-wide">Fixed Nonce Prefixes (hex)<textarea id="tpHex" rows="3">${esc((nonce.customHexStrings || []).join('\n'))}</textarea></label><label>Max Middle Padding (0–255)<input id="tpPaddingMiddle" type="number" min="0" max="255" value="${esc(padding.maxMiddlePaddingLen ?? '')}"></label><label>Max End Padding (0–255)<input id="tpPaddingEnd" type="number" min="0" max="255" value="${esc(padding.maxEndPaddingLen ?? '')}"></label><label>Low Entropy<select id="tpEntropy">${opts(
          entropy.mode,
          [
            ['', 'Default'],
            ['LOW_ENTROPY_MODE_OFF', 'Off'],
            ['LOW_ENTROPY_MODE_32', '32 bits (×2)'],
            ['LOW_ENTROPY_MODE_40', '40 bits (×1.6)'],
            ['LOW_ENTROPY_MODE_48', '48 bits (×1.34)'],
            ['LOW_ENTROPY_MODE_56', '56 bits (×1.15)'],
          ],
        )}</select></label><label>Mask Rotation<select id="tpRotation">${opts(entropy.maskRotation, rotations)}</select></label><p class="hint pattern-wide">Low entropy увеличивает трафик и нагрузку на процессор; принимающая сторона должна поддерживать этот режим.</p>`;
      groupPatternFields();
      addPatternHelp();
      $('patternFields').oninput = () => {
        patternDirty = true;
      };
      $('patternFields').onchange = () => {
        patternDirty = true;
        updateNoncePatternFields();
      };
      updateNoncePatternFields();
      patternReady = true;
      $('patternMessage').textContent =
        'Изменения будут закодированы при сохранении.';
    } catch (err) {
      if (generation === patternGeneration && $('patternMessage'))
        $('patternMessage').textContent =
          err.message + ' Исходный base64 не изменён.';
    }
  }
  function groupPatternFields() {
    const root = $('patternFields');
    root.classList.remove('grid2');
    root.classList.add('pattern-groups');
    const section = (title, ids, hint) => {
      const box = document.createElement('section');
      box.className = 'pattern-subsection';
      const h = document.createElement('h3');
      h.textContent = title;
      const grid = document.createElement('div');
      grid.className = 'grid2';
      box.append(h, grid);
      for (const id of ids) {
        const input = $(id);
        if (input) grid.append(input.closest('label'));
      }
      if (hint) {
        const text = document.createElement('p');
        text.className = 'hint';
        text.textContent = hint;
        box.append(text);
      }
      root.append(box);
    };
    section(
      'Generation',
      ['tpSeed', 'tpUnlock'],
      'Одинаковые Seed и Unlock All дают одинаковые автоматически выбранные значения. Без Seed ядро выбирает случайное значение.',
    );
    section(
      'TCP Fragmentation',
      [
        'tpFragment',
        'tpSleep',
        'tpFragTarget',
        'tpFragMin',
        'tpFragMax',
        'tpFragCount',
      ],
      'Не влияет на UDP. Пустые поля выбирает ядро по Seed.',
    );
    section(
      'Nonce Prefix',
      ['tpNonce', 'tpAllUdp', 'tpMin', 'tpMax', 'tpHex'],
      'Значения скрытых полей сохраняются. Fixed без префиксов работает как Random; hex — по одному значению на строку, до 12 байт.',
    );
    section(
      'Padding',
      ['tpPaddingMiddle', 'tpPaddingEnd'],
      '0 отключает соответствующий padding; пусто оставляет выбор ядру.',
    );
    section(
      'Low Entropy',
      ['tpEntropy', 'tpRotation'],
      'Увеличивает объём трафика и нагрузку; принимающая сторона должна поддерживать этот режим.',
    );
    const seed = $('tpSeed');
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'small ghost';
    button.textContent = 'Random seed';
    button.onclick = () => {
      const a = new Uint32Array(1);
      crypto.getRandomValues(a);
      seed.value = String(a[0] & 0x7fffffff);
      patternDirty = true;
    };
    seed.closest('label').append(button);
  }
  function updateNoncePatternFields() {
    const kind = $('tpNonce')?.value || '';
    for (const id of ['tpMin', 'tpMax'])
      $(id)
        ?.closest('label')
        .classList.toggle(
          'hidden',
          kind === 'NONCE_TYPE_RANDOM' || kind === 'NONCE_TYPE_FIXED',
        );
    $('tpHex')
      ?.closest('label')
      .classList.toggle('hidden', kind !== 'NONCE_TYPE_FIXED');
  }
  function currentPattern() {
    const p = {},
      tcp = {},
      nonce = {};
    const number = (id, obj, key) => {
      const v = $(id).value.trim();
      if (v !== '') obj[key] = Number(v);
    };
    const boolean = (id, obj, key) => {
      const v = $(id).value;
      if (v !== '') obj[key] = v === 'true';
    };
    number('tpSeed', p, 'seed');
    boolean('tpUnlock', p, 'unlockAll');
    boolean('tpFragment', tcp, 'enable');
    number('tpSleep', tcp, 'maxSleepMs');
    if ($('tpFragTarget').value) tcp.target = $('tpFragTarget').value;
    number('tpFragMin', tcp, 'minLen');
    number('tpFragMax', tcp, 'maxLen');
    number('tpFragCount', tcp, 'maxFragments');
    if (Object.keys(tcp).length) p.tcpFragment = tcp;
    if ($('tpNonce').value) nonce.type = $('tpNonce').value;
    boolean('tpAllUdp', nonce, 'applyToAllUDPPacket');
    number('tpMin', nonce, 'minLen');
    number('tpMax', nonce, 'maxLen');
    const hex = $('tpHex').value.split(/\s+/).filter(Boolean);
    if (hex.length) nonce.customHexStrings = hex;
    if (Object.keys(nonce).length) p.nonce = nonce;
    const padding = {},
      entropy = {};
    number('tpPaddingMiddle', padding, 'maxMiddlePaddingLen');
    number('tpPaddingEnd', padding, 'maxEndPaddingLen');
    if (Object.keys(padding).length) p.padding = padding;
    if ($('tpEntropy').value) entropy.mode = $('tpEntropy').value;
    if ($('tpRotation').value) entropy.maskRotation = $('tpRotation').value;
    if (Object.keys(entropy).length) p.lowEntropy = entropy;
    return p;
  }
  function newManualProfile(type) {
    const p = {
      id: '',
      name:
        type === 'hysteria2'
          ? 'Hysteria2'
          : type === 'trusttunnel'
            ? 'TrustTunnel'
            : type === 'naive'
              ? 'NaiveProxy'
              : type.toUpperCase(),
      type,
      enabled: true,
      link: '',
    };
    const options = {
      vmess: {
        server: '',
        port: 443,
        uuid: '',
        alterId: 0,
        cipher: 'auto',
        security: 'tls',
        network: 'tcp',
      },
      vless: {
        server: '',
        port: 443,
        uuid: '',
        security: 'tls',
        network: 'tcp',
        extra: {},
      },
      trojan: {
        server: '',
        port: 443,
        password: '',
        security: 'tls',
        network: 'tcp',
        extra: {},
      },
      anytls: { server: '', port: 443, password: '' },
      tuic: { server: '', port: 443, uuid: '', password: '' },
      hysteria2: { server: '', port: 443, password: '' },
      mieru: {
        server: '',
        username: '',
        password: '',
        profile: 'default',
        bindings: [{ protocol: 'TCP', port: '' }],
        activeBinding: 0,
        useAllBindings: true,
      },
      naive: {
        server: '',
        port: 443,
        username: '',
        password: '',
        quic: false,
        udpOverTcp: false,
        extra: {},
      },
      trusttunnel: {
        server: '',
        port: 443,
        username: '',
        password: '',
        quic: false,
      },
    };
    if (!options[type]) throw new Error('Неизвестный протокол');
    p[type] = options[type];
    return p;
  }
  // Link fields expand to their contents; the enclosing dialog remains scrollable.
  function resizeLinkField(field) {
    if (!field || !field.getClientRects().length) return;
    field.style.height = 'auto';
    field.style.height =
      field.scrollHeight + field.offsetHeight - field.clientHeight + 'px';
  }
  function resizeVisibleLinks() {
    for (const id of ['links', 'editLink']) resizeLinkField($(id));
  }
  window.addEventListener('resize', resizeVisibleLinks);
  function openEdit(p) {
    editPreviousFocus = document.activeElement;
    editAppWasInert = $('app').inert;
    patternGeneration++;
    editRevision++;
    editDraft = structuredClone(p);
    patternDirty = false;
    patternReady = false;
    $('fillProfileMessage').textContent = '';
    $('fillProfileMessage').className = 'hint';
    $('editId').value = p.id;
    $('editName').value = p.name;
    $('editEnabled').checked = !!p.enabled;
    $('editLink').value = p.link || '';
    $('editTitle').textContent =
      (p.id ? 'Профиль: ' : 'Новый профиль: ') + p.type;
    const info = getProfileHelpUI().info(p.type);
    $('showProfileHelp').classList.toggle('hidden', !info);
    $('showProfileHelp').textContent = info
      ? 'Справка по ' + info.name
      : 'Справка по протоколу';
    $('editError').textContent = '';
    $('profileRisk').textContent = '';
    $('profileRisk').classList.add('hidden');
    fillEditFields(editDraft);
    updateProfileRisk(editDraft);
    profileDirty = false;
    $('editModal').classList.remove('hidden');
    $('app').inert = true;
    $('editModal').querySelector('.modal-card').scrollTop = 0;
    $('editName').focus();
    resizeLinkField($('editLink'));
  }
  async function closeEdit(force = false) {
    if (
      force !== true &&
      profileDirty &&
      !(await confirmPanel('Отменить несохранённые изменения профиля?', {
        title: 'Несохранённый профиль',
        accept: 'Отменить изменения',
      }))
    )
      return;
    patternGeneration++;
    editRevision++;
    profileDirty = false;
    $('editModal').classList.add('hidden');
    $('app').inert = editAppWasInert;
    const focusBack = editPreviousFocus;
    editPreviousFocus = null;
    if (
      focusBack?.isConnected &&
      !focusBack.disabled &&
      !focusBack.closest('.modal.hidden')
    )
      focusBack.focus();
    else $('showAdd')?.focus();
  }
  function applyParsedProfilePreview(draft, parsed, link) {
    patternGeneration++;
    patternReady = false;
    patternDirty = false;
    draft[draft.type] = structuredClone(parsed[parsed.type]);
    draft.link = link;
    fillEditFields(draft);
    updateProfileRisk(draft);
    profileDirty = true;
    editRevision++;
  }
  function profileRiskMessages(p) {
    const o = p?.[p.type];
    if (!o || !o.insecure) return [];
    if (
      ['vless', 'vmess', 'trojan'].includes(p.type) &&
      (!o.security || o.security === 'none')
    )
      return [];
    return [
      'Проверка сертификата отключена. Соединение может быть перехвачено.',
    ];
  }
  function updateProfileRisk(p) {
    const messages = profileRiskMessages(p);
    $('profileRisk').textContent = messages.join(' ');
    $('profileRisk').classList.toggle('hidden', !messages.length);
  }
  async function confirmApply(
    warnings = [],
    willRestart = !!getState().core?.running,
  ) {
    const restart = willRestart
      ? getState().platform === 'ubuntu'
        ? 'Если активная конфигурация изменится, ядро перезапустится и соединения прервутся. Настройки сторонних программ не изменятся.'
        : 'Если активная конфигурация изменится, ядро перезапустится, соединения прервутся, TUN-интерфейсы временно исчезнут. Настройки сторонних программ не изменятся; системные маршруты, созданные ядром, могут временно исчезнуть.'
      : '';
    if (!restart && !warnings.length) return true;
    return await confirmPanel(
      [...warnings, restart, 'Продолжить?'].filter(Boolean).join('\n\n'),
      {
        title: warnings.length
          ? 'Проверьте предупреждение'
          : 'Применить изменения',
        accept: 'Применить',
      },
    );
  }
  function clearFieldIssue(input) {
    if (!input || !input.matches?.('input,select,textarea')) return;
    input.removeAttribute('aria-invalid');
    const label = input.closest('label');
    if (label) label.querySelector(':scope > .validation-field')?.remove();
    else if (input.nextElementSibling?.classList.contains('validation-field'))
      input.nextElementSibling.remove();
  }
  function showFieldIssue(input, message) {
    if (!input) return;
    clearFieldIssue(input);
    input.setAttribute('aria-invalid', 'true');
    const msg = document.createElement('small');
    msg.className = 'validation-field';
    msg.textContent = message;
    const label = input.closest('label');
    if (label) label.append(msg);
    else input.insertAdjacentElement('afterend', msg);
  }
  function validationText(input) {
    const v = input.validity,
      key = input.dataset.key || '';
    if (key.endsWith('.uuid'))
      return 'UUID: 32 шестнадцатеричных символа (0–9, a–f) с дефисами в формате xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx. Например: 123e4567-e89b-12d3-a456-426614174000.';
    if (v.customError) return input.validationMessage;
    if (input.type === 'number') {
      const min = input.getAttribute('min'),
        max = input.getAttribute('max'),
        step = input.getAttribute('step');
      let range =
        min !== null && max !== null
          ? ` от ${min} до ${max}`
          : min !== null
            ? ` не меньше ${min}`
            : max !== null
              ? ` не больше ${max}`
              : '';
      let kind = !step || step === '1' ? 'целое число' : 'число';
      if (v.valueMissing) return `Обязательное поле: введите ${kind}${range}.`;
      if (v.badInput || v.rangeUnderflow || v.rangeOverflow || v.stepMismatch) {
        let extra =
          step && step !== '1' && step !== 'any'
            ? `; допустимый шаг ${step}`
            : '';
        return `Введите ${kind}${range}${extra}.`;
      }
    }
    if (v.valueMissing) return 'Обязательное поле: укажите значение.';
    if (v.patternMismatch)
      return (
        input.title || 'Неверный формат. Проверьте подсказку у этого поля.'
      );
    if (v.tooLong) return `Максимальная длина: ${input.maxLength} символов.`;
    if (v.tooShort) return `Минимальная длина: ${input.minLength} символов.`;
    if (v.typeMismatch && input.type === 'email')
      return 'Введите адрес электронной почты, например name@example.com.';
    if (v.typeMismatch && input.type === 'url')
      return 'Введите полный адрес, например https://example.com.';
    return input.validationMessage || 'Проверьте значение этого поля.';
  }

  function showProfileServerError(message, p) {
    $('editError').textContent = message;
    const t = String(message).toLowerCase();
    let key = '';
    if (t.includes('vless encryption')) key = 'extra.encryption';
    else if (t.includes('uuid')) key = 'uuid';
    else if (t.includes('short id')) key = 'shortId';
    else if (t.includes('public key')) key = 'publicKey';
    else if (t.includes('fingerprint')) key = 'fingerprint';
    else if (t.includes('sni:')) key = 'sni';
    else if (t.includes('alpn:')) key = 'alpn';
    else if (t.includes('server:')) key = 'server';
    else if (t.includes('port:')) key = 'port';
    else if (t.includes('alterid')) key = 'alterId';
    else if (t.includes('ca certificate')) key = 'certificate';
    if (key) {
      const input = $('editFields').querySelector(
        `[data-key="${p.type}.${key}"]`,
      );
      if (input && !input.closest('label')?.classList.contains('hidden'))
        showFieldIssue(input, message);
    }
  }

  function busyLabel(button, text) {
    if (!button || button.classList.contains('profile-toggle')) return () => {};
    const old = button.textContent;
    button.textContent = text;
    return () => {
      button.textContent = old;
    };
  }

  return Object.freeze({
    inboundHelp,
    addFieldHelp,
    addInboundHelp,
    validateMieruBindings,
    currentPattern,
    newManualProfile,
    resizeLinkField,
    openEdit,
    closeEdit,
    applyParsedProfilePreview,
    profileRiskMessages,
    updateProfileRisk,
    confirmApply,
    clearFieldIssue,
    showFieldIssue,
    validationText,
    showProfileServerError,
    busyLabel,
    getDraft: () => editDraft,
    getRevision: () => editRevision,
    isDirty: () => profileDirty,
    isPatternDirty: () => patternDirty,
    isPatternReady: () => patternReady,
    markLinkEdited: () => {
      editRevision++;
      profileDirty = true;
    },
    markFieldEdited: () => {
      editRevision++;
      profileDirty = true;
    },
  });
}
const profileEditorUI = createProfileEditorUI({
  $,
  api,
  confirmPanel,
  esc,
  getProfileHelpUI: () => profileHelpUI,
  getState: () => state,
});
const {
  inboundHelp,
  addFieldHelp,
  addInboundHelp,
  validateMieruBindings,
  currentPattern,
  newManualProfile,
  resizeLinkField,
  openEdit,
  closeEdit,
  applyParsedProfilePreview,
  profileRiskMessages,
  updateProfileRisk,
  confirmApply,
  clearFieldIssue,
  showFieldIssue,
  validationText,
  showProfileServerError,
  busyLabel,
} = profileEditorUI;
