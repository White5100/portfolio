// Переключение темы: новый кадр раскрывается от всех краёв экрана к центру.
//
// Снимок интерфейса делает View Transitions. Старый слой остаётся сверху и
// сжимается мягкой маской к середине: край размыт, поэтому нет резкой границы.
// Если браузер не умеет View Transitions или включён reduced motion, тема
// меняется сразу — интерфейс остаётся рабочим.

import { markBusy } from './ui-busy';

export type Theme = 'light' | 'dark';

type ViewTransitionDoc = Document & {
  startViewTransition?: (callback: () => void) => {
    ready: Promise<void>;
    finished: Promise<void>;
  };
};

const THEME_COLOR = { light: '#f1f4f8', dark: '#0a1120' };
const DURATION_MS = 720;
const STEPS = 32;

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

  const centerX = window.innerWidth / 2;
  const centerY = window.innerHeight / 2;
  const radius = Math.hypot(centerX, centerY) + 60;
  const fullSize = radius * 2;

  markBusy(DURATION_MS + 200);

  const transition = doc.startViewTransition(() => applyTheme(next));
  void transition.ready
    .then(() => {
      // Старый слой сжимается к центру. Маска — круг с мягким краем,
      // поэтому новый цвет проступает от краёв плавно, без «обрыва».
      const frames: Keyframe[] = [];
      for (let step = 0; step <= STEPS; step += 1) {
        const progress = step / STEPS;
        const size = fullSize * (1 - progress);
        frames.push({
          maskSize: `${size.toFixed(1)}px ${size.toFixed(1)}px`,
          maskPosition: `${(centerX - size / 2).toFixed(1)}px ${(centerY - size / 2).toFixed(1)}px`,
        });
      }
      document.documentElement.animate(frames, {
        duration: DURATION_MS,
        easing: 'cubic-bezier(0.32, 0, 0.2, 1)',
        fill: 'both',
        pseudoElement: '::view-transition-old(root)',
      });
    })
    .catch(() => undefined);

  return next;
}
