// Переключение темы без снимков страницы и волн: смена темы применяется
// одним кадром. Тяжёлая SVG-карта с сотней автобусов не участвует в анимации,
// поэтому переключение не лагает.

export type Theme = 'light' | 'dark';

const THEME_COLOR = { light: '#f1f4f8', dark: '#0a1120' };

function syncThemeColor(theme: Theme): void {
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute('content', THEME_COLOR[theme]);
  }
}

if (typeof document !== 'undefined') {
  syncThemeColor(readTheme());
}

export function readTheme(): Theme {
  return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
}

export function applyTheme(theme: Theme): void {
  document.documentElement.dataset.theme = theme;
  syncThemeColor(theme);
  try {
    localStorage.setItem('rp-theme', theme);
  } catch (error) {
    void error;
  }
}

export function toggleTheme(): Theme {
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';
  applyTheme(next);
  return next;
}
