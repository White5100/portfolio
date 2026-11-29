// Переключение темы: мягкий кроссфейд нового кадра поверх старого.
//
// Снимок делает View Transitions, поэтому тяжёлая SVG-карта не дёргается
// в момент смены цветов. Если API нет или включён reduced motion,
// тема применяется сразу.

import { markBusy } from './ui-busy';

export type Theme = 'light' | 'dark';

type ViewTransitionDoc = Document & {
  startViewTransition?: (callback: () => void) => {
    ready: Promise<void>;
    finished: Promise<void>;
  };
};

const THEME_COLOR = { light: '#f1f4f8', dark: '#0a1120' };
const DURATION_MS = 300;

function syncThemeColor(theme: Theme): void {
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute('content', THEME_COLOR[theme]);
  }
}

function reducedMotion(): boolean {
  return matchMedia('(prefers-reduced-motion: reduce)').matches;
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

// Первый переход в браузере самый дорогой: он компилирует конвейер снимков.
// Пустой прогрев после загрузки делает первое настоящее переключение плавным.
export function warmUpTransition(): void {
  const doc = document as ViewTransitionDoc;
  if (!doc.startViewTransition || reducedMotion()) {
    return;
  }
  window.setTimeout(() => {
    const transition = doc.startViewTransition?.(() => undefined);
    void transition?.finished.catch(() => undefined);
  }, 2400);
}

export function toggleTheme(): Theme {
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';
  const doc = document as ViewTransitionDoc;

  if (!doc.startViewTransition || reducedMotion()) {
    applyTheme(next);
    return next;
  }

  markBusy(DURATION_MS + 180);

  // Новый слой проявляется поверх старого мягким кроссфейдом. Без масок,
  // клипов и волн: так анимация одинаково работает на любой машине.
  const transition = doc.startViewTransition(() => applyTheme(next));
  void transition.finished.catch(() => undefined);

  return next;
}
