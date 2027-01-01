// Protocol help owns its modal focus and inert state.
function createProfileHelpUI({ $, getDraft }) {
  function profileHelpInfo(type) {
    return (
      {
        vless: { id: 'vless', name: 'VLESS' },
        trojan: { id: 'trojan', name: 'Trojan' },
        anytls: { id: 'anytls', name: 'AnyTLS' },
        hysteria2: { id: 'hysteria2', name: 'Hysteria2' },
        tuic: { id: 'tuic', name: 'TUIC' },
        mieru: { id: 'mieru', name: 'Mieru' },
        naive: { id: 'naiveproxy', name: 'NaiveProxy' },
        trusttunnel: { id: 'trusttunnel', name: 'TrustTunnel' },
      }[type] || null
    );
  }
  let helpPreviousFocus = null,
    helpPreviousInert = false;
  function openProfileHelp() {
    const info = profileHelpInfo(getDraft()?.type),
      source = info && $('help-' + info.id);
    if (!source) return;
    const copy = source.cloneNode(true);
    copy.removeAttribute('id');
    copy.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'));
    copy.querySelectorAll('.help-crosslink').forEach((el) => el.remove());
    copy.open = true;
    const common = document
      .querySelector('#protocolHelpReference .common-guide')
      ?.cloneNode(true);
    if (common) {
      common.removeAttribute('id');
      common.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'));
      common.open = false;
    }
    const sharedTransport =
      info.id === 'vless' || info.id === 'trojan'
        ? document
            .querySelector('#protocolHelpReference .transport-guide')
            ?.cloneNode(true)
        : null;
    if (sharedTransport) {
      sharedTransport.removeAttribute('id');
      sharedTransport
        .querySelectorAll('[id]')
        .forEach((el) => el.removeAttribute('id'));
      sharedTransport.open = false;
    }
    const content = $('profileHelpContent');
    content.replaceChildren(
      copy,
      ...(sharedTransport ? [sharedTransport] : []),
      ...(common ? [common] : []),
    );
    $('profileHelpTitle').textContent = 'Справка по ' + info.name;
    helpPreviousFocus = document.activeElement;
    helpPreviousInert = $('editModal').inert;
    $('editModal').inert = true;
    $('profileHelpModal').classList.remove('hidden');
    $('profileHelpModal').querySelector('.modal-card').scrollTop = 0;
    $('closeProfileHelp').focus();
  }
  function closeProfileHelp() {
    if ($('profileHelpModal').classList.contains('hidden')) return;
    $('profileHelpModal').classList.add('hidden');
    $('editModal').inert = helpPreviousInert;
    if (helpPreviousFocus?.isConnected) helpPreviousFocus.focus();
    helpPreviousFocus = null;
  }
  function initProfileHelp() {
    $('showProfileHelp').onclick = openProfileHelp;
    $('closeProfileHelp').onclick = closeProfileHelp;
    $('profileHelpModal').onclick = (e) => {
      if (e.target === $('profileHelpModal')) closeProfileHelp();
    };
    $('profileHelpModal').addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        closeProfileHelp();
        return;
      }
      if (e.key === 'Tab') {
        const nodes = [
          ...$('profileHelpModal').querySelectorAll(
            'button:not([disabled]),a[href],summary,[tabindex]:not([tabindex="-1"])',
          ),
        ].filter((x) => x.getClientRects().length);
        if (!nodes.length) return;
        const first = nodes[0],
          last = nodes[nodes.length - 1];
        if (e.shiftKey && document.activeElement === first) {
          e.preventDefault();
          last.focus();
        } else if (!e.shiftKey && document.activeElement === last) {
          e.preventDefault();
          first.focus();
        }
      }
    });
  }
  return Object.freeze({
    info: profileHelpInfo,
    open: openProfileHelp,
    close: closeProfileHelp,
    init: initProfileHelp,
  });
}
const profileHelpUI = createProfileHelpUI({
  $,
  getDraft: () => profileEditorUI.getDraft(),
});
