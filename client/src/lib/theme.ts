// Переключение темы: мягкая волна из точки нажатия.
//
// Снимок интерфейса делает View Transitions. Наружу раскрывается новый слой
// через маску с размытым краем: без жёсткой границы и без резкого «схода»
// цветов. Если браузер не умеет View Transitions или включён reduced motion,
// тема меняется сразу — интерфейс остаётся рабочим.

import { markBusy } from './ui-busy';

export type Theme = 'light' | 'dark';

type ViewTransitionDoc = Document & {
  startViewTransition?: (callback: () => void) => {
    ready: Promise<void>;
    finished: Promise<void>;
  };
};

const THEME_COLOR = { light: '#f1f4f8', dark: '#0a1120' };
const DURATION_MS = 620;
const STEPS = 24;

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

export function toggleTheme(origin?: { x: number; y: number }): Theme {
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';
  const doc = document as ViewTransitionDoc;

  if (!doc.startViewTransition || reducedMotion()) {
    applyTheme(next);
    return next;
  }

  const x = origin?.x ?? window.innerWidth / 2;
  const y = origin?.y ?? window.innerHeight / 2;
  const radius =
    Math.hypot(Math.max(x, window.innerWidth - x), Math.max(y, window.innerHeight - y)) + 40;

  markBusy(DURATION_MS + 180);

  const transition = doc.startViewTransition(() => applyTheme(next));
  void transition.ready
    .then(() => {
      // Маска — круг с мягким краем. Меняем только размер и позицию: так
      // браузер не пересобирает градиент на каждом кадре.
      const frames: Keyframe[] = [];
      for (let step = 0; step <= STEPS; step += 1) {
        const progress = step / STEPS;
        const size = 2 * radius * progress;
        frames.push({
          maskSize: `${size.toFixed(1)}px ${size.toFixed(1)}px`,
          maskPosition: `${(x - size / 2).toFixed(1)}px ${(y - size / 2).toFixed(1)}px`,
        });
      }
      document.documentElement.animate(frames, {
        duration: DURATION_MS,
        easing: 'cubic-bezier(0.22, 0.61, 0.36, 1)',
        fill: 'both',
        pseudoElement: '::view-transition-new(root)',
      });
    })
    .catch(() => undefined);

  return next;
}
