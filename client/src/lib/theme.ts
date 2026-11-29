// Переключение темы: волнистый фронт идёт со всех четырёх краёв к центру.
//
// Волна анимируется по снимку интерфейса (View Transitions): контур простой
// (18 вершин, 10 кадров), масштаба и блюра нет. На время перехода живая карта
// не опрашивается, чтобы её перерисовка не попадала в кадры.

import { markBusy } from './ui-busy';

export type Theme = 'light' | 'dark';

const THEME_COLOR = { light: '#f1f4f8', dark: '#0a1120' };

function syncThemeColor(theme: Theme): void {
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) {
    meta.setAttribute('content', THEME_COLOR[theme]);
  }
}

type ViewTransitionDoc = Document & {
  startViewTransition?: (callback: () => void) => { ready: Promise<void> };
};

const DURATION_MS = 460;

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

function waveFrames(): Keyframe[] {
  const cx = window.innerWidth / 2;
  const cy = window.innerHeight / 2;
  const startRadius = Math.hypot(cx, cy) * 1.2;
  const steps = 10;
  const vertices = 18;
  const waves = 3;
  const frames: Keyframe[] = [];

  for (let step = 0; step <= steps; step += 1) {
    const progress = step / steps;
    const radius = startRadius * (1 - progress);
    const amplitude = 0.03 + 0.09 * progress;
    const points: string[] = [];

    for (let index = 0; index < vertices; index += 1) {
      const angle = (index / vertices) * Math.PI * 2;
      const r = radius * (1 + amplitude * Math.sin(angle * waves));
      points.push(
        `${(cx + Math.cos(angle) * r).toFixed(0)}px ${(cy + Math.sin(angle) * r).toFixed(0)}px`,
      );
    }

    frames.push({ clipPath: `polygon(${points.join(', ')})` });
  }

  return frames;
}

// Браузер прогревает конвейер снимков только после первого перехода: именно
// первый вызов самый дорогой. Делаем один пустой переход через пару секунд
// после загрузки, когда никто не смотрит, чтобы первое настоящее переключение
// было таким же плавным, как последующие.
export function warmUpTransition(): void {
  const doc = document as ViewTransitionDoc;
  if (!doc.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    return;
  }
  window.setTimeout(() => {
    const transition = doc.startViewTransition?.(() => undefined);
    void transition?.finished.catch(() => undefined);
  }, 2200);
}

export function toggleTheme(): void {
  const next: Theme = readTheme() === 'dark' ? 'light' : 'dark';
  const doc = document as ViewTransitionDoc;

  if (!doc.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches) {
    applyTheme(next);
    return;
  }

  markBusy(DURATION_MS + 350);

  const transition = doc.startViewTransition(() => applyTheme(next));
  void transition.ready.then(() => {
    document.documentElement.animate(waveFrames(), {
      duration: DURATION_MS,
      easing: 'linear',
      fill: 'both',
      pseudoElement: '::view-transition-old(root)',
    });
  });
}
