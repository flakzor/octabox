'use strict';
(function () {
  const key = 'octabox-theme',
    fontKey = 'octabox-font';
  const legacyKey = 'sbx-panel-theme',
    legacyFontKey = 'sbx-panel-font';
  const moonSVG =
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>',
    sunSVG =
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>';
  const fontNames = [
    'golos',
    'inter',
    'rubik',
    'roboto',
    'overpass',
    'onest',
    'ibm-plex-sans',
    'manrope',
    'nunito-sans',
    'fira-sans',
    'ubuntu',
    'pt-sans',
  ];
  let theme = 'light',
    font = 'pt-sans';
  try {
    let savedTheme = localStorage.getItem(key);
    if (savedTheme === null) {
      const prev = localStorage.getItem(legacyKey);
      if (prev === 'dark' || prev === 'light') {
        savedTheme = prev;
        localStorage.setItem(key, prev);
      }
    }
    if (
      savedTheme === 'dark' ||
      (savedTheme === null &&
        window.matchMedia &&
        window.matchMedia('(prefers-color-scheme: dark)').matches)
    )
      theme = 'dark';
  } catch (e) {}
  try {
    let savedFont = localStorage.getItem(fontKey);
    if (savedFont === null) {
      const prev = localStorage.getItem(legacyFontKey);
      if (prev && fontNames.includes(prev)) {
        savedFont = prev;
        localStorage.setItem(fontKey, prev);
      }
    }
    if (savedFont === 'system') font = 'system';
    else if (fontNames.includes(savedFont)) font = savedFont;
  } catch (e) {}
  try {
    localStorage.removeItem('sbx-panel-font-weight');
  } catch (e) {}
  delete document.documentElement.dataset.uiFontWeight;
  function apply() {
    document.documentElement.dataset.theme = theme;
    for (const button of document.querySelectorAll('[data-theme-toggle]')) {
      const dark = theme === 'dark';
      button.replaceChildren();
      const icon = document.createElement('span'),
        label = document.createElement('span');
      icon.className = 'theme-icon';
      icon.setAttribute('aria-hidden', 'true');
      icon.innerHTML = dark ? sunSVG : moonSVG;
      label.className = 'theme-label';
      label.textContent = dark ? 'Светлая тема' : 'Тёмная тема';
      button.append(icon, label);
      button.setAttribute('aria-pressed', String(dark));
      button.setAttribute(
        'aria-label',
        dark ? 'Включить светлую тему' : 'Включить тёмную тему',
      );
    }
  }
  function applyFont() {
    if (fontNames.includes(font))
      document.documentElement.dataset.uiFont = font;
    else delete document.documentElement.dataset.uiFont;
  }
  window.applyUiFont = function (name) {
    const next = fontNames.includes(name) ? name : 'system';
    font = next;
    try {
      localStorage.setItem(fontKey, font);
    } catch (e) {}
    applyFont();
  };
  apply();
  applyFont();
  document.addEventListener('DOMContentLoaded', () => {
    apply();
    applyFont();
    document.querySelectorAll('[data-theme-toggle]').forEach((button) =>
      button.addEventListener('click', () => {
        theme = theme === 'dark' ? 'light' : 'dark';
        try {
          localStorage.setItem(key, theme);
        } catch (e) {}
        apply();
      }),
    );
  });
})();
